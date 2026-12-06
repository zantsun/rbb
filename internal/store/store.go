// Package store persists known players, their markers/comments, and a
// searchable index of recent console and chat lines in a local SQLite database
// (pure-Go modernc driver, no cgo). The database lives next to the config in
// the per-user app directory.
package store

import (
	"database/sql"
	"embed"
	"fmt"
	"sort"
	"strconv"
	"time"

	_ "modernc.org/sqlite"

	"github.com/zantsun/rbb/internal/parser"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// Store wraps the SQLite database.
type Store struct {
	db *sql.DB
}

// Open opens (creating if needed) the database at path and applies migrations.
// WAL mode lets the UI read while the ingest goroutine writes.
func Open(path string) (*Store, error) {
	dsn := path + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(ON)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite %q: %w", path, err)
	}
	db.SetMaxOpenConns(1) // a single writer avoids SQLITE_BUSY churn

	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate() error {
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
		version INTEGER PRIMARY KEY, applied_at INTEGER NOT NULL)`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}

	entries, err := migrationsFS.ReadDir("migrations")
	if err != nil {
		return err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)

	for _, name := range names {
		version, err := strconv.Atoi(name[:4])
		if err != nil {
			return fmt.Errorf("migration %q: name must start with 4-digit version: %w", name, err)
		}

		var done int
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version = ?`, version).Scan(&done); err != nil {
			return err
		}
		if done > 0 {
			continue
		}

		sqlBytes, err := migrationsFS.ReadFile("migrations/" + name)
		if err != nil {
			return err
		}
		tx, err := s.db.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(string(sqlBytes)); err != nil {
			tx.Rollback()
			return fmt.Errorf("apply migration %q: %w", name, err)
		}
		if _, err := tx.Exec(`INSERT INTO schema_migrations (version, applied_at) VALUES (?, ?)`, version, nowMillis()); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

func nowMillis() int64         { return time.Now().UnixMilli() }
func millis(t time.Time) int64 { return t.UnixMilli() }

// Player is a known player with optional marker and comment.
type Player struct {
	SteamID     string
	DisplayName string
	FirstSeen   time.Time
	LastSeen    time.Time
	Color       string
	Note        string
}

// SeePlayer records that a player was observed on a server with the given name
// at time t, inserting on first sight and refreshing last_seen/name afterwards.
func (s *Store) SeePlayer(serverID, steamID, name string, t time.Time) error {
	if steamID == "" {
		return nil
	}
	ms := millis(t)
	_, err := s.db.Exec(`
		INSERT INTO players (server_id, steam_id, display_name, first_seen, last_seen)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(server_id, steam_id) DO UPDATE SET
			display_name = excluded.display_name,
			last_seen    = excluded.last_seen`,
		serverID, steamID, name, ms, ms)
	if err != nil {
		return fmt.Errorf("see player %s: %w", steamID, err)
	}
	return nil
}

// SetNote stores (or clears) the colour marker and comment for a player. The
// player must already be known.
func (s *Store) SetNote(steamID, color, note string, t time.Time) error {
	_, err := s.db.Exec(`
		INSERT INTO player_notes (steam_id, color, note, updated_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(steam_id) DO UPDATE SET
			color = excluded.color,
			note  = excluded.note,
			updated_at = excluded.updated_at`,
		steamID, color, note, millis(t))
	if err != nil {
		return fmt.Errorf("set note %s: %w", steamID, err)
	}
	return nil
}

// ListPlayers returns known players on a server with their (global) markers,
// most recently seen first.
func (s *Store) ListPlayers(serverID string) ([]Player, error) {
	rows, err := s.db.Query(`
		SELECT p.steam_id, p.display_name, p.first_seen, p.last_seen,
		       COALESCE(n.color, ''), COALESCE(n.note, '')
		FROM players p
		LEFT JOIN player_notes n ON n.steam_id = p.steam_id
		WHERE p.server_id = ?
		ORDER BY p.last_seen DESC`, serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Player
	for rows.Next() {
		var p Player
		var first, last int64
		if err := rows.Scan(&p.SteamID, &p.DisplayName, &first, &last, &p.Color, &p.Note); err != nil {
			return nil, err
		}
		p.FirstSeen = time.UnixMilli(first)
		p.LastSeen = time.UnixMilli(last)
		out = append(out, p)
	}
	return out, rows.Err()
}

// InsertLog appends a classified event to the searchable log index for a server.
func (s *Store) InsertLog(serverID string, ev parser.Event) error {
	_, err := s.db.Exec(`
		INSERT INTO logs (server_id, kind, ts, frame_type, steam_id, username, text)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		serverID, int(ev.Kind), millis(ev.Time), ev.Type, ev.SteamID, ev.Username, ev.Text)
	if err != nil {
		return fmt.Errorf("insert log: %w", err)
	}
	return nil
}

// LogRow is a stored log line returned by search.
type LogRow struct {
	Kind     parser.Kind
	Time     time.Time
	Type     string
	SteamID  string
	Username string
	Text     string
}

// SearchLogs returns up to limit matching lines for a server, newest first. An
// empty query matches everything. Set both=true to search console and chat.
func (s *Store) SearchLogs(serverID string, kind parser.Kind, query string, both bool, limit int) ([]LogRow, error) {
	if limit <= 0 {
		limit = 500
	}

	q := `SELECT kind, ts, frame_type, steam_id, username, text FROM logs WHERE server_id = ?`
	args := []any{serverID}
	if !both {
		q += ` AND kind = ?`
		args = append(args, int(kind))
	}
	if query != "" {
		q += ` AND (text LIKE ? OR username LIKE ?)`
		like := "%" + query + "%"
		args = append(args, like, like)
	}
	q += ` ORDER BY ts DESC, id DESC LIMIT ?`
	args = append(args, limit)

	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []LogRow
	for rows.Next() {
		var r LogRow
		var kindVal int
		var ts int64
		if err := rows.Scan(&kindVal, &ts, &r.Type, &r.SteamID, &r.Username, &r.Text); err != nil {
			return nil, err
		}
		r.Kind = parser.Kind(kindVal)
		r.Time = time.UnixMilli(ts)
		out = append(out, r)
	}
	return out, rows.Err()
}

// Sanction kinds stored in the sanctions.type column.
const (
	SanctionRBB  = "RBB"  // ban issued from this app
	SanctionVAC  = "VAC"  // external VAC ban surfaced from Steam
	SanctionGame = "GAME" // external game ban surfaced from Steam
	SanctionMute = "MUTE" // mute issued from this app
)

// Sanction is a ban or mute recorded for a player on a server. ExpiresAt is nil
// for a permanent sanction; callers compute the remaining time themselves.
type Sanction struct {
	ID        int64
	ServerID  string
	SteamID   string
	Name      string
	Type      string
	IssuedAt  time.Time
	ExpiresAt *time.Time
	Reason    string
	Active    bool
}

// AddSanction records a ban or mute and returns its new id. A nil ExpiresAt is
// stored as NULL (permanent). IssuedAt defaults to now when zero.
func (s *Store) AddSanction(sn Sanction) (int64, error) {
	if sn.SteamID == "" {
		return 0, fmt.Errorf("sanction: steam_id required")
	}
	if sn.Type == "" {
		return 0, fmt.Errorf("sanction: type required")
	}
	if sn.IssuedAt.IsZero() {
		sn.IssuedAt = time.Now()
	}
	var expires any
	if sn.ExpiresAt != nil {
		expires = millis(*sn.ExpiresAt)
	}
	active := 0
	if sn.Active {
		active = 1
	}
	res, err := s.db.Exec(`
		INSERT INTO sanctions (server_id, steam_id, name, type, issued_at, expires_at, reason, active)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		sn.ServerID, sn.SteamID, sn.Name, sn.Type, millis(sn.IssuedAt), expires, sn.Reason, active)
	if err != nil {
		return 0, fmt.Errorf("add sanction: %w", err)
	}
	return res.LastInsertId()
}

// ListSanctions returns sanctions for a server, newest first. With activeOnly
// set, only in-force rows are returned.
func (s *Store) ListSanctions(serverID string, activeOnly bool) ([]Sanction, error) {
	q := `SELECT id, server_id, steam_id, name, type, issued_at, expires_at, reason, active
	      FROM sanctions WHERE server_id = ?`
	if activeOnly {
		q += ` AND active = 1`
	}
	q += ` ORDER BY issued_at DESC, id DESC`

	rows, err := s.db.Query(q, serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Sanction
	for rows.Next() {
		sn, err := scanSanction(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sn)
	}
	return out, rows.Err()
}

// GetSanction returns a single sanction by id.
func (s *Store) GetSanction(id int64) (Sanction, error) {
	row := s.db.QueryRow(`
		SELECT id, server_id, steam_id, name, type, issued_at, expires_at, reason, active
		FROM sanctions WHERE id = ?`, id)
	return scanSanction(row)
}

// RemoveSanction lifts a sanction early by flipping its active flag to 0; the
// row is kept for history.
func (s *Store) RemoveSanction(id int64) error {
	res, err := s.db.Exec(`UPDATE sanctions SET active = 0 WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("remove sanction %d: %w", id, err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("sanction %d not found", id)
	}
	return nil
}

// DeactivateSanctions lifts every active sanction of a type for a player on a
// server (used by unmute/unban), returning how many rows were affected.
func (s *Store) DeactivateSanctions(serverID, steamID, typ string) (int64, error) {
	res, err := s.db.Exec(`
		UPDATE sanctions SET active = 0
		WHERE server_id = ? AND steam_id = ? AND type = ? AND active = 1`,
		serverID, steamID, typ)
	if err != nil {
		return 0, fmt.Errorf("deactivate sanctions: %w", err)
	}
	return res.RowsAffected()
}

// scanner is implemented by both *sql.Row and *sql.Rows.
type scanner interface{ Scan(dest ...any) error }

func scanSanction(sc scanner) (Sanction, error) {
	var sn Sanction
	var issued int64
	var expires sql.NullInt64
	var active int
	if err := sc.Scan(&sn.ID, &sn.ServerID, &sn.SteamID, &sn.Name, &sn.Type,
		&issued, &expires, &sn.Reason, &active); err != nil {
		return Sanction{}, err
	}
	sn.IssuedAt = time.UnixMilli(issued)
	if expires.Valid {
		t := time.UnixMilli(expires.Int64)
		sn.ExpiresAt = &t
	}
	sn.Active = active != 0
	return sn, nil
}

// PruneLogsBefore deletes indexed log lines older than t across all servers,
// returning how many rows were removed. Keeps the search index bounded.
func (s *Store) PruneLogsBefore(t time.Time) (int64, error) {
	res, err := s.db.Exec(`DELETE FROM logs WHERE ts < ?`, millis(t))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

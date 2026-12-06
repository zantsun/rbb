package store

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/zantsun/rbb/internal/parser"
)

func openTest(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestPlayersAndNotes(t *testing.T) {
	s := openTest(t)
	t0 := time.Unix(1000, 0)
	const srv = "srvA"

	if err := s.SeePlayer(srv, "steam1", "Alice", t0); err != nil {
		t.Fatal(err)
	}
	// Re-seeing updates name and last_seen, keeps first_seen.
	if err := s.SeePlayer(srv, "steam1", "AliceRenamed", t0.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := s.SetNote("steam1", "red", "suspected cheater", t0.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	// A player on a different server is isolated.
	if err := s.SeePlayer("srvB", "steam9", "Other", t0); err != nil {
		t.Fatal(err)
	}

	players, err := s.ListPlayers(srv)
	if err != nil {
		t.Fatal(err)
	}
	if len(players) != 1 {
		t.Fatalf("len(players) = %d, want 1", len(players))
	}
	p := players[0]
	if p.DisplayName != "AliceRenamed" {
		t.Errorf("DisplayName = %q", p.DisplayName)
	}
	if !p.FirstSeen.Equal(t0) {
		t.Errorf("FirstSeen = %v, want %v", p.FirstSeen, t0)
	}
	if p.Color != "red" || p.Note != "suspected cheater" {
		t.Errorf("note = %q/%q", p.Color, p.Note)
	}
}

func TestSanctions(t *testing.T) {
	s := openTest(t)
	now := time.Unix(10000, 0)
	const srv = "srvA"

	// A permanent RBB ban.
	banID, err := s.AddSanction(Sanction{
		ServerID: srv, SteamID: "steam1", Name: "Cheater", Type: SanctionRBB,
		IssuedAt: now, Reason: "flyhack", Active: true,
	})
	if err != nil || banID == 0 {
		t.Fatalf("AddSanction ban: id=%d err=%v", banID, err)
	}
	// A timed mute.
	exp := now.Add(time.Hour)
	muteID, err := s.AddSanction(Sanction{
		ServerID: srv, SteamID: "steam2", Name: "Loud", Type: SanctionMute,
		IssuedAt: now, ExpiresAt: &exp, Reason: "spam", Active: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	// A sanction on another server must stay isolated.
	if _, err := s.AddSanction(Sanction{ServerID: "srvB", SteamID: "steam9", Type: SanctionRBB, IssuedAt: now, Active: true}); err != nil {
		t.Fatal(err)
	}

	all, err := s.ListSanctions(srv, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 {
		t.Fatalf("ListSanctions(all) = %d, want 2", len(all))
	}

	// GetSanction round-trips the permanent flag and reason.
	got, err := s.GetSanction(banID)
	if err != nil {
		t.Fatal(err)
	}
	if got.ExpiresAt != nil {
		t.Errorf("ban ExpiresAt = %v, want nil (permanent)", got.ExpiresAt)
	}
	if got.Reason != "flyhack" || got.Type != SanctionRBB || !got.Active {
		t.Errorf("ban round-trip = %+v", got)
	}

	// The mute keeps its expiry.
	gotMute, err := s.GetSanction(muteID)
	if err != nil {
		t.Fatal(err)
	}
	if gotMute.ExpiresAt == nil || !gotMute.ExpiresAt.Equal(exp) {
		t.Errorf("mute ExpiresAt = %v, want %v", gotMute.ExpiresAt, exp)
	}

	// Lifting the ban early drops it from the active list.
	if err := s.RemoveSanction(banID); err != nil {
		t.Fatal(err)
	}
	active, err := s.ListSanctions(srv, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(active) != 1 || active[0].ID != muteID {
		t.Fatalf("active after remove = %+v", active)
	}

	// DeactivateSanctions lifts the remaining mute by steam id + type.
	n, err := s.DeactivateSanctions(srv, "steam2", SanctionMute)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("DeactivateSanctions affected %d, want 1", n)
	}
	active, _ = s.ListSanctions(srv, true)
	if len(active) != 0 {
		t.Fatalf("active after deactivate = %+v", active)
	}

	// Removing a missing sanction is an error.
	if err := s.RemoveSanction(99999); err == nil {
		t.Error("RemoveSanction(missing) = nil, want error")
	}
}

func TestLogsSearch(t *testing.T) {
	s := openTest(t)
	base := time.Unix(2000, 0)
	const srv = "srvA"

	events := []parser.Event{
		{Kind: parser.KindConsole, Time: base, Text: "server saving"},
		{Kind: parser.KindChat, Time: base.Add(time.Second), Username: "Bob", Text: "where is admin"},
		{Kind: parser.KindChat, Time: base.Add(2 * time.Second), Username: "Eve", Text: "hello world"},
	}
	for _, e := range events {
		if err := s.InsertLog(srv, e); err != nil {
			t.Fatal(err)
		}
	}
	// A line on another server must not appear in srvA results.
	if err := s.InsertLog("srvB", parser.Event{Kind: parser.KindChat, Time: base, Username: "Zed", Text: "admin here"}); err != nil {
		t.Fatal(err)
	}

	// Chat search for "admin" matches one line on this server.
	rows, err := s.SearchLogs(srv, parser.KindChat, "admin", false, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Username != "Bob" {
		t.Fatalf("admin search = %+v", rows)
	}

	// Both kinds, no query: newest first.
	rows, err = s.SearchLogs(srv, 0, "", true, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 || rows[0].Username != "Eve" {
		t.Fatalf("all search = %+v", rows)
	}

	// Prune is global: removes both lines older than base+1s (srvA console and
	// the srvB line stamped at base).
	n, err := s.PruneLogsBefore(base.Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("pruned = %d, want 2", n)
	}
}

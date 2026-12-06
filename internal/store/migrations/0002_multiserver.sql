-- Scope logs and players to a server. Player notes stay global by steam_id, so
-- a marker (e.g. "cheater") follows a player across servers.

-- Decouple notes from players first (drops the old FK), keeping data.
CREATE TABLE player_notes_new (
    steam_id   TEXT PRIMARY KEY,
    color      TEXT NOT NULL DEFAULT '',
    note       TEXT NOT NULL DEFAULT '',
    updated_at INTEGER NOT NULL
);
INSERT INTO player_notes_new SELECT steam_id, color, note, updated_at FROM player_notes;
DROP TABLE player_notes;
ALTER TABLE player_notes_new RENAME TO player_notes;

-- Players keyed by (server_id, steam_id).
CREATE TABLE players_new (
    server_id    TEXT NOT NULL,
    steam_id     TEXT NOT NULL,
    display_name TEXT NOT NULL DEFAULT '',
    first_seen   INTEGER NOT NULL,
    last_seen    INTEGER NOT NULL,
    PRIMARY KEY (server_id, steam_id)
);
INSERT INTO players_new SELECT '', steam_id, display_name, first_seen, last_seen FROM players;
DROP TABLE players;
ALTER TABLE players_new RENAME TO players;

-- Logs gain a server_id column.
ALTER TABLE logs ADD COLUMN server_id TEXT NOT NULL DEFAULT '';
DROP INDEX IF EXISTS idx_logs_kind_ts;
CREATE INDEX idx_logs_server_kind_ts ON logs (server_id, kind, ts);

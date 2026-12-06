-- Known players seen on the server. Online/offline is runtime state from
-- playerlist and is not stored here.
CREATE TABLE players (
    steam_id     TEXT PRIMARY KEY,
    display_name TEXT NOT NULL DEFAULT '',
    first_seen   INTEGER NOT NULL, -- unix millis
    last_seen    INTEGER NOT NULL  -- unix millis
);

-- A single marker (colour tag) and free-text comment per player.
CREATE TABLE player_notes (
    steam_id   TEXT PRIMARY KEY REFERENCES players(steam_id) ON DELETE CASCADE,
    color      TEXT NOT NULL DEFAULT '',
    note       TEXT NOT NULL DEFAULT '',
    updated_at INTEGER NOT NULL -- unix millis
);

-- Searchable index of console and chat lines. The on-disk rotated log files
-- are the full archive; this table backs fast in-app search over recent lines.
CREATE TABLE logs (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    kind       INTEGER NOT NULL,            -- 0 = console, 1 = chat
    ts         INTEGER NOT NULL,            -- unix millis
    frame_type TEXT    NOT NULL DEFAULT '', -- raw WebRCON frame type
    steam_id   TEXT    NOT NULL DEFAULT '',
    username   TEXT    NOT NULL DEFAULT '',
    text       TEXT    NOT NULL
);

CREATE INDEX idx_logs_kind_ts ON logs (kind, ts);
CREATE INDEX idx_logs_steam   ON logs (steam_id);

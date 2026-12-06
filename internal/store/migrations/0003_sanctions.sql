-- Bans and mutes issued from the app, plus external bans surfaced from Steam
-- (VAC/Game). One table holds both: the `type` column distinguishes a ban
-- (RBB = issued here, VAC / GAME = external from Steam) from a mute (MUTE).
-- Active sanctions are shown in the UI; lifting one early flips `active` to 0
-- rather than deleting it, so the history is kept.
CREATE TABLE sanctions (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    server_id  TEXT    NOT NULL,
    steam_id   TEXT    NOT NULL,
    name       TEXT    NOT NULL DEFAULT '',
    type       TEXT    NOT NULL,            -- RBB | VAC | GAME (bans) | MUTE
    issued_at  INTEGER NOT NULL,            -- unix millis
    expires_at INTEGER,                     -- unix millis; NULL = permanent
    reason     TEXT    NOT NULL DEFAULT '',
    active     INTEGER NOT NULL DEFAULT 1   -- 1 = in force, 0 = lifted/expired
);

CREATE INDEX idx_sanctions_server ON sanctions (server_id, type, active);
CREATE INDEX idx_sanctions_steam  ON sanctions (steam_id);

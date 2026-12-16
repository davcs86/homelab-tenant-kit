-- tenantkit: kit-owned. Gives sessions an id, the device they were signed in from, and their creation and last use, Unix
-- seconds (spec 2026-12-09 G17, §6.8). device_label is NULL when none was sent. last_seen_at moves when a sliding
-- session is touched. Every session v1.3.5 created lasted 12 hours, so an existing one was created, and last used, 12
-- hours before its expiry; each gets a random id.
CREATE TABLE sessions_next (
	token_hash   TEXT PRIMARY KEY,
	id           TEXT NOT NULL UNIQUE,
	user_id      TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
	source       TEXT NOT NULL,
	device_label TEXT,
	created_at   INTEGER NOT NULL,
	last_seen_at INTEGER NOT NULL,
	expires_at   INTEGER NOT NULL
) STRICT;
INSERT INTO sessions_next (token_hash, id, user_id, source, created_at, last_seen_at, expires_at)
	SELECT token_hash, lower(hex(randomblob(16))), user_id, source, expires_at - 43200, expires_at - 43200, expires_at FROM sessions;
DROP TABLE sessions;
ALTER TABLE sessions_next RENAME TO sessions;
CREATE INDEX sessions_user ON sessions (user_id);
CREATE INDEX sessions_expiry ON sessions (expires_at);

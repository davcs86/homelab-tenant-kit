-- tenantkit: kit-owned. Gives sessions an id, the device they were signed in from, and their creation and last use, Unix
-- seconds (spec 2026-12-09 G17, §6.8). device_label is NULL when none was sent. last_seen_at moves when a sliding
-- session is touched. Every session v1.3.5 created lasted 12 hours, so an existing one was created, and last used, 12
-- hours before its expiry; each gets a random id.
CREATE TABLE sessions_next (
	token_hash   TEXT COLLATE "C" PRIMARY KEY,
	id           TEXT COLLATE "C" NOT NULL UNIQUE,
	user_id      TEXT COLLATE "C" NOT NULL REFERENCES users (id) ON DELETE CASCADE,
	source       TEXT COLLATE "C" NOT NULL,
	device_label TEXT COLLATE "C",
	created_at   BIGINT NOT NULL,
	last_seen_at BIGINT NOT NULL,
	expires_at   BIGINT NOT NULL
);
INSERT INTO sessions_next (token_hash, id, user_id, source, created_at, last_seen_at, expires_at)
	SELECT token_hash, replace(gen_random_uuid()::text, '-', ''), user_id, source, expires_at - 43200, expires_at - 43200, expires_at
	FROM sessions;
DROP TABLE sessions;
ALTER TABLE sessions_next RENAME TO sessions;
CREATE INDEX sessions_user ON sessions (user_id);
CREATE INDEX sessions_expiry ON sessions (expires_at);

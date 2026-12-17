-- tenantkit: kit-owned. The first answer to each replayed write (spec 2026-12-15 §5): per user and Idempotency-Key, the
-- method, the SHA-256 of the request's deterministic encoding and the encoded response, committed with the write. Rows
-- are kept 90 days from created_at, Unix seconds, and go with their user.
CREATE TABLE idempotency_keys (
	user_id      TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
	key          TEXT NOT NULL,
	method       TEXT NOT NULL,
	request_hash BLOB NOT NULL,
	response     BLOB NOT NULL,
	created_at   INTEGER NOT NULL,
	PRIMARY KEY (user_id, key)
) STRICT;
CREATE INDEX idempotency_keys_created ON idempotency_keys (created_at);

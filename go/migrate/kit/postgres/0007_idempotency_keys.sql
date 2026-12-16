-- tenantkit: kit-owned. The first answer to each replayed write (spec 2026-12-15 §5): per user and Idempotency-Key, the
-- method, the SHA-256 of the request's deterministic encoding and the encoded response, committed with the write. Rows
-- are kept 90 days from created_at, Unix seconds, and go with their user.
CREATE TABLE idempotency_keys (
	user_id      TEXT COLLATE "C" NOT NULL REFERENCES users (id) ON DELETE CASCADE,
	key          TEXT COLLATE "C" NOT NULL,
	method       TEXT COLLATE "C" NOT NULL,
	request_hash BYTEA NOT NULL,
	response     BYTEA NOT NULL,
	created_at   BIGINT NOT NULL,
	PRIMARY KEY (user_id, key)
);
CREATE INDEX idempotency_keys_created ON idempotency_keys (created_at);

-- tenantkit: kit-owned. Directory state (spec 2026-12-09 decision 20, decision 26, §6.8). An identity's LLDAP user id,
-- recorded at sign-in and at every successful resolution, and the entryUUID it resolved to (for an ldap identity, its
-- subject); a user's last successful directory check and last sign-in, Unix seconds.
ALTER TABLE identities ADD COLUMN directory_user_id TEXT;
ALTER TABLE identities ADD COLUMN entry_uuid TEXT;
ALTER TABLE users ADD COLUMN checked_at INTEGER;
ALTER TABLE users ADD COLUMN signed_in_at INTEGER;

-- One pending role-loss cleanup per person: the roles lost since the first loss and the union of the role sets held
-- just before each loss, space-separated; due a day after the latest loss. A run record keeps ran_at for a day.
CREATE TABLE tenantkit_role_cleanup (
	user_id    TEXT PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
	lost_roles TEXT NOT NULL,
	old_roles  TEXT NOT NULL,
	due_at     INTEGER NOT NULL,
	failures   INTEGER NOT NULL DEFAULT 0,
	held       INTEGER NOT NULL DEFAULT 0 CHECK (held IN (0, 1)),
	ran_at     INTEGER
) STRICT;

-- The people a held periodic pass would have revoked, until the owner applies it.
CREATE TABLE tenantkit_directory_hold (
	user_id TEXT PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
	held_at INTEGER NOT NULL
) STRICT;

-- The cleanup runner's suspension: one row, kept across restarts and recreates.
CREATE TABLE tenantkit_cleanup_runner (
	id         INTEGER PRIMARY KEY CHECK (id = 1),
	suspended  INTEGER NOT NULL CHECK (suspended IN (0, 1)),
	changed_at INTEGER NOT NULL
) STRICT;

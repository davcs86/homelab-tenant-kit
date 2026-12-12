-- tenantkit: kit-owned. A user's last change, Unix seconds like created_at (Phase 5b OQ-7): set at creation, and on every
-- change to the user's record (disabled, a password set, an identity linked, unlinked or relinked); a sign-in or a
-- directory check, which only record signed_in_at, checked_at and the identity's directory ids, leaves it. The default
-- matches SQLite's, which adds a NOT NULL column only with one; every kit write sets it, and existing users take their
-- created_at.
ALTER TABLE users ADD COLUMN updated_at BIGINT NOT NULL DEFAULT 0;
UPDATE users SET updated_at = created_at;

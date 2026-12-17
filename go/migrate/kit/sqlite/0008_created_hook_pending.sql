-- tenantkit: kit-owned. Kit v1.5.2: a user made with create-external owes the tenant's user-created hook, which runs at
-- their first sign-in with the roles their groups give, and clears this. Users created before v1.5.2 already ran it.
ALTER TABLE users ADD COLUMN created_hook_pending INTEGER NOT NULL DEFAULT 0 CHECK (created_hook_pending IN (0, 1));

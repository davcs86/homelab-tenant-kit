package identity

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"sync/atomic"
)

// CreatedUser is a user the kit has just created, as the tenant's user-created hook sees it: the id, the folded
// username and the roles held at creation, sorted and without repeats. Those are the roles assigned (local.Create,
// CreateUserTx) or the roles a first sign-in's groups give: Admit's provisioning, and (kit v1.5.2) the first sign-in
// through the issuer of an external user made beforehand (CreateExternal), which completes that user's creation.
type CreatedUser struct {
	ID, Username string
	Roles        []string
}

// UserCreatedHook is the tenant's user-created hook (api/internal/hooks/usercreated.go): the kit runs it once for each
// user it creates, last, inside the creating transaction tx, and an error fails the creation, rolling back everything
// it wrote, the hook's writes included (owner decision 2026-12-16). For a CreateExternal user, tx is that of their
// first sign-in through the issuer (kit v1.5.2), whose error fails that sign-in and leaves the hook pending.
type UserCreatedHook func(ctx context.Context, tx *sql.Tx, u CreatedUser) error

var userCreated atomic.Pointer[UserCreatedHook]

// SetUserCreatedHook installs h as the process's user-created hook; nil removes it. The generated main.go installs the
// tenant's hooks.UserCreated once, before serving or running the admin CLI, so every creation runs it: the admin CLI's
// create, the CreateUser RPC, a tenant's own CreateUserTx, a first sign-in that creates its user, and the first sign-in
// of a user made with create-external (kit v1.5.2). The kit's one-time legacy import does not: the tenant's importer
// writes its own rows.
func SetUserCreatedHook(h UserCreatedHook) {
	if h == nil {
		userCreated.Store(nil)
		return
	}
	userCreated.Store(&h)
}

// userCreatedTx runs the installed hook, if any, for the user just created in tx.
func userCreatedTx(ctx context.Context, tx *sql.Tx, id, username string, roles []string) error {
	h := userCreated.Load()
	if h == nil {
		return nil
	}
	roles = slices.Compact(slices.Sorted(slices.Values(roles)))
	if err := (*h)(ctx, tx, CreatedUser{ID: id, Username: FoldUsername(username), Roles: roles}); err != nil {
		return fmt.Errorf("identity: the user-created hook: %w", err)
	}
	return nil
}

// pendingUserCreatedTx runs the hook for userID if CreateExternal left it pending, and clears the mark, inside tx.
// The conditional update lets only one of two racing first sign-ins run it.
func pendingUserCreatedTx(ctx context.Context, tx *sql.Tx, userID, username string, roles []string) error {
	res, err := tx.ExecContext(ctx, `UPDATE users SET created_hook_pending = FALSE WHERE id = $1 AND created_hook_pending = TRUE`, userID)
	if err != nil {
		return fmt.Errorf("identity: clear the pending user-created hook: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("identity: clear the pending user-created hook: %w", err)
	}
	if n == 0 {
		return nil
	}
	return userCreatedTx(ctx, tx, userID, username, roles)
}

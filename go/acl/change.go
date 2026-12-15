package acl

import (
	"context"
	"database/sql"
)

// Op is the kind of change a pre-change hook is told of.
type Op string

// The changes the tenant's pre-change hook runs before (spec 2026-12-09 §6.9, G19).
const (
	OpDisable Op = "disable"
	OpAssign  Op = "assign"
	OpRevoke  Op = "revoke"
	OpGrant   Op = "grant"
	OpUngrant Op = "ungrant"
	OpUnlink  Op = "unlink"
)

// Change is one change to a person's access: Role is set for an assignment, a revocation, a grant and an ungrant, and
// ResourceType and ResourceID for a grant and an ungrant.
type Change struct {
	Op                       Op
	UserID, Role             string
	ResourceType, ResourceID string
}

// PreChangeHook is the tenant's pre-change hook (api/internal/hooks/prechange.go): the kit runs it first inside the
// transaction that makes c, and an error aborts the change, rolling back everything it wrote.
type PreChangeHook func(ctx context.Context, tx *sql.Tx, c Change) error

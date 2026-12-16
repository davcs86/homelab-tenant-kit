// Package acl decides whether a principal holds a permission.
package acl

import (
	"context"

	"github.com/davcs86/homelab-tenant-kit/go/principal"
)

// Authorizer answers the interceptor chain's access questions.
type Authorizer interface {
	// Allow reports whether p holds permission, globally or, when resourceID is set, on that resource.
	Allow(ctx context.Context, p principal.Principal, permission, resourceType, resourceID string) (bool, error)
	// Visible returns the resources of resourceType on which p holds permission: all of them, or ids.
	Visible(ctx context.Context, p principal.Principal, permission, resourceType string) (all bool, ids []string, err error)
}

// NotFoundAuthorizer is an Authorizer that also answers for roles.yaml's deny_as_not_found resource types (spec
// 2026-12-09 §6.9). The interceptor chain asks it only after Allow or Visible gave p nothing; an Authorizer without
// it keeps every such call PermissionDenied.
type NotFoundAuthorizer interface {
	Authorizer
	// NotFound reports whether the refusal of permission on resourceType's resourceID is NotFound: the type is
	// deny_as_not_found, p could hold grants on it, and p holds none on resourceID, which may not exist.
	NotFound(ctx context.Context, p principal.Principal, permission, resourceType, resourceID string) (bool, error)
	// EmptyList reports whether a list of resourceType that shows p nothing succeeds empty: the type is
	// deny_as_not_found and p could hold grants on it.
	EmptyList(ctx context.Context, p principal.Principal, permission, resourceType string) (bool, error)
}

// RoleResolver is an Authorizer that says which of a user principal's roles count (spec 2026-12-09 §6.9): never a
// grant-only role, neither of an exclusive pair held together, and not a role that can never hold grants while the user
// holds one. The interceptor chain puts those roles on the principal, so a service method sees only them.
type RoleResolver interface {
	Authorizer
	HeldRoles(ctx context.Context, p principal.Principal) ([]string, error)
}

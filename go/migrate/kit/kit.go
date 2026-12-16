// Package kit holds the kit's own migrations: users, identities, sessions, roles, grants and access tokens.
package kit

import (
	"embed"
	"fmt"
	"io/fs"
	"path"

	"github.com/davcs86/homelab-tenant-kit/go/migrate"
)

//go:embed sqlite/*.sql postgres/*.sql one_role_per_resource/*/*.sql
var files embed.FS

// Stream returns the kit's migration stream for dialect, sqlite or postgres; run it before the tenant's stream.
// Both dialects hold the same files by number, and file n leaves the same tables in each.
func Stream(dialect string) (migrate.Stream, error) {
	return stream("kit", ".", dialect)
}

// OneRolePerResource returns, for dialect, the stream tenantkit.yaml's acl.one_role_per_resource adds, run after the
// kit's and before the tenant's (spec 2026-12-09 §6.9): a unique index on grants (user_id, resource_type, resource_id),
// so a user holds at most one role on a resource. It is a stream of its own, with its own version row, so the kit's
// stream is the same for every tenant, and a tenant that sets the option later gets the index at its next start; one
// that unsets it keeps the index.
func OneRolePerResource(dialect string) (migrate.Stream, error) {
	return stream("kit_one_role_per_resource", "one_role_per_resource", dialect)
}

func stream(name, dir, dialect string) (migrate.Stream, error) {
	switch dialect {
	case "sqlite", "postgres":
		sub, err := fs.Sub(files, path.Join(dir, dialect))
		if err != nil {
			return migrate.Stream{}, err
		}
		return migrate.Stream{Name: name, FS: sub, Dialect: dialect}, nil
	default:
		return migrate.Stream{}, fmt.Errorf("kit migrations: unknown dialect %q", dialect)
	}
}

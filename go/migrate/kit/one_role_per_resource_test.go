package kit

import (
	"context"
	"io/fs"
	"testing"

	"github.com/davcs86/homelab-tenant-kit/go/migrate"
	"github.com/davcs86/homelab-tenant-kit/go/store"
	"github.com/davcs86/homelab-tenant-kit/go/store/storetest"
)

// TestOneRolePerResource: with acl.one_role_per_resource, the stream kit_one_role_per_resource, run after the kit's,
// refuses a second role for one user on one resource, as a unique violation, in both dialects; another resource, another
// user and the same grant again stay allowed. Without it the kit's stream alone allows the second role (spec 2026-12-09
// §6.9; Phase 6 Task A6).
func TestOneRolePerResource(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		for _, on := range []bool{false, true} {
			name := driver + "/off"
			if on {
				name = driver + "/on"
			}
			t.Run(name, func(t *testing.T) {
				ctx := context.Background()
				db := storetest.Open(t, driver)
				kitStream, err := Stream(db.Dialect())
				if err != nil {
					t.Fatal(err)
				}
				streams := []migrate.Stream{kitStream}
				if on {
					s, err := OneRolePerResource(db.Dialect())
					if err != nil || s.Name != "kit_one_role_per_resource" || s.Dialect != db.Dialect() {
						t.Fatalf("OneRolePerResource = %+v, %v", s, err)
					}
					streams = append(streams, s)
				}
				if err := migrate.Run(ctx, db, streams...); err != nil {
					t.Fatal(err)
				}
				w := db.Writer()
				for _, q := range []string{`INSERT INTO roles (name) VALUES ('guardian'), ('caregiver')`,
					`INSERT INTO users (id, username, created_at, updated_at) VALUES ('u-1', 'ana', 1, 1), ('u-2', 'ben', 1, 1)`,
					`INSERT INTO grants (user_id, resource_type, resource_id, role) VALUES ('u-1', 'kid', 'k1', 'guardian'),
						('u-1', 'kid', 'k2', 'caregiver'), ('u-2', 'kid', 'k1', 'caregiver')`,
					`INSERT INTO grants (user_id, resource_type, resource_id, role) VALUES ('u-1', 'kid', 'k1', 'guardian')
						ON CONFLICT (user_id, resource_type, resource_id, role) DO NOTHING`} {
					if _, err := w.ExecContext(ctx, q); err != nil {
						t.Fatalf("%s: %v", q, err)
					}
				}
				_, err = w.ExecContext(ctx, `INSERT INTO grants (user_id, resource_type, resource_id, role)
					VALUES ('u-1', 'kid', 'k1', 'caregiver')`)
				switch {
				case on && !store.IsUniqueViolation(err):
					t.Fatalf("a second role on one resource: %v, want a unique violation", err)
				case !on && err != nil:
					t.Fatalf("without the option a second role on one resource is refused: %v", err)
				}
				if got := rowsOf(t, db, `SELECT count(*) FROM grants WHERE user_id = 'u-1' AND resource_id = 'k1'`); got[0][0] != map[bool]string{true: "1", false: "2"}[on] {
					t.Fatalf("u-1 holds %s roles on k1", got[0][0])
				}
			})
		}
	}
}

// TestOneRolePerResourceStream: the stream holds one file per dialect, the same index, and refuses an unknown dialect;
// the kit's own stream does not hold it.
func TestOneRolePerResourceStream(t *testing.T) {
	for _, dialect := range []string{"sqlite", "postgres"} {
		s, err := OneRolePerResource(dialect)
		if err != nil {
			t.Fatal(err)
		}
		names, err := fs.Glob(s.FS, "*.sql")
		if err != nil || len(names) != 1 || names[0] != "0001_one_role_per_resource.sql" {
			t.Fatalf("%s: files %v, %v", dialect, names, err)
		}
		k, err := Stream(dialect)
		if err != nil {
			t.Fatal(err)
		}
		if kitNames, _ := fs.Glob(k.FS, "*one_role*"); len(kitNames) != 0 {
			t.Fatalf("%s: the kit's stream holds %v", dialect, kitNames)
		}
	}
	if _, err := OneRolePerResource("oracle"); err == nil {
		t.Fatal("unknown dialect accepted")
	}
}

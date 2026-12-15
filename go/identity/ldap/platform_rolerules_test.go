package ldap_test

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/davcs86/homelab-tenant-kit/go/acl"
	"github.com/davcs86/homelab-tenant-kit/go/directory"
	"github.com/davcs86/homelab-tenant-kit/go/identity"
	"github.com/davcs86/homelab-tenant-kit/go/identity/ldap"
	"github.com/davcs86/homelab-tenant-kit/go/importer"
	"github.com/davcs86/homelab-tenant-kit/go/internal/kittest"
	"github.com/davcs86/homelab-tenant-kit/go/store/storetest"
)

// TestPlatformRoleRules runs role refresh and the import's pre-flight with roles.yaml's exclusive (spec 2026-12-09
// §6.9) against the platform's pinned directory image, which scripts/ldap-integration-test.sh starts and fills: dee is
// in ref, ref-editor, ref-reader and sso_people with an sso-sub, and editor and reader are exclusive here. Signed in as a
// reader, one refresh pass records both roles and ends dee's sessions without recording a cleanup, and counts dee as
// conflicted, naming no one; imported as a reader, dee refuses the import with directory_mismatch (directory_conflict).
func TestPlatformRoleRules(t *testing.T) {
	dir := os.Getenv("TENANTKIT_TEST_LDAP")
	if dir == "" {
		t.Skip("TENANTKIT_TEST_LDAP is unset: scripts/ldap-integration-test.sh runs this against the platform's directory")
	}
	env := pairs(t, filepath.Join(dir, "directory.env"))
	people := pairs(t, filepath.Join(dir, "people"))
	settings := ldap.Settings{URL: env["LDAP_URL"], BaseDN: env["LDAP_BASE_DN"], BindDN: env["LDAP_BIND_DN"],
		BindPassword: env["LDAP_BIND_PASSWORD"], CAFile: env["LDAP_CA_FILE"]}
	roles := kittest.Roles(t, kittest.RolesYAML+"exclusive:\n  - [editor, reader]\n")
	ctx := context.Background()
	const issuer = "https://sso.example.test"
	sub := people["dee."+ldap.SubAttribute]
	d, err := ldap.NewDirectory(settings, "ref", roles)
	if err != nil {
		t.Fatal(err)
	}

	db := storetest.Open(t, "sqlite")
	kittest.Migrate(t, db, roles)
	dee, err := identity.CreateExternal(ctx, db, "dee", issuer, sub)
	if err != nil {
		t.Fatal(err)
	}
	write(t, db, func(tx *sql.Tx) error { return acl.SetDirectoryRoles(ctx, tx, dee, []string{"reader"}) })
	exec(t, db, `UPDATE users SET signed_in_at = $1 WHERE id = $2`, time.Now().Add(-time.Hour).Unix(), dee)
	exec(t, db, `INSERT INTO sessions (token_hash, id, user_id, source, created_at, last_seen_at, expires_at) VALUES ($1, $1, $2, 'oidc', 0, 0, $3)`,
		"h-"+dee, dee, time.Now().Add(time.Hour).Unix())
	var log bytes.Buffer
	r := &directory.Refresher{DB: db, Directory: d, Now: time.Now, Log: slog.New(slog.NewJSONHandler(&log, nil)),
		CacheTTL: 2 * time.Minute, Bound: 24 * time.Hour}
	if err := r.Pass(ctx); err != nil {
		t.Fatal(err)
	}
	got, err := acl.UserRoles(ctx, db, dee)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, []string{"editor", "reader"}) {
		t.Fatalf("dee's roles %v, want the directory's [editor reader]", got)
	}
	if n := count(t, db, `SELECT count(*) FROM sessions WHERE user_id = $1`, dee); n != 0 {
		t.Fatalf("a conflicted person kept %d sessions", n)
	}
	if n := count(t, db, `SELECT count(*) FROM tenantkit_role_cleanup WHERE user_id = $1`, dee); n != 0 {
		t.Fatalf("a conflict recorded %d cleanups", n)
	}
	if !strings.Contains(log.String(), `"conflicted":1`) {
		t.Fatalf("the pass does not count the conflict:\n%s", log.String())
	}
	for _, s := range []string{sub, `"dee"`, dee, "dc="} {
		if strings.Contains(log.String(), s) {
			t.Fatal("a log line names a person or an entry")
		}
	}

	idb := storetest.Open(t, "sqlite")
	kittest.Migrate(t, idb, roles)
	u := importer.ImportedUser{ID: "id-dee", Username: "dee", CreatedAt: 1700000000, Role: "reader",
		External: []importer.ExternalIdentity{{Issuer: issuer, Subject: sub}}}
	write(t, idb, func(tx *sql.Tx) error {
		if _, err := importer.ImportUsers(ctx, tx, []importer.ImportedUser{u}, importer.UserOptions{OIDCIssuer: issuer}); err != nil {
			return err
		}
		problems, err := importer.DirectoryPreFlight(ctx, tx, d, []importer.ImportedUser{u})
		var ref *importer.Refusal
		if !errors.As(err, &ref) || ref.Code != importer.CodeDirectoryMismatch ||
			!slices.Equal(problems, []importer.Problem{{Code: "directory_conflict", ID: "id-dee"}}) {
			t.Fatalf("dee: problems %v, err %v; want directory_conflict", problems, err)
		}
		return nil
	})
}

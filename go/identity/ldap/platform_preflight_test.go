package ldap_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/davcs86/homelab-tenant-kit/go/identity/ldap"
	"github.com/davcs86/homelab-tenant-kit/go/importer"
	"github.com/davcs86/homelab-tenant-kit/go/internal/kittest"
	"github.com/davcs86/homelab-tenant-kit/go/store/storetest"
)

// TestPlatformImportPreFlight runs the import's directory pre-flight (spec 2026-12-09 §6.3, §7.2) against the
// platform's pinned directory image, which scripts/ldap-integration-test.sh starts and fills: ana in ref, ref-editor
// and sso_people with an sso-sub; bob in ref with an sso-sub, out of sso_people. Imported as editors by their sso-sub,
// ana alone passes and her entry is recorded; bob refuses the import with directory_mismatch, by id on the terminal
// only. A tenant whose group the directory does not hold fails the probe: directory_unavailable, retried.
func TestPlatformImportPreFlight(t *testing.T) {
	dir := os.Getenv("TENANTKIT_TEST_LDAP")
	if dir == "" {
		t.Skip("TENANTKIT_TEST_LDAP is unset: scripts/ldap-integration-test.sh runs this against the platform's directory")
	}
	env := pairs(t, filepath.Join(dir, "directory.env"))
	people := pairs(t, filepath.Join(dir, "people"))
	settings := ldap.Settings{URL: env["LDAP_URL"], BaseDN: env["LDAP_BASE_DN"], BindDN: env["LDAP_BIND_DN"],
		BindPassword: env["LDAP_BIND_PASSWORD"], CAFile: env["LDAP_CA_FILE"]}
	roles := kittest.Roles(t, kittest.RolesYAML)
	ctx := context.Background()
	const issuer = "https://sso.example.test"
	user := func(id, sub string) importer.ImportedUser {
		return importer.ImportedUser{ID: id, Username: id, CreatedAt: 1700000000, Role: "editor",
			External: []importer.ExternalIdentity{{Issuer: issuer, Subject: sub}}}
	}
	ana := user("id-ana", people["ana."+ldap.SubAttribute])
	bob := user("id-bob", people["bob."+ldap.SubAttribute])

	d, err := ldap.NewDirectory(settings, "ref", roles)
	if err != nil {
		t.Fatal(err)
	}
	db := storetest.Open(t, "sqlite")
	kittest.Migrate(t, db, roles)
	write(t, db, func(tx *sql.Tx) error {
		if _, err := importer.ImportUsers(ctx, tx, []importer.ImportedUser{ana, bob}, importer.UserOptions{OIDCIssuer: issuer}); err != nil {
			return err
		}
		if problems, err := importer.DirectoryPreFlight(ctx, tx, d, []importer.ImportedUser{ana}); err != nil || len(problems) > 0 {
			t.Fatalf("ana: problems %v, err %v", problems, err)
		}
		var uuid, uid string
		var checked sql.NullInt64
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(i.entry_uuid, ''), COALESCE(i.directory_user_id, ''), u.checked_at
			FROM identities i JOIN users u ON u.id = i.user_id WHERE i.user_id = 'id-ana'`).Scan(&uuid, &uid, &checked); err != nil {
			return err
		}
		if uuid == "" || uid != "ana" || !checked.Valid {
			t.Fatalf("ana's resolution recorded: entry_uuid %q, directory_user_id %q, checked_at %v", uuid, uid, checked)
		}
		problems, err := importer.DirectoryPreFlight(ctx, tx, d, []importer.ImportedUser{ana, bob})
		var r *importer.Refusal
		if !errors.As(err, &r) || r.Code != importer.CodeDirectoryMismatch ||
			!slices.Equal(problems, []importer.Problem{{Code: "directory_groups", ID: "id-bob"}}) {
			t.Fatalf("ana and bob: problems %v, err %v; want bob out of sso_people", problems, err)
		}
		return nil
	})

	nogroup, err := ldap.NewDirectory(settings, "nogroup", roles)
	if err != nil {
		t.Fatal(err)
	}
	_, err = importer.DirectoryPreFlight(ctx, nil, nogroup, []importer.ImportedUser{ana})
	var r *importer.Refusal
	if !errors.As(err, &r) || r.Code != importer.CodeDirectoryUnavailable || !r.Retryable() {
		t.Fatalf("a tenant group the directory lacks: err %v, want the retryable %s", err, importer.CodeDirectoryUnavailable)
	}
}

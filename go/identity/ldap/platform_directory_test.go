package ldap

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/davcs86/homelab-tenant-kit/go/internal/kittest"
)

// TestPlatformDirectoryResolves runs the resolver and its sanity probe (spec 2026-12-09 decision 20, §6.8) against the
// platform's pinned directory image, which scripts/ldap-integration-test.sh starts and fills: ana in ref, ref-editor and
// sso_people with an sso-sub; bob in ref with an sso-sub; carol in ref-editor. No failure message holds an sso-sub, an
// entryUUID or a uid.
func TestPlatformDirectoryResolves(t *testing.T) {
	dir := os.Getenv("TENANTKIT_TEST_LDAP")
	if dir == "" {
		t.Skip("TENANTKIT_TEST_LDAP is unset: scripts/ldap-integration-test.sh runs this against the platform's directory")
	}
	env := readPairs(t, filepath.Join(dir, "directory.env"))
	people := readPairs(t, filepath.Join(dir, "people"))
	settings := Settings{URL: env["LDAP_URL"], BaseDN: env["LDAP_BASE_DN"], BindDN: env["LDAP_BIND_DN"],
		BindPassword: env["LDAP_BIND_PASSWORD"], CAFile: env["LDAP_CA_FILE"]}
	roles := kittest.Roles(t, kittest.RolesYAML)
	d, err := NewDirectory(settings, "ref", roles)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	const issuer = "https://sso.example.test"

	if err := d.Probe(ctx); err != nil {
		t.Fatalf("the probe fails against a directory holding the tenant's group: %v", reason(err))
	}
	ana, err := d.Resolve(ctx, Person{UserID: "u-ana", Issuer: issuer, Subject: people["ana."+SubAttribute]})
	switch {
	case err != nil:
		t.Fatalf("ana by sso-sub: %v", reason(err))
	case !ana.Found || ana.UID != "ana" || ana.EntryUUID == "" || !ana.InPeople || !ana.InTenant || !slices.Equal(ana.Roles, []string{"editor"}):
		t.Fatalf("ana by sso-sub: found %t, uid ana %t, people %t, tenant %t, roles %v", ana.Found, ana.UID == "ana",
			ana.InPeople, ana.InTenant, ana.Roles)
	}
	byUUID, err := d.Resolve(ctx, Person{UserID: "u-ana", Issuer: issuer, Subject: "not-a-subject", EntryUUID: ana.EntryUUID})
	if err != nil || !byUUID.Found || byUUID.UID != "ana" || byUUID.EntryUUID != ana.EntryUUID {
		t.Fatalf("ana by entryUUID: found %t, the same entry %t, %v", byUUID.Found, byUUID.EntryUUID == ana.EntryUUID, reason(err))
	}
	asLDAP, err := d.Resolve(ctx, Person{UserID: "u-ana", Issuer: Issuer, Subject: ana.EntryUUID})
	if err != nil || !asLDAP.Found || asLDAP.UID != "ana" {
		t.Fatalf("ana as an ldap identity: found %t, %v", asLDAP.Found, reason(err))
	}
	bob, err := d.Resolve(ctx, Person{UserID: "u-bob", Issuer: issuer, Subject: "not-a-subject", DirectoryUserID: "bob"})
	if err != nil || !bob.Found || bob.UID != "bob" || bob.InPeople || !bob.InTenant || len(bob.Roles) != 0 {
		t.Fatalf("bob by user id: found %t, people %t, tenant %t, roles %v, %v", bob.Found, bob.InPeople, bob.InTenant, bob.Roles, reason(err))
	}
	carol, err := d.Resolve(ctx, Person{UserID: "u-carol", Issuer: issuer, Subject: "not-a-subject", EntryUUID: "not-an-entry-uuid",
		DirectoryUserID: "carol"})
	if err != nil || !carol.Found || carol.UID != "carol" || carol.InTenant || !slices.Equal(carol.Roles, []string{"editor"}) {
		t.Fatalf("carol, rebuilt, by user id: found %t, tenant %t, roles %v, %v", carol.Found, carol.InTenant, carol.Roles, reason(err))
	}
	gone, err := d.Resolve(ctx, Person{UserID: "u-gone", Issuer: issuer, Subject: "not-a-subject", EntryUUID: "not-an-entry-uuid",
		DirectoryUserID: "nobody"})
	if err != nil || gone.Found {
		t.Fatalf("a person the directory does not hold: found %t, %v", gone.Found, reason(err))
	}
	// A tenant whose group the directory does not hold fails the probe.
	other, err := NewDirectory(settings, "nogroup", roles)
	if err != nil {
		t.Fatal(err)
	}
	var down *UnavailableError
	if err := other.Probe(ctx); !errors.As(err, &down) || down.Reason != "probe_tenant_group" {
		t.Fatalf("the probe of a tenant without its group: %v, want a failure at the tenant group", reason(err))
	}
}

// reason names an error by the kit's reason and class only: the directory's text can hold a DN.
func reason(err error) string {
	var down *UnavailableError
	switch {
	case err == nil:
		return "no error"
	case errors.As(err, &down):
		return "unavailable: " + down.Reason + " (" + down.Class() + ")"
	}
	return "an error that is not unavailable"
}

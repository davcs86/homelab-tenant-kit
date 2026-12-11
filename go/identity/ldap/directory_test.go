package ldap

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	goldap "github.com/go-ldap/ldap/v3"

	"github.com/davcs86/homelab-tenant-kit/go/internal/kittest"
	"github.com/davcs86/homelab-tenant-kit/go/internal/ldaptest"
)

// The OIDC issuer the directory tests' SSO identities name; any issuer but ldap and local is single sign-on's.
const ssoIssuer = "https://sso.example.test"

// member adds a person as LLDAP holds one: uid, entryUUID, sso-sub when sub is set, and memberOf for groups (by cn).
func (d *dir) member(uid, uuid, sub string, groups ...string) {
	attrs := map[string][]string{"uid": {uid}, "entryUUID": {uuid}, "objectClass": {"person"}}
	if sub != "" {
		attrs[subAttribute] = []string{sub}
	}
	for _, g := range groups {
		attrs["memberOf"] = append(attrs["memberOf"], group(g))
	}
	d.srv.Replace(ldaptest.Entry{DN: dn(uid), Password: "unused-" + uid, Attrs: attrs})
}

// tenantGroup adds the tenant's group holding members (by uid), as LLDAP lists a group's members.
func (d *dir) tenantGroup(members ...string) {
	var dns []string
	for _, m := range members {
		dns = append(dns, dn(m))
	}
	d.srv.Replace(ldaptest.Entry{DN: group(tenant), Attrs: map[string][]string{"cn": {tenant}, "member": dns,
		"objectClass": {"groupOfUniqueNames"}}})
}

// directory returns the resolver over d, with the reference roles and short timeouts.
func (d *dir) directory(t *testing.T) *Directory {
	t.Helper()
	dir, err := NewDirectory(d.settings, tenant, kittest.Roles(t, kittest.RolesYAML))
	if err != nil {
		t.Fatal(err)
	}
	dir.src.dialTimeout, dir.src.bindTimeout, dir.src.searchTimeout = time.Second, 500*time.Millisecond, 500*time.Millisecond
	return dir
}

// wantAnswer fails unless a was found as uuid and uid.
func wantAnswer(t *testing.T, a Answer, err error, uuid, uid string) {
	t.Helper()
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if !a.Found || a.EntryUUID != uuid || a.UID != uid {
		t.Fatalf("answer %+v: want %s found as %s", a, uid, uuid)
	}
}

// TestResolveBySSOSub: an SSO identity with no stored entryUUID is found by sso-sub, the OIDC subject the platform
// writes (spec 2026-12-09 decision 20), never by the app's username.
func TestResolveBySSOSub(t *testing.T) {
	d := plainDir(t)
	d.member("ana", "uuid-ana", "sub-ana", tenant, "ref-editor", peopleGroup)
	// The recorded user id names someone else: sso-sub comes first.
	d.member("bob", "uuid-bob", "sub-bob", tenant)
	a, err := d.directory(t).Resolve(context.Background(), Person{UserID: "u-1", Issuer: ssoIssuer, Subject: "sub-ana", DirectoryUserID: "bob"})
	wantAnswer(t, a, err, "uuid-ana", "ana")
	if f := d.srv.Filters(); !slices.Contains(f, "("+subAttribute+"=sub-ana)") || slices.ContainsFunc(f, func(s string) bool { return strings.Contains(s, "uid=bob") }) {
		t.Fatalf("filters %q: want sso-sub only", f)
	}
}

// TestResolveByUserID: an SSO identity whose subject no entry holds as sso-sub (the deploy has not reconciled it yet) is
// found by the LLDAP user id recorded at sign-in.
func TestResolveByUserID(t *testing.T) {
	d := plainDir(t)
	d.member("ana", "uuid-ana", "", tenant, peopleGroup)
	a, err := d.directory(t).Resolve(context.Background(), Person{UserID: "u-1", Issuer: ssoIssuer, Subject: "sub-ana", DirectoryUserID: "ana"})
	wantAnswer(t, a, err, "uuid-ana", "ana")
	// Without a recorded user id there is nothing else to ask by: not found.
	a, err = d.directory(t).Resolve(context.Background(), Person{UserID: "u-1", Issuer: ssoIssuer, Subject: "sub-ana"})
	if err != nil || a.Found {
		t.Fatalf("answer %+v, %v: want not found", a, err)
	}
}

// TestResolveByEntryUUID: a stored entryUUID is asked first, whatever the subject and user id say.
func TestResolveByEntryUUID(t *testing.T) {
	d := plainDir(t)
	d.member("ana", "uuid-ana", "sub-other", tenant)
	d.member("bob", "uuid-bob", "sub-ana", tenant)
	a, err := d.directory(t).Resolve(context.Background(), Person{UserID: "u-1", Issuer: ssoIssuer, Subject: "sub-ana",
		EntryUUID: "uuid-ana", DirectoryUserID: "bob"})
	wantAnswer(t, a, err, "uuid-ana", "ana")
	if f := d.srv.Filters(); len(f) == 0 || !slices.Contains(f, "(entryUUID=uuid-ana)") || slices.ContainsFunc(f, func(s string) bool {
		return strings.Contains(s, subAttribute) || strings.Contains(s, "uid=")
	}) {
		t.Fatalf("filters %q: want entryUUID only", f)
	}
}

// TestResolveNewEntryUUIDAfterRebuild: a stored entryUUID no entry holds any more (people recreated by hand in a rebuilt
// directory) is re-resolved by sso-sub, else by user id, and the entry is returned under its new entryUUID.
func TestResolveNewEntryUUIDAfterRebuild(t *testing.T) {
	d := plainDir(t)
	d.member("ana", "uuid-ana-2", "sub-ana", tenant)
	d.member("carol", "uuid-carol-2", "", tenant)
	dir := d.directory(t)
	a, err := dir.Resolve(context.Background(), Person{UserID: "u-1", Issuer: ssoIssuer, Subject: "sub-ana", EntryUUID: "uuid-ana-1"})
	wantAnswer(t, a, err, "uuid-ana-2", "ana")
	a, err = dir.Resolve(context.Background(), Person{UserID: "u-3", Issuer: ssoIssuer, Subject: "sub-carol", EntryUUID: "uuid-carol-1",
		DirectoryUserID: "carol"})
	wantAnswer(t, a, err, "uuid-carol-2", "carol")
}

// TestResolveLDAPIdentitySubjectIsEntryUUID: an ldap identity's subject is its entryUUID, asked when none is stored;
// sso-sub is never asked for it, and a rebuilt entry is found by the recorded user id.
func TestResolveLDAPIdentitySubjectIsEntryUUID(t *testing.T) {
	d := plainDir(t)
	d.member("ana", "uuid-ana", "uuid-bob", tenant)
	d.member("bob", "uuid-bob-2", "", tenant)
	dir := d.directory(t)
	a, err := dir.Resolve(context.Background(), Person{UserID: "u-1", Issuer: Issuer, Subject: "uuid-ana"})
	wantAnswer(t, a, err, "uuid-ana", "ana")
	a, err = dir.Resolve(context.Background(), Person{UserID: "u-2", Issuer: Issuer, Subject: "uuid-bob", DirectoryUserID: "bob"})
	wantAnswer(t, a, err, "uuid-bob-2", "bob")
	if slices.ContainsFunc(d.srv.Filters(), func(s string) bool { return strings.Contains(s, subAttribute) }) {
		t.Fatalf("filters %q: an ldap identity was looked up by sso-sub", d.srv.Filters())
	}
}

// TestResolveNotFound: an entry gone, and found neither by sso-sub nor by user id, is an answer (not found), never an
// error; a local identity, and an ambiguous answer, are errors, which count as no answer.
func TestResolveNotFound(t *testing.T) {
	d := plainDir(t)
	dir := d.directory(t)
	a, err := dir.Resolve(context.Background(), Person{UserID: "u-1", Issuer: ssoIssuer, Subject: "sub-gone", EntryUUID: "uuid-gone",
		DirectoryUserID: "gone"})
	if err != nil || a.Found || a.EntryUUID != "" || a.UID != "" || len(a.Roles) != 0 {
		t.Fatalf("answer %+v, %v: want not found", a, err)
	}
	if _, err := dir.Resolve(context.Background(), Person{UserID: "u-1", Issuer: "local", Subject: "u-1"}); err == nil {
		t.Fatal("a local identity was resolved")
	}
	// The service account is no person, whatever user id names it.
	a, err = dir.Resolve(context.Background(), Person{UserID: "u-1", Issuer: ssoIssuer, Subject: "sub-x", DirectoryUserID: "svc-ref"})
	if err != nil || a.Found {
		t.Fatalf("the service account: answer %+v, %v; want not found", a, err)
	}
	// Two entries holding one sso-sub decide nothing.
	d.member("ana", "uuid-ana", "sub-twice", tenant)
	d.member("bob", "uuid-bob", "sub-twice", tenant)
	a, err = dir.Resolve(context.Background(), Person{UserID: "u-1", Issuer: ssoIssuer, Subject: "sub-twice"})
	var down *UnavailableError
	if !errors.As(err, &down) || down.Reason != "ambiguous" || a.Found {
		t.Fatalf("answer %+v, %v: want unavailable, ambiguous", a, err)
	}
	// A directory that fails is no answer either, and the error names no subject, uid or DN.
	d.srv.Fail(ldaptest.Failure{Search: true, Code: goldap.LDAPResultBusy, Message: "busy reading " + dn("ana")})
	_, err = dir.Resolve(context.Background(), Person{UserID: "u-1", Issuer: ssoIssuer, Subject: "sub-ana", DirectoryUserID: "ana"})
	if !errors.As(err, &down) || down.Reason != "search" || down.Class() != "ldap_result_51" {
		t.Fatalf("err %v: want unavailable at search", err)
	}
	for _, leak := range []string{"sub-ana", dn("ana")} {
		if strings.Contains(down.Reason+down.Class(), leak) {
			t.Fatalf("the reason or class holds %q", leak)
		}
	}
}

// TestAnswerFlagsPeopleTenantRoles: an answer says whether the entry is in sso_people and in the tenant's group, and
// which of the tenant's roles its groups <tenant>-<role> grant.
func TestAnswerFlagsPeopleTenantRoles(t *testing.T) {
	d := plainDir(t)
	d.member("ana", "uuid-ana", "", tenant, peopleGroup, "ref-editor", "ref-reader", "ref-unknown", "other-admin")
	d.member("bob", "uuid-bob", "", tenant)
	d.member("carol", "uuid-carol", "", peopleGroup, "ref-editor")
	dir := d.directory(t)
	for _, c := range []struct {
		uid              string
		people, inTenant bool
		roles            []string
	}{
		{"ana", true, true, []string{"editor", "reader"}},
		{"bob", false, true, nil},
		{"carol", true, false, []string{"editor"}},
	} {
		a, err := dir.Resolve(context.Background(), Person{UserID: "u", Issuer: ssoIssuer, Subject: "sub-" + c.uid, DirectoryUserID: c.uid})
		wantAnswer(t, a, err, "uuid-"+c.uid, c.uid)
		if a.InPeople != c.people || a.InTenant != c.inTenant || !slices.Equal(a.Roles, c.roles) {
			t.Errorf("%s: answer %+v, want people %t, tenant %t, roles %v", c.uid, a, c.people, c.inTenant, c.roles)
		}
	}
}

// TestProbe: the sanity probe passes when the tenant's group exists with a member and the bind account reads its own
// entry.
func TestProbe(t *testing.T) {
	d := plainDir(t)
	d.member("ana", "uuid-ana", "", tenant)
	d.tenantGroup("ana")
	if err := d.directory(t).Probe(context.Background()); err != nil {
		t.Fatalf("probe: %v", err)
	}
}

// TestProbeFailsOnEmptyTenantGroup: a missing tenant group, or one without a member, fails the probe (spec 2026-12-09
// decision 20), so no absence counts in that pass.
func TestProbeFailsOnEmptyTenantGroup(t *testing.T) {
	d := plainDir(t)
	dir := d.directory(t)
	var down *UnavailableError
	if err := dir.Probe(context.Background()); !errors.As(err, &down) || down.Reason != "probe_tenant_group" {
		t.Fatalf("no tenant group: %v, want the probe to fail at the tenant group", err)
	}
	d.tenantGroup()
	if err := dir.Probe(context.Background()); !errors.As(err, &down) || down.Reason != "probe_tenant_group" {
		t.Fatalf("an empty tenant group: %v, want the probe to fail at the tenant group", err)
	}
}

// TestProbeFailsWhenBindCannotReadItself: a bind account that cannot read its own entry (a directory answering
// searches with nothing) fails the probe, as does a directory that cannot be reached.
func TestProbeFailsWhenBindCannotReadItself(t *testing.T) {
	srv := ldaptest.Start(t)
	d := &dir{srv: srv, svcDN: dn("svc-ref"), svcPass: "svc-test-password", people: map[string]string{}}
	srv.Add(ldaptest.Entry{DN: d.svcDN, Password: d.svcPass, Reader: true, Unreadable: true, Attrs: map[string][]string{"uid": {"svc-ref"},
		"objectClass": {"person"}}})
	d.settings = Settings{URL: srv.URL, BaseDN: base, BindDN: d.svcDN, BindPassword: d.svcPass}
	t.Cleanup(func() { srv.WaitClosed(t) })
	d.member("ana", "uuid-ana", "", tenant)
	d.tenantGroup("ana")
	dir := d.directory(t)
	var down *UnavailableError
	if err := dir.Probe(context.Background()); !errors.As(err, &down) || down.Reason != "probe_bind_entry" {
		t.Fatalf("probe: %v, want a failure at the bind account's entry", err)
	}
	srv.Stop()
	if err := dir.Probe(context.Background()); !errors.As(err, &down) || down.Reason != "dial" {
		t.Fatalf("probe of a stopped directory: %v, want unavailable at dial", err)
	}
}

// TestNewDirectoryChecksTheSettings: the resolver takes the sign-in source's settings rule.
func TestNewDirectoryChecksTheSettings(t *testing.T) {
	_, err := NewDirectory(Settings{URL: "ldap://directory.example.test:3890", BaseDN: base, BindDN: dn("svc"), BindPassword: "x"},
		tenant, kittest.Roles(t, kittest.RolesYAML))
	if err == nil || !strings.Contains(err.Error(), "LDAP_URL") {
		t.Fatalf("err %v, want a refusal naming LDAP_URL", err)
	}
}

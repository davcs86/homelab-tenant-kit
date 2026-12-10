package ldap

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	goldap "github.com/go-ldap/ldap/v3"
)

// The platform's names (homelab-platform v0.3.0 scripts/sso_sync.py SUB_ATTRIBUTE and PEOPLE_GROUP).
const (
	subAttribute = "sso-sub"
	peopleGroup  = "sso_people"
)

// resultCode names an LDAP failure by its result code only: the request and the answer may hold a subject.
func resultCode(err error) string {
	var e *goldap.Error
	if !errors.As(err, &e) {
		return "not an LDAP result"
	}
	name, ok := goldap.LDAPResultCodeMap[e.ResultCode]
	if !ok {
		name = "unknown"
	}
	return "LDAP result " + strconv.Itoa(int(e.ResultCode)) + " (" + name + ")"
}

// TestPlatformDirectoryReadsHiddenSSOSub is the spec's probe (2026-12-09 §6.8): against the platform's pinned
// directory image, the tenant's read-only service account (in lldap_strict_readonly only, as the platform creates it)
// (a) reads a person's sso-sub, which the platform creates hidden and not editable; (b) finds the person under
// ou=people by a filter on sso-sub; (c) reads entryUUID; and (d) reads memberOf, sso_people included.
// scripts/ldap-integration-test.sh starts and fills the directory: ana in ref, ref-editor and sso_people with an
// sso-sub; bob in ref with an sso-sub; carol in ref-editor. No failure message holds an sso-sub or an entryUUID.
func TestPlatformDirectoryReadsHiddenSSOSub(t *testing.T) {
	dir := os.Getenv("TENANTKIT_TEST_LDAP")
	if dir == "" {
		t.Skip("TENANTKIT_TEST_LDAP is unset: scripts/ldap-integration-test.sh runs this against the platform's directory")
	}
	env := readPairs(t, filepath.Join(dir, "directory.env"))
	people := readPairs(t, filepath.Join(dir, "people"))
	settings := Settings{URL: env["LDAP_URL"], BaseDN: env["LDAP_BASE_DN"], BindDN: env["LDAP_BIND_DN"],
		BindPassword: env["LDAP_BIND_PASSWORD"], CAFile: env["LDAP_CA_FILE"]}
	anaSub, bobSub := people["ana."+subAttribute], people["bob."+subAttribute]
	if anaSub == "" || bobSub == "" || anaSub == bobSub {
		t.Fatalf("the people file needs two different %s values, for ana and bob", subAttribute)
	}
	peopleDN := "ou=people," + settings.BaseDN
	anaDN, bobDN := "uid=ana,"+peopleDN, "uid=bob,"+peopleDN
	ssoPeopleDN := "cn=" + peopleGroup + ",ou=groups," + settings.BaseDN

	pem, err := os.ReadFile(settings.CAFile)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(pem)
	dial := func(t *testing.T, dn, password string) *goldap.Conn {
		t.Helper()
		conn, err := goldap.DialURL(settings.URL, goldap.DialWithTLSConfig(&tls.Config{RootCAs: pool, ServerName: "localhost"}))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		if err := conn.Bind(dn, password); err != nil {
			t.Fatalf("bind: %s", resultCode(err))
		}
		return conn
	}
	attrs := []string{subAttribute, "entryUUID", "memberOf"}
	base := func(t *testing.T, conn *goldap.Conn, dn string) *goldap.Entry {
		t.Helper()
		res, err := conn.Search(goldap.NewSearchRequest(dn, goldap.ScopeBaseObject, goldap.NeverDerefAliases, 1, 5, false,
			"(objectClass=*)", attrs, nil))
		if err != nil {
			t.Fatalf("base search: %s", resultCode(err))
		}
		if len(res.Entries) != 1 {
			t.Fatalf("base search: %d entries, want 1", len(res.Entries))
		}
		return res.Entries[0]
	}
	memberOf := func(e *goldap.Entry, groupDN string) bool {
		return slices.ContainsFunc(e.GetEqualFoldAttributeValues("memberOf"), func(v string) bool {
			return strings.EqualFold(v, groupDN)
		})
	}
	service := dial(t, settings.BindDN, settings.BindPassword)

	var anaUUID string
	t.Run("the read-only account reads sso-sub, entryUUID and memberOf", func(t *testing.T) {
		ana := base(t, service, anaDN)
		if subs := ana.GetEqualFoldAttributeValues(subAttribute); len(subs) != 1 || subs[0] != anaSub {
			t.Errorf("(a) ana's %s: %d values, matching %t; want exactly the one written", subAttribute, len(subs),
				slices.Contains(subs, anaSub))
		}
		uuids := ana.GetEqualFoldAttributeValues("entryUUID")
		if len(uuids) != 1 || uuids[0] == "" {
			t.Fatalf("(c) ana's entryUUID: %d values, want one", len(uuids))
		}
		anaUUID = uuids[0]
		if !memberOf(ana, ssoPeopleDN) {
			t.Errorf("(d) ana's memberOf (%d values) lacks %s", len(ana.GetEqualFoldAttributeValues("memberOf")), peopleGroup)
		}
	})
	t.Run("a filter on sso-sub under ou=people finds exactly the person", func(t *testing.T) {
		for _, scope := range []int{goldap.ScopeSingleLevel, goldap.ScopeWholeSubtree} {
			res, err := service.Search(goldap.NewSearchRequest(peopleDN, scope, goldap.NeverDerefAliases, 2, 5, false,
				"("+subAttribute+"="+goldap.EscapeFilter(anaSub)+")", []string{"uid", "entryUUID"}, nil))
			if err != nil {
				t.Fatalf("(b) %s search: %s", goldap.ScopeMap[scope], resultCode(err))
			}
			if len(res.Entries) != 1 || !strings.EqualFold(res.Entries[0].DN, anaDN) {
				t.Fatalf("(b) %s search: %d entries, ana's %t; want exactly ana", goldap.ScopeMap[scope], len(res.Entries),
					len(res.Entries) == 1 && strings.EqualFold(res.Entries[0].DN, anaDN))
			}
			if anaUUID != "" && res.Entries[0].GetEqualFoldAttributeValue("entryUUID") != anaUUID {
				t.Errorf("(b) %s search: the entry's entryUUID is not the base search's", goldap.ScopeMap[scope])
			}
		}
	})
	t.Run("a person outside sso_people has no sso_people in memberOf", func(t *testing.T) {
		bob := base(t, service, bobDN)
		if memberOf(bob, ssoPeopleDN) {
			t.Errorf("(d) bob's memberOf holds %s", peopleGroup)
		}
		if !memberOf(bob, "cn=ref,ou=groups,"+settings.BaseDN) {
			t.Errorf("(d) bob's memberOf (%d values) lacks ref", len(bob.GetEqualFoldAttributeValues("memberOf")))
		}
		if subs := bob.GetEqualFoldAttributeValues(subAttribute); len(subs) != 1 || subs[0] != bobSub {
			t.Errorf("(a) bob's %s: %d values, matching %t; want exactly the one written", subAttribute, len(subs),
				slices.Contains(subs, bobSub))
		}
	})
	t.Run("ana's subject at ldap is the entryUUID the read-only account reads", func(t *testing.T) {
		src, err := New(settings, "ref")
		if err != nil {
			t.Fatal(err)
		}
		res, err := src.Authenticate(context.Background(), "ana", people["ana"])
		if err != nil {
			t.Fatal(err)
		}
		if anaUUID == "" || res.Subject != anaUUID {
			t.Errorf("(c) the source's subject for ana is not the entryUUID the base search read")
		}
	})
}

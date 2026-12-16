package ldap

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/davcs86/homelab-tenant-kit/go/internal/kittest"
)

// TestDirectoryAnswersWithTheRoleRules: an answer never holds a grant-only role, whatever groups the person is in, and
// the directory says its role set, so role refresh and the import's pre-flight apply grant_only and exclusive (spec
// 2026-12-09 §6.9). An exclusive pair is answered as the groups give it: deciding is the refresh's.
func TestDirectoryAnswersWithTheRoleRules(t *testing.T) {
	d := plainDir(t)
	d.member("ana", "uuid-ana", "sub-ana", tenant, "ref-editor", "ref-reader", "ref-guardian", peopleGroup)
	rs := kittest.Roles(t, `roles:
  reader: [report:read]
  editor: [report:read, report:write]
  guardian: [report:read, report:write]
grant_only:
  guardian: {holders: [reader]}
exclusive:
  - [editor, reader]
`)
	dir, err := NewDirectory(d.settings, tenant, rs)
	if err != nil {
		t.Fatal(err)
	}
	dir.src.dialTimeout, dir.src.bindTimeout, dir.src.searchTimeout = time.Second, 500*time.Millisecond, 500*time.Millisecond
	a, err := dir.Resolve(context.Background(), Person{UserID: "u-1", Issuer: ssoIssuer, Subject: "sub-ana"})
	wantAnswer(t, a, err, "uuid-ana", "ana")
	if !slices.Equal(a.Roles, []string{"editor", "reader"}) {
		t.Fatalf("roles %v, want [editor reader]", a.Roles)
	}
	if !dir.RoleSet().IsGrantOnly("guardian") {
		t.Fatal("the directory does not say its role set")
	}
}

package sessionsvc

import (
	"context"
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"

	"github.com/davcs86/homelab-tenant-kit/go/acl"
	"github.com/davcs86/homelab-tenant-kit/go/directory"
	identityv1 "github.com/davcs86/homelab-tenant-kit/go/gen/tenantkit/identity/v1"
	"github.com/davcs86/homelab-tenant-kit/go/identity/local"
)

// familyRoles is happybabytracker's access model (spec 2026-12-09 §6.9, §8.3) for tenant ref: guardian is given only
// by a grant, to a parent; admin and parent are exclusive.
const familyRoles = `roles:
  admin: [tenantkit_users:read, tenantkit_users:manage]
  parent: [report:read]
  guardian: [report:read, report:write]
grant_only:
  guardian: {holders: [parent]}
exclusive:
  - [admin, parent]
`

// TestSignInThroughTheProviderRefusesRoleConflicts is the sign-in row for single sign-on: a person whose groups give
// both admin and parent may not sign in; a new one is not created, and a holder's sessions end, since the roles the
// directory gives are recorded. A grant-only group gives nothing.
func TestSignInThroughTheProviderRefusesRoleConflicts(t *testing.T) {
	e := newOIDCEnvWith(t, familyRoles, &syncBuffer{}, AuthModeOIDC, "", WithSignInChanges(directory.SignIn))
	_, err := e.create(person("sub-new", "new", "ref-admin", "ref-parent"))
	wantCode(t, err, connect.CodePermissionDenied)
	if n := e.wrote(t); n != 0 {
		t.Fatalf("a refused new person wrote %d rows", n)
	}
	pam, err := e.create(person("sub-pam", "pam", "ref-parent", "ref-guardian"))
	if err != nil {
		t.Fatal(err)
	}
	if roles := pam.GetUser().GetRoles(); !slices.Equal(roles, []string{"parent"}) {
		t.Fatalf("roles %v, want [parent]", roles)
	}
	_, err = e.create(person("sub-pam", "pam", "ref-admin", "ref-parent"))
	wantCode(t, err, connect.CodePermissionDenied)
	if !strings.Contains(err.Error(), "this account may not sign in here") {
		t.Fatalf("refusal %v", err)
	}
	_, err = e.client.WhoAmI(context.Background(), userReq(pam.GetSessionToken(), &identityv1.WhoAmIRequest{}))
	wantCode(t, err, connect.CodeUnauthenticated)
	if _, err := e.create(person("sub-pam", "pam", "ref-parent")); err != nil {
		t.Fatalf("resolved in the directory: %v", err)
	}
}

// TestPasswordSignInRefusesRoleConflicts is the sign-in row for passwords: a local user holding admin and parent (from
// before exclusive) may not sign in, and the refusal is audited by id, never by name; a grant-only role held by
// assignment is not among the roles a sign-in or WhoAmI reports.
func TestPasswordSignInRefusesRoleConflicts(t *testing.T) {
	logs := &syncBuffer{}
	e := newOIDCEnvWith(t, familyRoles, logs, AuthModeBoth, "")
	ctx := context.Background()
	const pw = "a test password, long enough"
	user := func(name string, roles ...string) string {
		id, err := local.Create(ctx, e.db, name, pw)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range roles {
			if err := acl.Assign(ctx, e.db, id, r); err != nil { // no rules: data from before them
				t.Fatal(err)
			}
		}
		return id
	}
	signIn := func(name string) (*identityv1.SignInResponse, error) {
		res, err := e.client.SignIn(ctx, internalReq(&identityv1.SignInRequest{Username: name, Password: pw, ClientAddress: "192.0.2.1"}))
		if err != nil {
			return nil, err
		}
		return res.Msg, nil
	}
	cid := user("cid", "admin", "parent")
	_, err := signIn("cid")
	wantCode(t, err, connect.CodePermissionDenied)
	if n := e.count(t, "sessions"); n != 0 {
		t.Fatalf("a refused sign-in left %d sessions", n)
	}
	if !strings.Contains(logs.String(), `"target_id":"`+cid+`"`) || !strings.Contains(logs.String(), `"outcome":"role_conflict"`) ||
		strings.Contains(logs.String(), "cid") {
		t.Fatalf("the refusal is not audited by id only:\n%s", logs.String())
	}

	user("pog", "parent", "guardian")
	res, err := signIn("pog")
	if err != nil {
		t.Fatal(err)
	}
	u := res.GetUser()
	if !slices.Equal(u.GetRoles(), []string{"parent"}) || slices.Contains(u.GetPermissions(), "report:write") {
		t.Fatalf("sign-in reports %v %v", u.GetRoles(), u.GetPermissions())
	}
	who := e.whoAmI(t, res.GetSessionToken())
	if !slices.Equal(who.GetRoles(), []string{"parent"}) || slices.Contains(who.GetPermissions(), "report:write") {
		t.Fatalf("WhoAmI reports %v %v", who.GetRoles(), who.GetPermissions())
	}
}

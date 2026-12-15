package useradmin_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/davcs86/homelab-tenant-kit/go/acl"
	"github.com/davcs86/homelab-tenant-kit/go/identity"
	"github.com/davcs86/homelab-tenant-kit/go/internal/kittest"
	"github.com/davcs86/homelab-tenant-kit/go/useradmin"
)

// familyRoles is happybabytracker's access model (spec 2026-12-09 §6.9, §8.3): admin manages users; guardian is given
// only by a grant, to a parent; admin and parent are exclusive.
const familyRoles = `roles:
  admin: [tenantkit_users:read, tenantkit_users:manage]
  parent: [report:read]
  guardian: [report:read, report:write]
grant_only:
  guardian: {holders: [parent]}
exclusive:
  - [admin, parent]
`

// auditLines decodes the JSON lines in logs.
func auditLines(t *testing.T, logs *bytes.Buffer) []auditLine {
	t.Helper()
	var out []auditLine
	for _, line := range strings.Split(strings.TrimSpace(logs.String()), "\n") {
		if line == "" {
			continue
		}
		var l auditLine
		if err := json.Unmarshal([]byte(line), &l); err != nil {
			t.Fatalf("%v: %q", err, line)
		}
		out = append(out, l)
	}
	return out
}

// TestAssignAndCreateRefuseRoleRules is the user-administration row (the RPCs' and the CLI's operations): AssignRole
// and CreateUser refuse a grant-only role and an exclusive pair, write nothing, and audit the refusal by id.
func TestAssignAndCreateRefuseRoleRules(t *testing.T) {
	db, rs := kittest.OpenWith(t, familyRoles)
	ctx := context.Background()
	var logs bytes.Buffer
	admin := useradmin.New(db, rs, slog.New(slog.NewJSONHandler(&logs, nil)))
	host := useradmin.HostOperator
	pam := create(t, db, "pam", "parent")

	if err := admin.AssignRole(ctx, host, pam, "guardian"); !errors.Is(err, acl.ErrGrantOnly) {
		t.Fatalf("assign a grant-only role: %v", err)
	}
	if err := admin.AssignRole(ctx, host, pam, "admin"); !errors.Is(err, acl.ErrRoleConflict) {
		t.Fatalf("assign the exclusive partner: %v", err)
	}
	if _, err := admin.CreateUser(ctx, host, "gil", pw, "guardian"); !errors.Is(err, acl.ErrGrantOnly) {
		t.Fatalf("create with a grant-only role: %v", err)
	}
	if _, err := admin.CreateUser(ctx, host, "cid", pw, "admin", "parent"); !errors.Is(err, acl.ErrRoleConflict) {
		t.Fatalf("create with an exclusive pair: %v", err)
	}
	if n := count(t, db, `SELECT count(*) FROM users`); n != 1 {
		t.Fatalf("%d users after refused creations, want 1", n)
	}
	if roles, err := acl.UserRoles(ctx, db, pam); err != nil || !slices.Equal(roles, []string{"parent"}) {
		t.Fatalf("pam's roles %v, %v", roles, err)
	}
	var got []string
	for _, l := range auditLines(t, &logs) {
		got = append(got, l.Action+" "+l.Target+" "+l.Outcome)
	}
	want := []string{"AssignRole " + pam + " invalid", "AssignRole " + pam + " role_conflict", "CreateUser  invalid",
		"CreateUser  role_conflict"}
	if !slices.Equal(got, want) {
		t.Fatalf("audit lines %q, want %q", got, want)
	}
	// A role set without the rules assigns as before.
	plain := useradmin.New(db, acl.RoleSet{}, nil)
	if err := plain.AssignRole(ctx, host, pam, "admin"); err != nil {
		t.Fatal(err)
	}
}

// TestSignInRefusesRoleConflicts is the sign-in row: a person whose groups give both of an exclusive pair is refused
// with acl.ErrRoleConflict. A new person is not created; a holder's roles are recorded as the directory gives them, the
// change told in the same transaction (which ends their sessions), and the refusal audited by id. A person whose groups
// give a role that can never hold grants (admin) while they hold one is refused the same way; GroupRoles never gives a
// grant-only role. Linking a signed-in user to such a person is refused and links nothing.
func TestSignInRefusesRoleConflicts(t *testing.T) {
	db, rs := kittest.OpenWith(t, familyRoles)
	ctx := context.Background()
	var logs bytes.Buffer
	var told []string
	changes := func(_ context.Context, _ *sql.Tx, userID string, from, to []string, _ time.Time) error {
		told = append(told, userID+" "+strings.Join(from, ",")+" > "+strings.Join(to, ","))
		return nil
	}
	admin := useradmin.New(db, rs, slog.New(slog.NewJSONHandler(&logs, nil)), useradmin.WithSignInChanges(changes))
	res := func(sub string, groups ...string) identity.Result {
		return identity.Result{Issuer: "https://sso.example.test", Subject: sub, Username: sub, Groups: groups}
	}
	admit := func(sub string, groups ...string) (identity.Admitted, error) {
		return admin.Admit(ctx, res(sub, groups...), "t-", identity.ProvisionAccounts, true)
	}

	if _, err := admit("new", "t-admin", "t-parent"); !errors.Is(err, acl.ErrRoleConflict) {
		t.Fatalf("a new person with both: %v", err)
	}
	if n := count(t, db, `SELECT count(*) FROM users`); n != 0 {
		t.Fatalf("a refused new person was created: %d users", n)
	}

	pam := signIn(t, admin, "pam", "t-parent", "t-guardian")
	if roles, err := acl.UserRoles(ctx, db, pam); err != nil || !slices.Equal(roles, []string{"parent"}) {
		t.Fatalf("a grant-only group gave a role: %v, %v", roles, err)
	}
	told = nil
	logs.Reset()
	adm, err := admit("pam", "t-admin", "t-parent")
	if !errors.Is(err, acl.ErrRoleConflict) || adm.ID != pam {
		t.Fatalf("a holder with both: %+v, %v", adm, err)
	}
	if roles, err := acl.UserRoles(ctx, db, pam); err != nil || !slices.Equal(roles, []string{"admin", "parent"}) {
		t.Fatalf("the holder's roles %v, %v; want the directory's, recorded", roles, err)
	}
	if want := []string{pam + " parent > admin,parent"}; !slices.Equal(told, want) {
		t.Fatalf("told %q, want %q", told, want)
	}
	if l := auditLines(t, &logs); len(l) != 1 || l[0].Action != "ProvisionUser" || l[0].Target != pam || l[0].Outcome != "role_conflict" {
		t.Fatalf("audit lines %+v, want one ProvisionUser of %s refused role_conflict", l, pam)
	}
	if strings.Contains(logs.String(), "pam") {
		t.Fatalf("the audit names the person: %s", logs.String())
	}
	// Resolved in the directory, the person signs in again.
	if _, err := admit("pam", "t-parent"); err != nil {
		t.Fatal(err)
	}

	// An admin holding a grant: refused while the grant stands, admitted once it is gone.
	abe := signIn(t, admin, "abe", "t-parent")
	if err := acl.Grant(ctx, db, abe, "kid", "k1", "guardian"); err != nil {
		t.Fatal(err)
	}
	if _, err := admit("abe", "t-admin"); !errors.Is(err, acl.ErrRoleConflict) {
		t.Fatalf("an admin holding a grant: %v", err)
	}
	if err := acl.Ungrant(ctx, db, abe, "kid", "k1", "guardian"); err != nil {
		t.Fatal(err)
	}
	if _, err := admit("abe", "t-admin"); err != nil {
		t.Fatalf("an admin holding no grant: %v", err)
	}

	// Linking a signed-in user to a person with both.
	lu := create(t, db, "lu", "admin")
	if err := admin.LinkSignedIn(ctx, lu, res("s-lu", "t-admin", "t-parent"), "t-"); !errors.Is(err, acl.ErrRoleConflict) {
		t.Fatalf("link to a person with both: %v", err)
	}
	if n := count(t, db, `SELECT count(*) FROM identities WHERE user_id = $1 AND issuer <> 'local'`, lu); n != 0 {
		t.Fatalf("a refused link wrote %d identities", n)
	}
}

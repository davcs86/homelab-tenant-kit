package admincli_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/davcs86/homelab-tenant-kit/go/acl"
	"github.com/davcs86/homelab-tenant-kit/go/admincli"
	"github.com/davcs86/homelab-tenant-kit/go/identity"
	"github.com/davcs86/homelab-tenant-kit/go/internal/kittest"
)

// familyRoles is happybabytracker's access model (spec 2026-12-09 §6.9, §8.3).
const familyRoles = `roles:
  admin: [tenantkit_users:read, tenantkit_users:manage]
  parent: [report:read]
  guardian: [report:read, report:write]
grant_only:
  guardian: {holders: [parent]}
exclusive:
  - [admin, parent]
`

// withoutTime is an audit line without its time.
func withoutTime(t *testing.T, line string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(line)), &m); err != nil {
		t.Fatalf("%v: %q", err, line)
	}
	delete(m, "time")
	return m
}

// TestGrantRefusesANonHolderAsAnUnknownUser is the CLI's row (spec 2026-12-09 §6.9): grant to a user holding no holder
// role of a grant-only role, or holding an exclusive pair, answers exactly as grant to an unknown username: the same
// error, the same output and the same audit line, which names no target. A holder is granted.
func TestGrantRefusesANonHolderAsAnUnknownUser(t *testing.T) {
	db, rs := kittest.OpenWith(t, familyRoles)
	c := &cli{db: db, rs: rs}
	c.must(t, pw+"\n", "create", "pam", "--role", "parent")
	c.must(t, pw+"\n", "create", "abe", "--role", "admin")
	c.must(t, pw+"\n", "create", "bo", "--role", "parent")
	if _, err := db.Writer().Exec(`INSERT INTO assignments (user_id, role) SELECT id, 'admin' FROM users WHERE username = 'bo'`); err != nil {
		t.Fatal(err)
	}

	unknownErr := c.run("", "grant", "nobody", "report", "r1", "guardian")
	unknownOut, unknownAudit := c.stdout.String(), withoutTime(t, c.stderr.String())
	if !errors.Is(unknownErr, identity.ErrNoUser) {
		t.Fatalf("grant to an unknown username: %v", unknownErr)
	}
	for _, target := range []string{"abe", "bo"} {
		err := c.run("", "grant", target, "report", "r1", "guardian")
		if err != unknownErr || c.stdout.String() != unknownOut {
			t.Errorf("grant to %s: %v, %q; want %v, %q as for an unknown username", target, err, c.stdout.String(), unknownErr, unknownOut)
		}
		if audit := withoutTime(t, c.stderr.String()); !mapsEqual(audit, unknownAudit) {
			t.Errorf("grant to %s audits %v, want %v as for an unknown username", target, audit, unknownAudit)
		}
	}
	c.must(t, "", "grant", "pam", "report", "r1", "guardian")
	var n int
	if err := db.Reader().QueryRow(`SELECT count(*) FROM grants`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("%d grants, %v; want pam's alone", n, err)
	}
}

func mapsEqual(a, b map[string]any) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if w, ok := b[k]; !ok || w != v {
			return false
		}
	}
	return true
}

// TestCLIRunsThePreChangeHook: Env.PreChange runs first in disable, assign, revoke, grant, ungrant and the last unlink,
// and its error aborts the verb, leaving the database as it was (spec 2026-12-09 §6.9, G19).
func TestCLIRunsThePreChangeHook(t *testing.T) {
	db, rs := kittest.OpenWith(t, kittest.AdminRolesYAML)
	ctx := context.Background()
	var ops []string
	var fail error
	env := func(c *cli) admincli.Env {
		return admincli.Env{DB: db, Roles: rs, Stdout: &c.stdout, Stderr: &c.stderr, Issuer: "https://sso.example.test",
			PreChange: func(_ context.Context, _ *sql.Tx, ch acl.Change) error {
				ops = append(ops, strings.TrimSpace(string(ch.Op)+" "+ch.Role+" "+ch.ResourceType+" "+ch.ResourceID))
				return fail
			}}
	}
	c := &cli{db: db, rs: rs}
	c.must(t, pw+"\n", "create", "keeper", "--role", "admin")
	c.must(t, pw+"\n", "create", "ana", "--role", "reader")
	c.must(t, "", "create-external", "sam", "--issuer", "https://sso.example.test", "--subject", "s-sam")
	run := func(args ...string) error {
		c.stdout.Reset()
		c.stderr.Reset()
		return admincli.Run(ctx, env(c), args)
	}
	for _, args := range [][]string{
		{"assign", "ana", "editor"}, {"revoke", "ana", "editor"}, {"grant", "ana", "report", "r1", "reader"},
		{"ungrant", "ana", "report", "r1", "reader"}, {"disable", "ana"}, {"enable", "ana"}, {"unlink", "sam"},
	} {
		if err := run(args...); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
	}
	want := []string{"assign editor", "revoke editor", "grant reader report r1", "ungrant reader report r1", "disable", "unlink"}
	if !slices.Equal(ops, want) {
		t.Fatalf("hook calls %q, want %q", ops, want)
	}

	fail = errors.New("the tenant refuses")
	if err := run("grant", "ana", "report", "r2", "reader"); !errors.Is(err, fail) {
		t.Fatalf("grant with a refusing hook: %v", err)
	}
	if err := run("disable", "ana"); !errors.Is(err, fail) {
		t.Fatalf("disable with a refusing hook: %v", err)
	}
	var grants, disabled int
	if err := db.Reader().QueryRow(`SELECT (SELECT count(*) FROM grants), (SELECT count(*) FROM users WHERE disabled = TRUE)`).Scan(&grants, &disabled); err != nil {
		t.Fatal(err)
	}
	if grants != 0 || disabled != 0 {
		t.Fatalf("a refusing hook left %d grants and %d disabled users", grants, disabled)
	}
}

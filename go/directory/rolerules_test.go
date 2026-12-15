package directory_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/davcs86/homelab-tenant-kit/go/acl"
	"github.com/davcs86/homelab-tenant-kit/go/directory"
	"github.com/davcs86/homelab-tenant-kit/go/identity/ldap"
	"github.com/davcs86/homelab-tenant-kit/go/internal/kittest"
	"github.com/davcs86/homelab-tenant-kit/go/session"
)

// familyRoles is happybabytracker's access model (spec 2026-12-09 §6.9, §8.3): guardian is given only by a grant, to a
// parent; admin and parent are exclusive, so admin can never hold a grant.
const familyRoles = `roles:
  admin: [tenantkit_users:read, tenantkit_users:manage]
  parent: [report:read]
  guardian: [report:read, report:write]
grant_only:
  guardian: {holders: [parent]}
exclusive:
  - [admin, parent]
`

// rulesLDAP is fakeLDAP that, as *ldap.Directory does, says which role set its answers are of.
type rulesLDAP struct {
	*fakeLDAP
	rs acl.RoleSet
}

func (d rulesLDAP) RoleSet() acl.RoleSet { return d.rs }

// newFamilyWorld is newWorld over familyRoles, its directory knowing them.
func newFamilyWorld(t *testing.T) *world {
	db, rs := kittest.OpenWith(t, familyRoles)
	w := &world{t: t, db: db, dir: &fakeLDAP{}, now: t0, log: &bytes.Buffer{}}
	w.r = &directory.Refresher{DB: db, Directory: rulesLDAP{w.dir, rs}, Now: func() time.Time { return w.now },
		Log: slog.New(slog.NewJSONHandler(w.log, nil)), CacheTTL: 2 * time.Minute, Bound: 24 * time.Hour}
	return w
}

// session gives id one more session.
func (w *world) session(id string) {
	w.t.Helper()
	exec(w.t, w.db, `INSERT INTO sessions (token_hash, id, user_id, source, created_at, last_seen_at, expires_at) VALUES ($1, $1, $2, 'oidc', 0, 0, $3)`,
		"h2-"+id, id, w.now.Add(12*time.Hour).Unix())
}

// TestRefreshConflictEndsSessionsOnly is the refresh row (spec 2026-12-09 §6.8, §6.9): a pass that finds a person in
// both admin and parent records the directory's roles and ends their sessions, but records no cleanup, since a conflict
// is no loss; a person holding admin while holding a grant has their sessions ended at every pass. Either one's session
// is refused at its next use. The pass counts the conflicted people and names none.
func TestRefreshConflictEndsSessionsOnly(t *testing.T) {
	w := newFamilyWorld(t)
	ctx := context.Background()
	pam := w.user("pam", "parent")
	abe := w.user("abe", "admin")
	ok := w.user("ok", "parent")
	if err := acl.Grant(ctx, w.db, abe, "kid", "k1", "guardian"); err != nil {
		t.Fatal(err)
	}
	w.dir.people = []*entry{member("pam", "admin", "parent"), member("abe", "admin"), member("ok", "parent")}
	w.pass()
	if roles, n := w.roles(pam), w.sessions(pam); !slices.Equal(roles, []string{"admin", "parent"}) || n != 0 {
		t.Fatalf("pam: roles %v, %d sessions; want the directory's and none", roles, n)
	}
	for _, id := range []string{pam, abe} {
		if _, found := cleanup(t, w.db, id); found {
			t.Fatal("a conflict recorded a cleanup")
		}
	}
	if n := w.sessions(abe); n != 0 {
		t.Fatalf("an admin holding a grant kept %d sessions", n)
	}
	w.untouched(ok, "parent")
	if !strings.Contains(w.log.String(), `"conflicted":2`) {
		t.Fatalf("the pass does not count the conflicted people:\n%s", w.log.String())
	}
	for _, name := range []string{"pam", "abe", pam, abe} {
		if strings.Contains(w.log.String(), name) {
			t.Fatalf("the log names %q:\n%s", name, w.log.String())
		}
	}
	for _, id := range []string{pam, abe} {
		w.session(id)
		if err := w.r.OnSessionUse(ctx, id, w.now.Add(-time.Hour)); !errors.Is(err, session.ErrInvalid) {
			t.Fatalf("a conflicted person's session use: %v", err)
		}
	}
	if err := w.r.OnSessionUse(ctx, ok, w.now.Add(-time.Hour)); err != nil {
		t.Fatalf("an unconflicted person's session use: %v", err)
	}
}

// TestRecheckAppliesResolvedConflicts is the rollback re-check's row (spec 2026-12-09 §6.8): beside the people past the
// 24-hour bound, it re-checks every conflicted directory user, checked recently or not, and applies the directory's
// answer, which resolves the conflict. Other recently checked people are not asked.
func TestRecheckAppliesResolvedConflicts(t *testing.T) {
	w := newFamilyWorld(t)
	cid := w.user("cid", "admin", "parent")
	fine := w.user("fine", "parent")
	for _, id := range []string{cid, fine} {
		exec(t, w.db, `UPDATE users SET checked_at = $1 WHERE id = $2`, w.now.Add(-time.Hour).Unix(), id)
	}
	w.dir.people = []*entry{member("cid", "parent"), member("fine", "parent")}
	got, err := w.r.Recheck(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got != (directory.Rechecked{Checked: 1, Changed: 1}) {
		t.Fatalf("recheck %+v, want one checked and changed", got)
	}
	if roles := w.roles(cid); !slices.Equal(roles, []string{"parent"}) {
		t.Fatalf("cid's roles %v, want [parent]", roles)
	}
	if w.dir.asked != 1 {
		t.Fatalf("the directory was asked %d times, want once", w.dir.asked)
	}
	w.untouched(fine, "parent")
}

// TestFreshCountsAConflictAsHoldingNeither: the cleanup runner's fresh check counts an exclusive conflict, or admin held
// with a grant, as holding neither role (decision 26), so a conflict never cancels a pending cleanup of parent.
func TestFreshCountsAConflictAsHoldingNeither(t *testing.T) {
	db, rs := kittest.OpenWith(t, familyRoles)
	ctx := context.Background()
	pam, abe, ok := person(t, db, "pam"), person(t, db, "abe"), person(t, db, "ok")
	if err := acl.Grant(ctx, db, abe, "kid", "k1", "guardian"); err != nil {
		t.Fatal(err)
	}
	answer := func(roles ...string) ldap.Answer {
		return ldap.Answer{Found: true, EntryUUID: "u", InPeople: true, InTenant: true, Roles: roles}
	}
	d := struct {
		*fakeDirectory
		rulesOnly
	}{&fakeDirectory{answers: map[string]ldap.Answer{"sub-pam": answer("admin", "parent"), "sub-abe": answer("admin"),
		"sub-ok": answer("parent")}}, rulesOnly{rs}}
	for id, want := range map[string][]string{pam: nil, abe: nil, ok: {"parent"}} {
		got, err := directory.Fresh(ctx, db, d, id)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, want) {
			t.Errorf("Fresh = %v, want %v", got, want)
		}
	}

	record(t, db, pam, []string{"parent"}, []string{"parent"}, t0)
	h := &hooks{}
	now := t0.Add(24 * time.Hour)
	r := &directory.Runner{DB: db, Hook: h.hook, Now: func() time.Time { return now }, Log: slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil)),
		Resolve: func(ctx context.Context, userID string) ([]string, error) { return directory.Fresh(ctx, db, d, userID) }}
	pass(t, r)
	if want := []call{{pam, []string{"parent"}, nil}}; !slices.EqualFunc(h.calls, want, func(a, b call) bool {
		return a.UserID == b.UserID && slices.Equal(a.Old, b.Old) && slices.Equal(a.New, b.New)
	}) {
		t.Fatalf("hook calls %v, want %v", h.calls, want)
	}
}

// rulesOnly says which role set a directory's answers are of.
type rulesOnly struct{ rs acl.RoleSet }

func (r rulesOnly) RoleSet() acl.RoleSet { return r.rs }

// TestReenableRefusesAConflict: the CLI's enable of a directory user whose directory roles conflict is refused, and the
// user stays disabled.
func TestReenableRefusesAConflict(t *testing.T) {
	w := newFamilyWorld(t)
	cid := w.user("cid", "parent")
	w.dir.people = []*entry{member("cid", "admin", "parent")}
	enabled := false
	err := w.r.Reenable(context.Background(), cid, func(context.Context) error { enabled = true; return nil })
	if !errors.Is(err, acl.ErrRoleConflict) || enabled {
		t.Fatalf("reenable: %v, enabled %v", err, enabled)
	}
}

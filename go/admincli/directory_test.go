package admincli_test

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/davcs86/homelab-tenant-kit/go/acl"
	"github.com/davcs86/homelab-tenant-kit/go/admincli"
	"github.com/davcs86/homelab-tenant-kit/go/directory"
	"github.com/davcs86/homelab-tenant-kit/go/identity"
	"github.com/davcs86/homelab-tenant-kit/go/identity/ldap"
	"github.com/davcs86/homelab-tenant-kit/go/internal/kittest"
	"github.com/davcs86/homelab-tenant-kit/go/store"
)

const dirIssuer = "https://sso.example.test"

// person is one entry of the fake directory.
type person struct {
	uuid, uid, sub     string
	inPeople, inTenant bool
	roles              []string
}

// fakeDirectory resolves as ldap.Directory does: by a stored entryUUID, then sso-sub, then the recorded user id. err
// fails every resolution; probe fails the probe.
type fakeDirectory struct {
	people []*person
	err    error
	probe  error
}

func (f *fakeDirectory) Resolve(ctx context.Context, p ldap.Person) (ldap.Answer, error) {
	if f.err != nil {
		return ldap.Answer{}, f.err
	}
	for _, match := range []func(*person) bool{
		func(e *person) bool { return p.EntryUUID != "" && e.uuid == p.EntryUUID },
		func(e *person) bool { return e.sub == p.Subject },
		func(e *person) bool { return p.DirectoryUserID != "" && e.uid == p.DirectoryUserID },
	} {
		for _, e := range f.people {
			if match(e) {
				return ldap.Answer{Found: true, EntryUUID: e.uuid, UID: e.uid, InPeople: e.inPeople, InTenant: e.inTenant,
					Roles: slices.Clone(e.roles)}, nil
			}
		}
	}
	return ldap.Answer{}, nil
}

func (f *fakeDirectory) Probe(context.Context) error { return f.probe }

func (f *fakeDirectory) member(name string, roles ...string) *person {
	e := &person{uuid: "uuid-" + name, uid: name, sub: "sub-" + name, inPeople: true, inTenant: true, roles: roles}
	f.people = append(f.people, e)
	return e
}

// dirCLI is the admin CLI of a tenant with tenantkit.yaml's directory, in the API container (Directory set) or not.
type dirCLI struct {
	t      *testing.T
	db     *store.DB
	rs     acl.RoleSet
	dir    *fakeDirectory
	now    time.Time
	hooks  [][]string
	noDir  bool
	stdout bytes.Buffer
	stderr bytes.Buffer
	log    bytes.Buffer

	// unlinkOff is tenantkit.yaml's admin_cli.unlink false.
	unlinkOff bool
}

func newDirCLI(t *testing.T) *dirCLI {
	db, rs := kittest.Open(t)
	return &dirCLI{t: t, db: db, rs: rs, dir: &fakeDirectory{}, now: time.Unix(1_800_000_000, 0)}
}

func (c *dirCLI) env() admincli.Env {
	env := admincli.Env{DB: c.db, Roles: c.rs, Stdin: strings.NewReader(""), Stdout: &c.stdout, Stderr: &c.stderr,
		UsesDirectory: true, Tenant: "ref", Issuer: dirIssuer, UnlinkOff: c.unlinkOff,
		RoleLoss: func(ctx context.Context, tx *sql.Tx, userID string, oldRoles, newRoles []string) error {
			c.hooks = append(c.hooks, append([]string{userID}, oldRoles...))
			return nil
		}}
	if c.noDir {
		return env
	}
	log := slog.New(slog.NewJSONHandler(&c.log, nil))
	now := func() time.Time { return c.now }
	env.Directory = &directory.Refresher{DB: c.db, Directory: c.dir, Now: now, Log: log, CacheTTL: 2 * time.Minute,
		Bound: 24 * time.Hour}
	env.Cleanup = &directory.Runner{DB: c.db, Now: now, Log: log, Hook: env.RoleLoss,
		Resolve: func(ctx context.Context, userID string) ([]string, error) {
			return directory.Fresh(ctx, c.db, c.dir, userID)
		}}
	return env
}

func (c *dirCLI) run(args ...string) error {
	c.stdout.Reset()
	c.stderr.Reset()
	return admincli.Run(context.Background(), c.env(), args)
}

func (c *dirCLI) must(args ...string) string {
	c.t.Helper()
	if err := c.run(args...); err != nil {
		c.t.Fatalf("%v: %v (stderr %q)", args, err, c.stderr.String())
	}
	return c.stdout.String()
}

func (c *dirCLI) exec(q string, args ...any) {
	c.t.Helper()
	if _, err := c.db.Writer().Exec(q, args...); err != nil {
		c.t.Fatal(err)
	}
}

// user adds a single sign-on user name holding roles with one session, signed in signedIn ago and never checked.
func (c *dirCLI) user(name string, signedIn time.Duration, roles ...string) string {
	c.t.Helper()
	id, err := identity.CreateExternal(context.Background(), c.db, name, dirIssuer, "sub-"+name)
	if err != nil {
		c.t.Fatal(err)
	}
	tx, err := c.db.Writer().Begin()
	if err != nil {
		c.t.Fatal(err)
	}
	if err := acl.SetDirectoryRoles(context.Background(), tx, id, roles); err != nil {
		c.t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		c.t.Fatal(err)
	}
	c.exec(`UPDATE users SET signed_in_at = $1 WHERE id = $2`, c.now.Add(-signedIn).Unix(), id)
	c.exec(`INSERT INTO sessions (token_hash, id, user_id, source, created_at, last_seen_at, expires_at) VALUES ($1, $1, $2, 'oidc', 0, 0, 9e9)`, "h-"+id, id)
	return id
}

func (c *dirCLI) roles(id string) []string {
	c.t.Helper()
	roles, err := acl.UserRoles(context.Background(), c.db, id)
	if err != nil {
		c.t.Fatal(err)
	}
	return roles
}

func (c *dirCLI) count(q string, args ...any) int {
	c.t.Helper()
	var n int
	if err := c.db.Reader().QueryRow(q, args...).Scan(&n); err != nil {
		c.t.Fatal(err)
	}
	return n
}

func (c *dirCLI) checkedAt(id string) int64 {
	c.t.Helper()
	var at sql.NullInt64
	if err := c.db.Reader().QueryRow(`SELECT checked_at FROM users WHERE id = $1`, id).Scan(&at); err != nil {
		c.t.Fatal(err)
	}
	return at.Int64
}

// noNames fails when the CLI's output or the directory's log holds a subject, an entryUUID or a directory user id.
func (c *dirCLI) noNames(names ...string) {
	c.t.Helper()
	out := c.stdout.String() + c.stderr.String() + c.log.String()
	for _, n := range names {
		for _, s := range []string{"sub-" + n, "uuid-" + n} {
			if strings.Contains(out, s) {
				c.t.Fatalf("the output holds %q: %s", s, out)
			}
		}
	}
}

// TestRecheckAppliesFullAnswerNoCap: recheck re-checks every enabled directory user past the 24-hour bound and applies
// the directory's full answer (losses and gains) with a passing probe and no cap, recording each check (spec 2026-12-09
// §6.8 :449-452). People within the bound, and disabled people, are left alone.
func TestRecheckAppliesFullAnswerNoCap(t *testing.T) {
	c := newDirCLI(t)
	var gone []string
	for i := range 3 {
		name := fmt.Sprintf("gone%d", i)
		gone = append(gone, c.user(name, 48*time.Hour, "reader"))
		c.dir.member(name, "reader").inPeople = false
	}
	gainer := c.user("gainer", 48*time.Hour, "reader")
	c.dir.member("gainer", "editor", "reader")
	same := c.user("same", 48*time.Hour, "reader")
	c.dir.member("same", "reader")
	recent := c.user("recent", time.Hour, "reader")
	c.dir.member("recent").inPeople = false
	off := c.user("off", 48*time.Hour, "reader")
	c.dir.member("off").inPeople = false
	c.exec(`UPDATE users SET disabled = TRUE WHERE id = $1`, off)

	out := c.must("recheck")
	for _, id := range gone {
		if roles, n := c.roles(id), c.count(`SELECT count(*) FROM sessions WHERE user_id = $1`, id); len(roles) != 0 || n != 0 {
			t.Fatalf("a person out of sso_people kept roles %v and %d sessions", roles, n)
		}
		if n := c.count(`SELECT count(*) FROM tenantkit_role_cleanup WHERE user_id = $1 AND lost_roles = 'reader'`, id); n != 1 {
			t.Fatal("a recheck's loss recorded no cleanup")
		}
	}
	if roles := c.roles(gainer); !slices.Equal(roles, []string{"editor", "reader"}) {
		t.Fatalf("the gainer holds %v", roles)
	}
	for _, id := range append(gone, gainer, same) {
		if c.checkedAt(id) != c.now.Unix() {
			t.Fatal("a rechecked person's check was not recorded")
		}
	}
	if roles, at := c.roles(recent), c.checkedAt(recent); !slices.Equal(roles, []string{"reader"}) || at != 0 {
		t.Fatalf("a person within the bound was rechecked: roles %v, checked at %d", roles, at)
	}
	if at := c.checkedAt(off); at != 0 {
		t.Fatal("a disabled person was rechecked")
	}
	if c.count(`SELECT count(*) FROM tenantkit_directory_hold`) != 0 {
		t.Fatal("the recheck held a pass")
	}
	if !regexp.MustCompile(`rechecked 5\b`).MatchString(out) || !strings.Contains(out, "changed 4") {
		t.Fatalf("stdout %q, want the counts", out)
	}
	c.noNames("gone0", "gone1", "gone2", "gainer", "same")
}

// TestRecheckExitsNonZeroWhenUnreachable: a directory that cannot answer, or a failing probe, makes recheck fail, and
// nobody's roles or check change.
func TestRecheckExitsNonZeroWhenUnreachable(t *testing.T) {
	for name, set := range map[string]func(*fakeDirectory){
		"unreachable": func(f *fakeDirectory) {
			f.err = &ldap.UnavailableError{Reason: "dial", Err: errors.New("cn=bind,dc=example unreachable")}
		},
		"probe fails":  func(f *fakeDirectory) { f.probe = &ldap.UnavailableError{Reason: "probe_bind_entry"} },
		"ambiguous":    func(f *fakeDirectory) { f.err = &ldap.UnavailableError{Reason: "ambiguous"} },
		"probe refuse": func(f *fakeDirectory) { f.probe = errors.New("the tenant group is empty") },
	} {
		t.Run(name, func(t *testing.T) {
			c := newDirCLI(t)
			ana := c.user("ana", 48*time.Hour, "reader")
			c.dir.member("ana").inPeople = false
			set(c.dir)
			if err := c.run("recheck"); err == nil {
				t.Fatal("recheck succeeded without a directory answer")
			} else if strings.Contains(err.Error(), "cn=bind") {
				t.Fatalf("the error names a DN: %v", err)
			}
			if roles, at := c.roles(ana), c.checkedAt(ana); !slices.Equal(roles, []string{"reader"}) || at != 0 {
				t.Fatalf("roles %v, checked at %d; want unchanged", roles, at)
			}
		})
	}
}

// TestHeldPassApplyOnlyConfirmed: held-pass list counts the people a held pass kept (with --ids, their user ids);
// held-pass apply re-checks each and applies only the losses still confirmed, as ordinary losses (decision 20).
func TestHeldPassApplyOnlyConfirmed(t *testing.T) {
	c := newDirCLI(t)
	var ids []string
	for i := range 6 {
		name := fmt.Sprintf("p%d", i)
		ids = append(ids, c.user(name, time.Hour, "reader"))
		e := c.dir.member(name, "reader")
		e.inPeople = i >= 3
	}
	if err := c.env().Directory.Pass(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := c.count(`SELECT count(*) FROM tenantkit_directory_hold`); n != 3 {
		t.Fatalf("%d held, want 3", n)
	}
	if out := c.must("held-pass", "list"); strings.TrimSpace(out) != "held people: 3" {
		t.Fatalf("list: %q", out)
	}
	out := c.must("held-pass", "list", "--ids")
	for _, id := range ids[:3] {
		if !strings.Contains(out, id) {
			t.Fatalf("list --ids: %q lacks %s", out, id)
		}
	}
	// p0 is back in sso_people: only p1's and p2's losses are still confirmed.
	c.dir.people[0].inPeople = true
	c.now = c.now.Add(10 * time.Minute)
	out = c.must("held-pass", "apply")
	if roles := c.roles(ids[0]); !slices.Equal(roles, []string{"reader"}) {
		t.Fatalf("p0 holds %v, want [reader]", roles)
	}
	for _, id := range ids[1:3] {
		if roles := c.roles(id); len(roles) != 0 {
			t.Fatalf("a confirmed loss kept %v", roles)
		}
		if n := c.count(`SELECT count(*) FROM tenantkit_role_cleanup WHERE user_id = $1`, id); n != 1 {
			t.Fatal("an applied loss recorded no cleanup")
		}
	}
	if n := c.count(`SELECT count(*) FROM tenantkit_directory_hold`); n != 0 {
		t.Fatalf("%d still held", n)
	}
	if !strings.Contains(out, "applied 3") || !strings.Contains(out, "changed 2") {
		t.Fatalf("apply: %q", out)
	}
	c.noNames("p0", "p1", "p2")
	// With the directory unreachable nothing is applied and the people stay held.
	c.exec(`INSERT INTO tenantkit_directory_hold (user_id, held_at) VALUES ($1, 1)`, ids[3])
	c.dir.err = &ldap.UnavailableError{Reason: "dial"}
	if err := c.run("held-pass", "apply"); err == nil {
		t.Fatal("apply succeeded without a directory")
	}
	if n := c.count(`SELECT count(*) FROM tenantkit_directory_hold`); n != 1 {
		t.Fatalf("%d held after a failed apply, want 1", n)
	}
}

// TestPendingCleanupVerbs: pending-cleanup list counts the unrun records (with --ids, one line each), apply runs one or
// all now after a fresh check, cancel deletes one or all without the hook, suspend and resume set the runner's row
// (decision 26 :117-121).
func TestPendingCleanupVerbs(t *testing.T) {
	c := newDirCLI(t)
	ana := c.user("ana", time.Hour, "reader")
	c.dir.member("ana", "reader")
	bo := c.user("bo", time.Hour, "reader")
	c.dir.member("bo", "reader")
	cy := c.user("cy", time.Hour)
	c.dir.member("cy", "editor")
	record := func(id string, lost, held []string) {
		t.Helper()
		tx, err := c.db.Writer().Begin()
		if err != nil {
			t.Fatal(err)
		}
		if err := directory.Record(context.Background(), tx, id, lost, held, c.now); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	record(ana, []string{"editor"}, []string{"editor", "reader"})
	record(bo, []string{"editor"}, []string{"editor", "reader"})
	record(cy, []string{"editor"}, []string{"editor"})
	if out := c.must("pending-cleanup", "list"); strings.TrimSpace(out) != "pending cleanups: 3 (held 0)" {
		t.Fatalf("list: %q", out)
	}
	if out := c.must("pending-cleanup", "list", "--ids"); !strings.Contains(out, ana) || !strings.Contains(out, bo) || !strings.Contains(out, cy) {
		t.Fatalf("list --ids: %q", out)
	}
	// ana still lacks editor: the hook runs now, before the day is out; cy holds editor again: cancelled.
	if out := c.must("pending-cleanup", "apply", "ana"); !strings.Contains(out, "ran") {
		t.Fatalf("apply ana: %q", out)
	}
	if len(c.hooks) != 1 || c.hooks[0][0] != ana {
		t.Fatalf("hook calls %v", c.hooks)
	}
	c.must("pending-cleanup", "cancel", "bo")
	if n := c.count(`SELECT count(*) FROM tenantkit_role_cleanup WHERE user_id = $1`, bo); n != 0 {
		t.Fatal("cancel left bo's record")
	}
	if out := c.must("pending-cleanup", "apply", "--all"); !strings.Contains(out, "cancelled 1") {
		t.Fatalf("apply --all: %q", out)
	}
	if len(c.hooks) != 1 {
		t.Fatalf("hook calls %v, want only ana's", c.hooks)
	}
	if out := c.must("pending-cleanup", "list"); strings.TrimSpace(out) != "pending cleanups: 0 (held 0)" {
		t.Fatalf("list: %q", out)
	}
	if err := c.run("pending-cleanup", "cancel", "bo"); !errors.Is(err, directory.ErrNoCleanup) {
		t.Fatalf("cancel without a record: %v", err)
	}
	record(bo, []string{"editor"}, []string{"editor"})
	c.must("pending-cleanup", "cancel", "--all")
	if n := c.count(`SELECT count(*) FROM tenantkit_role_cleanup WHERE ran_at IS NULL`); n != 0 {
		t.Fatalf("%d records after cancel --all", n)
	}
	c.must("pending-cleanup", "suspend")
	if s, err := c.env().Cleanup.Suspended(context.Background()); err != nil || !s {
		t.Fatalf("suspended %v, %v", s, err)
	}
	c.must("pending-cleanup", "resume")
	if s, err := c.env().Cleanup.Suspended(context.Background()); err != nil || s {
		t.Fatalf("suspended %v, %v", s, err)
	}
	for _, args := range [][]string{
		{"pending-cleanup"}, {"pending-cleanup", "apply"}, {"pending-cleanup", "apply", "ana", "--all"},
		{"pending-cleanup", "cancel"}, {"pending-cleanup", "frob"}, {"held-pass"}, {"held-pass", "frob"}, {"recheck", "x"},
	} {
		if err := c.run(args...); err == nil {
			t.Errorf("%v accepted", args)
		}
	}
	c.noNames("ana", "bo", "cy")
}

// TestVerbsRefuseWithoutDirectory: started without the directory's settings (a network-less admin service), the CLI
// refuses the verbs that need the directory and names the running API container (spec 2026-12-09 §6.8 :460-463);
// enabling a directory user is refused, a local one is not. A tenant without tenantkit.yaml's directory enables a
// directory user as before.
func TestVerbsRefuseWithoutDirectory(t *testing.T) {
	c := newDirCLI(t)
	c.noDir = true
	ana := c.user("ana", time.Hour, "reader")
	c.exec(`UPDATE users SET disabled = TRUE WHERE id = $1`, ana)
	for _, args := range [][]string{
		{"recheck"}, {"held-pass", "list"}, {"held-pass", "apply"}, {"pending-cleanup", "list"},
		{"pending-cleanup", "apply", "--all"}, {"pending-cleanup", "suspend"}, {"enable", "ana"},
	} {
		err := c.run(args...)
		want := "admin: needs the directory: run it in the running API container: docker compose exec ref-api /ref-api admin " + args[0]
		if err == nil || err.Error() != want {
			t.Errorf("%v: %v, want %q", args, err, want)
		}
	}
	var disabled bool
	if err := c.db.Reader().QueryRow(`SELECT disabled FROM users WHERE id = $1`, ana).Scan(&disabled); err != nil || !disabled {
		t.Fatalf("a refused enable enabled ana: %v", err)
	}
	if _, err := identity.UserID(context.Background(), c.db, "ana"); err != nil {
		t.Fatal(err)
	}
	cli := &cli{db: c.db, rs: c.rs}
	cli.must(t, pw+"\n", "create", "bo", "--role", "reader")
	c.must("disable", "bo")
	c.must("enable", "bo")
	// Unlink and relink need no directory.
	c.must("relink", "ana", "--issuer", dirIssuer, "--subject", "sub-ana-2")
	// Without tenantkit.yaml's directory, enable works as before, and the directory's verbs say what they need.
	plain := admincli.Env{DB: c.db, Roles: c.rs, Stdout: &c.stdout, Stderr: &c.stderr}
	if err := admincli.Run(context.Background(), plain, []string{"enable", "ana"}); err != nil {
		t.Fatalf("enable without the directory option: %v", err)
	}
	if err := admincli.Run(context.Background(), plain, []string{"recheck"}); err == nil ||
		!strings.Contains(err.Error(), "tenantkit.yaml's directory") {
		t.Fatalf("recheck without the directory option: %v", err)
	}
}

// TestEnableDirectoryUserResolvesFirst: with the directory, enabling a directory user re-resolves them first: one the
// directory gives a role is enabled with those roles recorded and the check counted; one it gives none, or that it
// cannot answer for, stays disabled.
func TestEnableDirectoryUserResolvesFirst(t *testing.T) {
	c := newDirCLI(t)
	ana := c.user("ana", 48*time.Hour, "reader")
	c.dir.member("ana", "editor")
	bo := c.user("bo", 48*time.Hour, "reader")
	c.dir.member("bo", "reader").inPeople = false
	cy := c.user("cy", 48*time.Hour, "reader")
	c.dir.member("cy", "reader")
	c.exec(`UPDATE users SET disabled = TRUE`)
	disabled := func(id string) bool {
		var d bool
		if err := c.db.Reader().QueryRow(`SELECT disabled FROM users WHERE id = $1`, id).Scan(&d); err != nil {
			t.Fatal(err)
		}
		return d
	}
	c.must("enable", "ana")
	if disabled(ana) || !slices.Equal(c.roles(ana), []string{"editor"}) || c.checkedAt(ana) != c.now.Unix() {
		t.Fatalf("ana: disabled %v, roles %v, checked at %d", disabled(ana), c.roles(ana), c.checkedAt(ana))
	}
	// The disable ran the cleanup of every role: re-enabling records none for reader.
	if n := c.count(`SELECT count(*) FROM tenantkit_role_cleanup WHERE user_id = $1`, ana); n != 0 {
		t.Fatalf("%d cleanup records after an enable, want none", n)
	}
	if err := c.run("enable", "bo"); !errors.Is(err, identity.ErrNoRole) {
		t.Fatalf("enable of a person with no role: %v", err)
	}
	if !disabled(bo) {
		t.Fatal("a person with no role was enabled")
	}
	if !strings.Contains(c.stderr.String(), `"outcome":"no_role"`) {
		t.Fatalf("no audit of the refusal: %q", c.stderr.String())
	}
	c.dir.err = &ldap.UnavailableError{Reason: "dial"}
	if err := c.run("enable", "cy"); err == nil {
		t.Fatal("enable succeeded without a directory answer")
	}
	if !disabled(cy) {
		t.Fatal("a person the directory did not answer for was enabled")
	}
	c.noNames("ana", "bo", "cy")
}

// TestCLIUnlinkOff: with tenantkit.yaml's admin_cli.unlink false (§8.3 :792-793) unlink refuses before it reads its
// arguments, naming the tenant and its own way to unlink, and changes nothing: the identity, the sessions and the
// roles stay, and no role-loss hook runs. relink is not switched off.
func TestCLIUnlinkOff(t *testing.T) {
	c := newDirCLI(t)
	c.noDir = true
	c.unlinkOff = true
	ana := c.user("ana", time.Hour, "reader")
	for _, args := range [][]string{{"unlink", "ana"}, {"unlink", "ana", "--issuer", dirIssuer}, {"unlink"}, {"unlink", "nobody"}} {
		err := c.run(args...)
		if err == nil {
			t.Fatalf("%v accepted with unlink off", args)
		}
		for _, want := range []string{"unlink is off for ref", "admin_cli.unlink", "ref's own"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%v: %q does not say %q", args, err, want)
			}
		}
	}
	if n, s := c.count(`SELECT count(*) FROM identities WHERE user_id = $1`, ana), c.count(`SELECT count(*) FROM sessions WHERE user_id = $1`, ana); n != 1 || s != 1 {
		t.Fatalf("ana after a refused unlink: %d identities, %d sessions", n, s)
	}
	if len(c.hooks) != 0 {
		t.Fatalf("a refused unlink ran the hook: %v", c.hooks)
	}
	c.must("relink", "ana", "--issuer", dirIssuer, "--subject", "sub-ana-new")
	c.unlinkOff = false
	c.must("unlink", "ana")
	c.noNames("ana")
}

// TestCLIUnlinkAndRelink: unlink removes the configured single sign-on issuer's identity unless --issuer names another;
// relink needs both flags. Neither prints the subject.
func TestCLIUnlinkAndRelink(t *testing.T) {
	c := newDirCLI(t)
	c.noDir = true
	ana := c.user("ana", time.Hour, "reader")
	bo := c.user("bo", time.Hour, "reader")
	out := c.must("relink", "ana", "--issuer", dirIssuer, "--subject", "sub-ana-new")
	if strings.Contains(out+c.stderr.String(), "sub-ana") {
		t.Fatalf("relink printed the subject: %q %q", out, c.stderr.String())
	}
	if id, err := identity.FindUser(context.Background(), c.db, identity.Result{Issuer: dirIssuer, Subject: "sub-ana-new"}); err != nil || id != ana {
		t.Fatalf("relinked: %q, %v", id, err)
	}
	c.must("unlink", "ana")
	if n := c.count(`SELECT count(*) FROM identities WHERE user_id = $1`, ana); n != 0 {
		t.Fatalf("ana keeps %d identities", n)
	}
	if len(c.hooks) != 1 || c.hooks[0][0] != ana {
		t.Fatalf("hook calls %v, want ana's", c.hooks)
	}
	c.must("unlink", "bo", "--issuer", "https://other.example.test")
	if n, s := c.count(`SELECT count(*) FROM identities WHERE user_id = $1`, bo), c.count(`SELECT count(*) FROM sessions WHERE user_id = $1`, bo); n != 1 || s != 0 {
		t.Fatalf("bo after an unlink removing nothing: %d identities, %d sessions", n, s)
	}
	for _, args := range [][]string{
		{"relink", "bo", "--issuer", dirIssuer}, {"relink", "bo", "--subject", "x"}, {"unlink"}, {"relink", "nobody", "--issuer", dirIssuer, "--subject", "x"},
	} {
		if err := c.run(args...); err == nil {
			t.Errorf("%v accepted", args)
		}
	}
	c.noNames("ana", "bo")
}

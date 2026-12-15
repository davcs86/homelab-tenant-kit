package directory_test

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/davcs86/homelab-tenant-kit/go/acl"
	"github.com/davcs86/homelab-tenant-kit/go/directory"
	"github.com/davcs86/homelab-tenant-kit/go/identity"
	"github.com/davcs86/homelab-tenant-kit/go/identity/ldap"
	"github.com/davcs86/homelab-tenant-kit/go/internal/kittest"
	"github.com/davcs86/homelab-tenant-kit/go/session"
	"github.com/davcs86/homelab-tenant-kit/go/store"
)

// entry is one person in the fake directory.
type entry struct {
	uuid, uid, sub     string
	inPeople, inTenant bool
	roles              []string
}

// fakeLDAP resolves as ldap.Directory does (decision 20): by entryUUID (an ldap identity's subject when none is
// stored), then by sso-sub, then by the recorded user id. err fails every resolution; probe fails the probe.
type fakeLDAP struct {
	people  []*entry
	err     error
	probe   error
	asked   int
	probed  int
	blocked bool
}

func (f *fakeLDAP) Resolve(ctx context.Context, p ldap.Person) (ldap.Answer, error) {
	f.asked++
	switch {
	case ctx.Err() != nil:
		return ldap.Answer{}, &ldap.UnavailableError{Reason: "search", Err: ctx.Err()}
	case f.err != nil:
		return ldap.Answer{}, f.err
	}
	uuid := p.EntryUUID
	if uuid == "" && p.Issuer == ldap.Issuer {
		uuid = p.Subject
	}
	match := []func(*entry) bool{func(e *entry) bool { return uuid != "" && e.uuid == uuid }}
	if p.Issuer != ldap.Issuer {
		match = append(match, func(e *entry) bool { return e.sub != "" && e.sub == p.Subject })
	}
	match = append(match, func(e *entry) bool { return p.DirectoryUserID != "" && e.uid == p.DirectoryUserID })
	for _, m := range match {
		for _, e := range f.people {
			if m(e) {
				return ldap.Answer{Found: true, EntryUUID: e.uuid, UID: e.uid, InPeople: e.inPeople, InTenant: e.inTenant,
					Roles: slices.Clone(e.roles)}, nil
			}
		}
	}
	return ldap.Answer{}, nil
}

func (f *fakeLDAP) Probe(ctx context.Context) error {
	f.probed++
	if ctx.Err() != nil {
		return &ldap.UnavailableError{Reason: "probe_bind_entry", Err: ctx.Err()}
	}
	return f.probe
}

// member is someone the directory holds in sso_people, the tenant's group and the groups of roles.
func member(name string, roles ...string) *entry {
	return &entry{uuid: "uuid-" + name, uid: name, sub: "sub-" + name, inPeople: true, inTenant: true, roles: roles}
}

// world is a database, a fake directory and a refresher at a clock the test moves.
type world struct {
	t   *testing.T
	db  *store.DB
	dir *fakeLDAP
	now time.Time
	log *bytes.Buffer
	r   *directory.Refresher
}

func newWorld(t *testing.T) *world {
	db, _ := kittest.Open(t)
	w := &world{t: t, db: db, dir: &fakeLDAP{}, now: t0, log: &bytes.Buffer{}}
	w.r = &directory.Refresher{DB: db, Directory: w.dir, Now: func() time.Time { return w.now },
		Log: slog.New(slog.NewJSONHandler(w.log, nil)), CacheTTL: 2 * time.Minute, Bound: 24 * time.Hour}
	return w
}

// user adds a directory user name holding roles, signed in an hour ago with one session, and returns their id. The
// directory holds no entry for them until the test adds one.
func (w *world) user(name string, roles ...string) string {
	w.t.Helper()
	id := person(w.t, w.db, name)
	inTx(w.t, w.db, func(tx *sql.Tx) error { return acl.SetDirectoryRoles(context.Background(), tx, id, roles) })
	exec(w.t, w.db, `UPDATE users SET signed_in_at = $1 WHERE id = $2`, w.now.Add(-time.Hour).Unix(), id)
	exec(w.t, w.db, `INSERT INTO sessions (token_hash, id, user_id, source, created_at, last_seen_at, expires_at) VALUES ($1, $1, $2, 'oidc', 0, 0, $3)`,
		"h-"+id, id, w.now.Add(12*time.Hour).Unix())
	return id
}

// resolved records that id was once resolved to the directory entry e (its entryUUID stored).
func (w *world) resolved(id string, e *entry) {
	w.t.Helper()
	exec(w.t, w.db, `UPDATE identities SET entry_uuid = $1 WHERE user_id = $2`, e.uuid, id)
}

func (w *world) roles(id string) []string {
	w.t.Helper()
	roles, err := acl.UserRoles(context.Background(), w.db, id)
	if err != nil {
		w.t.Fatal(err)
	}
	return roles
}

func (w *world) sessions(id string) int {
	w.t.Helper()
	var n int
	if err := w.db.Reader().QueryRow(`SELECT count(*) FROM sessions WHERE user_id = $1`, id).Scan(&n); err != nil {
		w.t.Fatal(err)
	}
	return n
}

// checkedAt is the user's last successful check, 0 for none.
func (w *world) checkedAt(id string) int64 {
	w.t.Helper()
	var at sql.NullInt64
	if err := w.db.Reader().QueryRow(`SELECT checked_at FROM users WHERE id = $1`, id).Scan(&at); err != nil {
		w.t.Fatal(err)
	}
	return at.Int64
}

func (w *world) pass() {
	w.t.Helper()
	if err := w.r.Pass(context.Background()); err != nil {
		w.t.Fatal(err)
	}
}

// revoked fails unless id holds no role and no session, and a cleanup of lost is pending.
func (w *world) revoked(id string, lost ...string) {
	w.t.Helper()
	if roles, n := w.roles(id), w.sessions(id); len(roles) != 0 || n != 0 {
		w.t.Fatalf("roles %v and %d sessions, want none", roles, n)
	}
	if got := mustCleanup(w.t, w.db, id); got.Lost != strings.Join(lost, " ") {
		w.t.Fatalf("cleanup of %q, want %q", got.Lost, strings.Join(lost, " "))
	}
	if w.checkedAt(id) != w.now.Unix() {
		w.t.Fatal("a confirmed answer is not recorded as the last successful check")
	}
}

// untouched fails unless id still holds roles and one session, with no cleanup pending.
func (w *world) untouched(id string, roles ...string) {
	w.t.Helper()
	if got, n := w.roles(id), w.sessions(id); !slices.Equal(got, roles) || n != 1 {
		w.t.Fatalf("roles %v and %d sessions, want %v and 1", got, n, roles)
	}
	if _, ok := cleanup(w.t, w.db, id); ok {
		w.t.Fatal("a cleanup was recorded")
	}
}

// TestRemovedFromPeopleRevokes: an entry out of sso_people is a positive answer (decision 20): every role goes, the
// sessions end, a cleanup is recorded and the check counts as successful.
func TestRemovedFromPeopleRevokes(t *testing.T) {
	w := newWorld(t)
	ana := w.user("ana", "editor", "reader")
	e := member("ana", "editor", "reader")
	e.inPeople = false
	w.dir.people = []*entry{e, member("keep", "reader")}
	w.user("keep", "reader")
	w.pass()
	w.revoked(ana, "editor", "reader")
}

// TestRemovedFromTenantGroupRevokes: an entry out of the tenant's group is a positive answer.
func TestRemovedFromTenantGroupRevokes(t *testing.T) {
	w := newWorld(t)
	ana := w.user("ana", "editor")
	e := member("ana", "editor")
	e.inTenant = false
	w.dir.people = []*entry{e}
	w.pass()
	w.revoked(ana, "editor")
}

// TestNoRoleGroupRevokes: an entry in no role group of the tenant is a positive answer.
func TestNoRoleGroupRevokes(t *testing.T) {
	w := newWorld(t)
	ana := w.user("ana", "reader")
	w.dir.people = []*entry{member("ana")}
	w.pass()
	w.revoked(ana, "reader")
}

// TestRoleGainEndsSessions: any change to the role set ends the sessions (decision 20, :72-73); a gain loses nothing,
// so no cleanup is recorded. An answer that changes nothing keeps the sessions and records the check, the entryUUID and
// the user id.
func TestRoleGainEndsSessions(t *testing.T) {
	w := newWorld(t)
	ana := w.user("ana", "reader")
	bo := w.user("bo", "reader")
	w.dir.people = []*entry{member("ana", "editor", "reader"), member("bo", "reader")}
	w.pass()
	if roles, n := w.roles(ana), w.sessions(ana); !slices.Equal(roles, []string{"editor", "reader"}) || n != 0 {
		t.Fatalf("after a gain: roles %v, %d sessions", roles, n)
	}
	if _, ok := cleanup(t, w.db, ana); ok {
		t.Fatal("a gain recorded a cleanup")
	}
	w.untouched(bo, "reader")
	var uuid, uid string
	if err := w.db.Reader().QueryRow(`SELECT entry_uuid, directory_user_id FROM identities WHERE user_id = $1`, bo).Scan(&uuid, &uid); err != nil {
		t.Fatal(err)
	}
	if uuid != "uuid-bo" || uid != "bo" || w.checkedAt(bo) != w.now.Unix() {
		t.Fatalf("the resolution stored entry %q, user id %q, checked %d", uuid, uid, w.checkedAt(bo))
	}
}

// TestAbsenceNeedsAPassingProbe: a once-resolved entry that is gone, and found by neither sso-sub nor user id, revokes
// only when the same pass's probe passes; a person never resolved and not found decides nothing either way.
func TestAbsenceNeedsAPassingProbe(t *testing.T) {
	w := newWorld(t)
	ana := w.user("ana", "editor")
	w.resolved(ana, member("ana"))
	never := w.user("never", "editor")
	for i := range 8 {
		w.dir.people = append(w.dir.people, member(fmt.Sprintf("p%d", i), "reader"))
		w.user(fmt.Sprintf("p%d", i), "reader")
	}
	w.dir.probe = &ldap.UnavailableError{Reason: "probe_tenant_group"}
	w.pass()
	w.untouched(ana, "editor")
	w.untouched(never, "editor")
	if w.checkedAt(ana) != 0 || w.checkedAt(never) != 0 {
		t.Fatal("an absence without a passing probe counted as a successful check")
	}
	w.dir.probe = nil
	w.now = w.now.Add(5 * time.Minute)
	w.pass()
	w.revoked(ana, "editor")
	w.untouched(never, "editor")
	if w.checkedAt(never) != 0 {
		t.Fatal("a person never resolved and not found counted as checked")
	}
}

// TestRebuiltDirectoryNewEntryUUIDIsStored: a person whose stored entry is gone but whom sso-sub finds under a new
// entryUUID, as after a rebuild without a backup, keeps their roles, and the new entryUUID is stored and used.
func TestRebuiltDirectoryNewEntryUUIDIsStored(t *testing.T) {
	w := newWorld(t)
	ana := w.user("ana", "reader")
	w.resolved(ana, &entry{uuid: "uuid-before-the-rebuild"})
	w.dir.people = []*entry{member("ana", "reader")}
	w.pass()
	w.untouched(ana, "reader")
	var uuid string
	if err := w.db.Reader().QueryRow(`SELECT entry_uuid FROM identities WHERE user_id = $1`, ana).Scan(&uuid); err != nil {
		t.Fatal(err)
	}
	if uuid != "uuid-ana" {
		t.Fatalf("stored entryUUID %q, want the rebuilt entry's", uuid)
	}
}

// TestPassOverCapHoldsAndRevokesNoOne: a pass whose losses are more than max(2, 10% of the directory users) revokes no
// one, writes the losers to the hold table and logs their count (OQ-13); at the cap it revokes them.
func TestPassOverCapHoldsAndRevokesNoOne(t *testing.T) {
	for name, c := range map[string]struct {
		users, losses int
		hold          bool
	}{
		"2 of 5, the floor":  {users: 5, losses: 2},
		"3 of 5":             {users: 5, losses: 3, hold: true},
		"4 of 40, 10%":       {users: 40, losses: 4},
		"5 of 40, above 10%": {users: 40, losses: 5, hold: true},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			var ids []string
			for i := range c.users {
				name := fmt.Sprintf("p%d", i)
				ids = append(ids, w.user(name, "reader"))
				e := member(name, "reader")
				if i < c.losses {
					e.inPeople = false
				}
				w.dir.people = append(w.dir.people, e)
			}
			w.pass()
			for i, id := range ids {
				switch {
				case i >= c.losses:
					w.untouched(id, "reader")
				case c.hold:
					w.untouched(id, "reader")
				default:
					w.revoked(id, "reader")
				}
			}
			var held int
			if err := w.db.Reader().QueryRow(`SELECT count(*) FROM tenantkit_directory_hold`).Scan(&held); err != nil {
				t.Fatal(err)
			}
			if c.hold && (held != c.losses || !strings.Contains(w.log.String(), fmt.Sprintf(`"held":%d`, c.losses))) {
				t.Fatalf("held %d, log %s; want %d held and logged", held, w.log.String(), c.losses)
			}
			if !c.hold && held != 0 {
				t.Fatalf("held %d under the cap", held)
			}
		})
	}
}

// TestHeldPeopleGetNoSuccessfulCheck: in a held pass the people it confirms count as checked, the held ones do not, so
// the 24-hour bound ends their sessions if the hold is never applied.
func TestHeldPeopleGetNoSuccessfulCheck(t *testing.T) {
	w := newWorld(t)
	var ids []string
	for i := range 10 {
		name := fmt.Sprintf("p%d", i)
		ids = append(ids, w.user(name, "reader"))
		e := member(name, "reader")
		if i < 3 {
			e.inTenant = false
		}
		w.dir.people = append(w.dir.people, e)
	}
	w.pass()
	for i, id := range ids {
		if got, want := w.checkedAt(id), map[bool]int64{true: 0, false: w.now.Unix()}[i < 3]; got != want {
			t.Fatalf("person %d: checked at %d, want %d", i, got, want)
		}
	}
	// The held people's last sign-in was an hour before the pass: a day later their sessions end, and nothing else.
	w.dir.err = &ldap.UnavailableError{Reason: "dial"}
	w.now = w.now.Add(23 * time.Hour)
	w.pass()
	w.untouched(ids[0], "reader")
	w.now = w.now.Add(time.Minute)
	w.pass()
	if n := w.sessions(ids[0]); n != 0 || !slices.Equal(w.roles(ids[0]), []string{"reader"}) {
		t.Fatalf("a held person past the bound: %d sessions, roles %v; want none and the roles kept", n, w.roles(ids[0]))
	}
	if n := w.sessions(ids[5]); n != 1 {
		t.Fatalf("a checked person lost their session within the bound: %d", n)
	}
}

// TestSessionUseNeverCapped: the single-person check on session use applies a loss whatever a pass would hold.
func TestSessionUseNeverCapped(t *testing.T) {
	w := newWorld(t)
	var ids []string
	for i := range 5 {
		name := fmt.Sprintf("p%d", i)
		ids = append(ids, w.user(name, "reader"))
		e := member(name, "reader")
		e.inPeople = false
		w.dir.people = append(w.dir.people, e)
	}
	for _, id := range ids {
		if err := w.r.OnSessionUse(context.Background(), id, w.now.Add(-time.Hour)); !errors.Is(err, session.ErrInvalid) {
			t.Fatalf("session use after a loss: %v, want the session refused", err)
		}
		w.revoked(id, "reader")
	}
}

// TestCachedAnswerOlderThanSignInDoesNotRevoke: a cached answer showing a loss is not trusted on session use; only an
// uncached answer newer than the last sign-in confirms one, and an unreachable directory then keeps the roles.
func TestCachedAnswerOlderThanSignInDoesNotRevoke(t *testing.T) {
	w := newWorld(t)
	ana := w.user("ana", "reader")
	gone := member("ana")
	w.dir.people = []*entry{gone}
	if _, err := w.r.Check(context.Background(), ana, true); err != nil {
		t.Fatal(err)
	}
	// Back in the role group, ana signs in again; the cached answer still says no role.
	gone.roles = []string{"reader"}
	w.now = w.now.Add(30 * time.Second)
	signedIn := w.now
	w.now = w.now.Add(30 * time.Second)
	asked := w.dir.asked
	if err := w.r.OnSessionUse(context.Background(), ana, signedIn); err != nil {
		t.Fatal(err)
	}
	w.untouched(ana, "reader")
	if w.dir.asked == asked {
		t.Fatal("a cached loss was not re-checked")
	}
	// The same cached loss with the directory unreachable: the last roles stand.
	gone.roles = nil
	if _, err := w.r.Check(context.Background(), ana, true); err != nil {
		t.Fatal(err)
	}
	w.dir.err = &ldap.UnavailableError{Reason: "dial"}
	w.now = w.now.Add(10 * time.Second)
	if err := w.r.OnSessionUse(context.Background(), ana, w.now.Add(-5*time.Second)); err != nil {
		t.Fatal(err)
	}
	w.untouched(ana, "reader")
	// An uncached answer from before the sign-in confirms nothing either.
	w.dir.err = nil
	if err := w.r.OnSessionUse(context.Background(), ana, w.now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	w.untouched(ana, "reader")
}

// TestUnreachableKeepsRolesFor24Hours: while the directory cannot answer, session use and passes keep the last roles
// for 24 hours from the last successful check; past that a pass ends the sessions, and session use refuses.
func TestUnreachableKeepsRolesFor24Hours(t *testing.T) {
	w := newWorld(t)
	ana := w.user("ana", "reader")
	bo := w.user("bo", "reader")
	w.dir.people = []*entry{member("ana", "reader"), member("bo", "reader")}
	w.pass()
	checked := w.now
	w.dir.err = &ldap.UnavailableError{Reason: "dial"}
	w.now = checked.Add(24 * time.Hour)
	w.pass()
	if err := w.r.OnSessionUse(context.Background(), ana, checked); err != nil {
		t.Fatalf("session use at the bound: %v", err)
	}
	w.untouched(ana, "reader")
	w.untouched(bo, "reader")
	w.now = w.now.Add(time.Second)
	if err := w.r.OnSessionUse(context.Background(), ana, checked); !errors.Is(err, session.ErrInvalid) {
		t.Fatalf("session use past the bound: %v, want the session refused", err)
	}
	w.pass()
	for _, id := range []string{ana, bo} {
		if n, roles := w.sessions(id), w.roles(id); n != 0 || !slices.Equal(roles, []string{"reader"}) {
			t.Fatalf("past the bound: %d sessions, roles %v; want none and the roles kept", n, roles)
		}
	}
}

// TestBoundCountsFromCheckThenSignInThenImport: the bound counts from the last successful check, else the last sign-in,
// else the import marker's time; a person with none of them is past it.
func TestBoundCountsFromCheckThenSignInThenImport(t *testing.T) {
	w := newWorld(t)
	w.dir.err = &ldap.UnavailableError{Reason: "dial"}
	day := int64(24 * 60 * 60)
	now := w.now.Unix()
	checkedLong := w.user("checked-long", "reader")
	exec(t, w.db, `UPDATE users SET checked_at = $1, signed_in_at = $2 WHERE id = $3`, now-day-1, now-60, checkedLong)
	signedIn := w.user("signed-in", "reader")
	exec(t, w.db, `UPDATE users SET checked_at = NULL, signed_in_at = $1 WHERE id = $2`, now-day+60, signedIn)
	nothing := w.user("nothing", "reader")
	exec(t, w.db, `UPDATE users SET checked_at = NULL, signed_in_at = NULL WHERE id = $1`, nothing)
	w.pass()
	for id, want := range map[string]int{checkedLong: 0, signedIn: 1, nothing: 0} {
		if n := w.sessions(id); n != want {
			t.Errorf("%s: %d sessions, want %d", id, n, want)
		}
	}
	// Only a SQLite store holds an import: its marker's time counts for a person with no check and no sign-in.
	if w.db.Dialect() != "sqlite" {
		return
	}
	exec(t, w.db, `CREATE TABLE tenantkit_import (imported_at INTEGER NOT NULL)`)
	exec(t, w.db, `INSERT INTO tenantkit_import (imported_at) VALUES ($1)`, now-day+60)
	imported := w.user("imported", "reader")
	exec(t, w.db, `UPDATE users SET checked_at = NULL, signed_in_at = NULL WHERE id = $1`, imported)
	checkedLonger := w.user("checked-longer", "reader")
	exec(t, w.db, `UPDATE users SET checked_at = $1, signed_in_at = NULL WHERE id = $2`, now-day-1, checkedLonger)
	w.pass()
	if w.sessions(imported) != 1 || w.sessions(checkedLonger) != 0 {
		t.Errorf("with an import marker: %d and %d sessions, want the import to count only without a check (1, 0)",
			w.sessions(imported), w.sessions(checkedLonger))
	}
}

// TestExpiryRevokesOnlySessions: past the bound only sessions end: the roles, access tokens and cleanups stay, no hook
// runs, and one line counts the people.
func TestExpiryRevokesOnlySessions(t *testing.T) {
	w := newWorld(t)
	w.dir.err = &ldap.UnavailableError{Reason: "dial"}
	ana := w.user("ana", "reader")
	bo := w.user("bo", "reader")
	exec(t, w.db, `UPDATE users SET signed_in_at = $1`, w.now.Add(-25*time.Hour).Unix())
	if _, _, err := session.NewTokens(w.db).Create(context.Background(), ana, "laptop", []string{"reports.read"}, time.Hour); err != nil {
		t.Fatal(err)
	}
	w.pass()
	var tokens int
	if err := w.db.Reader().QueryRow(`SELECT count(*) FROM access_tokens`).Scan(&tokens); err != nil {
		t.Fatal(err)
	}
	if w.sessions(ana)+w.sessions(bo) != 0 || tokens != 1 || !slices.Equal(w.roles(ana), []string{"reader"}) {
		t.Fatalf("sessions %d, tokens %d, roles %v", w.sessions(ana)+w.sessions(bo), tokens, w.roles(ana))
	}
	if _, ok := cleanup(t, w.db, ana); ok {
		t.Fatal("the expiry recorded a cleanup")
	}
	if n := strings.Count(w.log.String(), `"expired":2`); n != 1 {
		t.Fatalf("%d lines counting the 2 expired people, want 1: %s", n, w.log.String())
	}
}

// TestLossRecordsACleanup: a confirmed loss records the roles lost, the set held before, and the due time a day on.
func TestLossRecordsACleanup(t *testing.T) {
	w := newWorld(t)
	ana := w.user("ana", "editor", "reader")
	w.dir.people = []*entry{member("ana", "reader")}
	if err := w.r.OnSessionUse(context.Background(), ana, w.now.Add(-time.Hour)); !errors.Is(err, session.ErrInvalid) {
		t.Fatalf("session use after a loss: %v", err)
	}
	want := row{Lost: "editor", Old: "editor reader", Due: w.now.Add(24 * time.Hour).Unix()}
	if got := mustCleanup(t, w.db, ana); got != want {
		t.Fatalf("cleanup %+v, want %+v", got, want)
	}
	if roles := w.roles(ana); !slices.Equal(roles, []string{"reader"}) {
		t.Fatalf("roles %v, want [reader]", roles)
	}
}

// TestNoLogHoldsAName: no line a pass or a session-use check writes holds a username, a subject, an entryUUID, a
// directory user id or a user id: changes, holds, expiries and failures are counts.
func TestNoLogHoldsAName(t *testing.T) {
	w := newWorld(t)
	var ids []string
	for i := range 6 {
		name := fmt.Sprintf("person%d", i)
		ids = append(ids, w.user(name, "reader"))
		e := member(name, "editor")
		if i < 3 {
			e.inPeople = false
		}
		w.dir.people = append(w.dir.people, e)
	}
	w.pass() // held: three losses of six
	w.dir.people = w.dir.people[3:]
	_ = w.r.OnSessionUse(context.Background(), ids[3], w.now.Add(-time.Hour))
	w.dir.err = &ldap.UnavailableError{Reason: "dial"}
	w.now = w.now.Add(25 * time.Hour)
	w.pass()
	out := w.log.String()
	if out == "" {
		t.Fatal("nothing was logged")
	}
	for i, id := range ids {
		for _, s := range []string{fmt.Sprintf("person%d", i), "sub-person", "uuid-person", id} {
			if strings.Contains(out, s) {
				t.Fatalf("the log holds %q: %s", s, out)
			}
		}
	}
}

// TestNoAnswerRevokesNoOne: an unreachable directory, an ambiguous answer, identities resolving to different entries
// and a cancelled call decide nothing, in a pass or on session use: no role changes, no session ends, no cleanup, and
// no check counts as successful.
func TestNoAnswerRevokesNoOne(t *testing.T) {
	for name, c := range map[string]struct {
		err      error
		disagree bool
		cancel   bool
	}{
		"unreachable":                       {err: &ldap.UnavailableError{Reason: "dial"}},
		"ambiguous":                         {err: &ldap.UnavailableError{Reason: "ambiguous"}},
		"identities with different entries": {disagree: true},
		"cancelled":                         {cancel: true},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			ana := w.user("ana", "editor")
			w.resolved(ana, member("ana"))
			gone := member("ana")
			gone.inPeople = false
			w.dir.people = []*entry{gone}
			w.dir.err = c.err
			if c.disagree {
				inTx(t, w.db, func(tx *sql.Tx) error {
					return identity.Link(context.Background(), tx, ana, ldap.Issuer, "uuid-other")
				})
				w.dir.people = append(w.dir.people, &entry{uuid: "uuid-other", uid: "other", inPeople: true, inTenant: true})
			}
			ctx, cancel := context.WithCancel(context.Background())
			if c.cancel {
				cancel()
			}
			defer cancel()
			_ = w.r.Pass(ctx)
			if err := w.r.OnSessionUse(ctx, ana, w.now.Add(-time.Hour)); errors.Is(err, session.ErrInvalid) {
				t.Fatal("session use refused the session without an answer")
			}
			w.untouched(ana, "editor")
			if w.checkedAt(ana) != 0 {
				t.Fatal("no answer counted as a successful check")
			}
		})
	}
}

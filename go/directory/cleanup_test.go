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

	"github.com/davcs86/homelab-tenant-kit/go/directory"
	"github.com/davcs86/homelab-tenant-kit/go/identity"
	"github.com/davcs86/homelab-tenant-kit/go/identity/ldap"
	"github.com/davcs86/homelab-tenant-kit/go/internal/kittest"
	"github.com/davcs86/homelab-tenant-kit/go/store"
)

const ssoIssuer = "https://sso.example.test"

// t0 is the tests' clock at the first loss.
var t0 = time.Unix(1_800_000_000, 0)

// person adds an enabled user whose only identity is single sign-on's, and returns their id.
func person(t *testing.T, db *store.DB, name string) string {
	t.Helper()
	id, err := identity.CreateExternal(context.Background(), db, name, ssoIssuer, "sub-"+name)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// people adds n directory users named <prefix>-<i>.
func people(t *testing.T, db *store.DB, prefix string, n int) []string {
	t.Helper()
	ids := make([]string, n)
	for i := range ids {
		ids[i] = person(t, db, fmt.Sprintf("%s-%d", prefix, i))
	}
	return ids
}

func inTx(t *testing.T, db *store.DB, f func(*sql.Tx) error) {
	t.Helper()
	tx, err := db.Writer().BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := f(tx); err != nil {
		_ = tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func record(t *testing.T, db *store.DB, userID string, lost, held []string, at time.Time) {
	t.Helper()
	inTx(t, db, func(tx *sql.Tx) error { return directory.Record(context.Background(), tx, userID, lost, held, at) })
}

func exec(t *testing.T, db *store.DB, q string, args ...any) {
	t.Helper()
	if _, err := db.Writer().ExecContext(context.Background(), q, args...); err != nil {
		t.Fatal(err)
	}
}

// row is a tenantkit_role_cleanup row as the tests read it.
type row struct {
	Lost, Old string
	Due       int64
	Failures  int
	Held      bool
	Ran       sql.NullInt64
}

// cleanup reads userID's row; ok is false when there is none.
func cleanup(t *testing.T, db *store.DB, userID string) (r row, ok bool) {
	t.Helper()
	err := db.Reader().QueryRowContext(context.Background(), `SELECT lost_roles, old_roles, due_at, failures, held, ran_at
		FROM tenantkit_role_cleanup WHERE user_id = $1`, userID).Scan(&r.Lost, &r.Old, &r.Due, &r.Failures, &r.Held, &r.Ran)
	if errors.Is(err, sql.ErrNoRows) {
		return row{}, false
	}
	if err != nil {
		t.Fatal(err)
	}
	return r, true
}

func mustCleanup(t *testing.T, db *store.DB, userID string) row {
	t.Helper()
	r, ok := cleanup(t, db, userID)
	if !ok {
		t.Fatalf("no cleanup record for %s", userID)
	}
	return r
}

// call is one call of the hook.
type call struct {
	UserID   string
	Old, New []string
}

// hooks records the hook's calls and fails those whose user is in fail.
type hooks struct {
	calls []call
	fail  map[string]error
}

func (h *hooks) hook(ctx context.Context, tx *sql.Tx, userID string, oldRoles, newRoles []string) error {
	h.calls = append(h.calls, call{userID, oldRoles, newRoles})
	// The hook's own write, which a failure must roll back.
	if _, err := tx.ExecContext(ctx, `UPDATE users SET username = username || '-cleaned' WHERE id = $1`, userID); err != nil {
		return err
	}
	return h.fail[userID]
}

// fresh is a Resolve that answers from roles, or from errs first.
type fresh struct {
	roles map[string][]string
	errs  map[string]error
	asked []string
}

func (f *fresh) resolve(ctx context.Context, userID string) ([]string, error) {
	f.asked = append(f.asked, userID)
	if err := ctx.Err(); err != nil {
		return nil, &ldap.UnavailableError{Reason: "search", Err: err}
	}
	if err := f.errs[userID]; err != nil {
		return nil, err
	}
	return f.roles[userID], nil
}

// runner is a Runner at now over db, its log in a buffer.
func runner(db *store.DB, now *time.Time, f *fresh, h *hooks) (*directory.Runner, *bytes.Buffer) {
	var log bytes.Buffer
	return &directory.Runner{DB: db, Resolve: f.resolve, Hook: h.hook, Now: func() time.Time { return *now },
		Log: slog.New(slog.NewJSONHandler(&log, nil))}, &log
}

func pass(t *testing.T, r *directory.Runner) {
	t.Helper()
	if err := r.Pass(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func username(t *testing.T, db *store.DB, id string) string {
	t.Helper()
	var name string
	if err := db.Reader().QueryRowContext(context.Background(), `SELECT username FROM users WHERE id = $1`, id).Scan(&name); err != nil {
		t.Fatal(err)
	}
	return name
}

// TestRecordMergesLossesAndDelays: one record per person (decision 26): the roles lost since the first loss, the union of
// the sets held just before each loss, due a day after the latest loss, failures reset; a held record stays held; a
// run record gives way to a new loss; nothing lost records nothing.
func TestRecordMergesLossesAndDelays(t *testing.T) {
	db, _ := kittest.Open(t)
	ana := person(t, db, "ana")
	record(t, db, ana, []string{"editor"}, []string{"reader", "editor"}, t0)
	want := row{Lost: "editor", Old: "editor reader", Due: t0.Add(24 * time.Hour).Unix()}
	if got := mustCleanup(t, db, ana); got != want {
		t.Fatalf("first loss: %+v, want %+v", got, want)
	}
	exec(t, db, `UPDATE tenantkit_role_cleanup SET failures = 2`)
	record(t, db, ana, []string{"reader"}, []string{"reader"}, t0.Add(2*time.Hour))
	want = row{Lost: "editor reader", Old: "editor reader", Due: t0.Add(26 * time.Hour).Unix()}
	if got := mustCleanup(t, db, ana); got != want {
		t.Fatalf("second loss: %+v, want %+v", got, want)
	}
	exec(t, db, `UPDATE tenantkit_role_cleanup SET held = TRUE`)
	record(t, db, ana, []string{"admin"}, []string{"admin"}, t0.Add(3*time.Hour))
	want = row{Lost: "admin editor reader", Old: "admin editor reader", Due: t0.Add(27 * time.Hour).Unix(), Held: true}
	if got := mustCleanup(t, db, ana); got != want {
		t.Fatalf("a loss on a held record: %+v, want %+v", got, want)
	}
	exec(t, db, `UPDATE tenantkit_role_cleanup SET held = FALSE, ran_at = $1`, t0.Add(28*time.Hour).Unix())
	record(t, db, ana, []string{"editor"}, []string{"editor"}, t0.Add(29*time.Hour))
	want = row{Lost: "editor", Old: "editor", Due: t0.Add(53 * time.Hour).Unix()}
	if got := mustCleanup(t, db, ana); got != want {
		t.Fatalf("a loss after a run: %+v, want %+v", got, want)
	}
	bo := person(t, db, "bo")
	record(t, db, bo, nil, []string{"reader"}, t0)
	if _, ok := cleanup(t, db, bo); ok {
		t.Fatal("a record without a lost role")
	}
}

// TestRunnerCancelsWhenRolesReturn: a record falls due a day after the loss; a fresh role set holding every lost role
// cancels it without the hook; one missing a lost role runs the hook with the old set and the confirmed one, in a
// transaction that also marks the record run.
func TestRunnerCancelsWhenRolesReturn(t *testing.T) {
	db, _ := kittest.Open(t)
	ids := people(t, db, "p", 30)
	ana, bo := ids[0], ids[1]
	record(t, db, ana, []string{"editor"}, []string{"editor", "reader"}, t0)
	record(t, db, bo, []string{"editor", "reader"}, []string{"editor", "reader"}, t0)
	f := &fresh{roles: map[string][]string{ana: {"editor", "reader"}, bo: {"reader"}}}
	h := &hooks{}
	now := t0.Add(24*time.Hour - time.Second)
	r, _ := runner(db, &now, f, h)
	pass(t, r)
	if len(f.asked) != 0 || len(h.calls) != 0 {
		t.Fatalf("before the delay: asked %v, hook %v", f.asked, h.calls)
	}
	now = t0.Add(24 * time.Hour)
	pass(t, r)
	if _, ok := cleanup(t, db, ana); ok {
		t.Error("a record whose roles came back was kept")
	}
	want := []call{{bo, []string{"editor", "reader"}, []string{"reader"}}}
	if !slices.EqualFunc(h.calls, want, func(a, b call) bool {
		return a.UserID == b.UserID && slices.Equal(a.Old, b.Old) && slices.Equal(a.New, b.New)
	}) {
		t.Fatalf("hook calls %v, want %v", h.calls, want)
	}
	if got := mustCleanup(t, db, bo); !got.Ran.Valid || got.Ran.Int64 != now.Unix() {
		t.Fatalf("the run record %+v", got)
	}
	if !strings.HasSuffix(username(t, db, bo), "-cleaned") {
		t.Fatal("the hook's write was not committed")
	}
	h.calls = nil
	now = now.Add(time.Hour)
	pass(t, r)
	if len(h.calls) != 0 {
		t.Fatalf("a run record ran again: %v", h.calls)
	}
	// A run record is kept for a day, then deleted.
	now = t0.Add(48 * time.Hour)
	pass(t, r)
	if _, ok := cleanup(t, db, bo); !ok {
		t.Fatal("a run record was deleted within its day")
	}
	now = now.Add(time.Second)
	pass(t, r)
	if _, ok := cleanup(t, db, bo); ok {
		t.Fatal("a run record outlived its day")
	}
}

// fakeDirectory answers Fresh: by subject, or with err, and probe for the sanity probe.
type fakeDirectory struct {
	answers map[string]ldap.Answer
	err     error
	probe   error
}

func (d *fakeDirectory) Resolve(ctx context.Context, p ldap.Person) (ldap.Answer, error) {
	switch {
	case ctx.Err() != nil:
		return ldap.Answer{}, &ldap.UnavailableError{Reason: "search", Err: ctx.Err()}
	case d.err != nil:
		return ldap.Answer{}, d.err
	}
	return d.answers[p.Subject], nil
}

func (d *fakeDirectory) Probe(ctx context.Context) error {
	if ctx.Err() != nil {
		return &ldap.UnavailableError{Reason: "probe_bind_entry", Err: ctx.Err()}
	}
	return d.probe
}

// TestRunnerPostponesWhenUnreachableOrProbeFails: the fresh check (Fresh) decides only with a passing probe; a failing
// probe, an unreachable or ambiguous directory, a cancelled pass, two identities answering with different entries and
// the absence of a person never resolved each postpone the record untouched: no hook, no failure counted, nothing
// held. With a passing probe the absence of a once-resolved person, and an entry out of sso_people or the tenant's
// group, confirm the loss of every role.
func TestRunnerPostponesWhenUnreachableOrProbeFails(t *testing.T) {
	member := ldap.Answer{Found: true, EntryUUID: "e-1", UID: "ana", InPeople: true, InTenant: true, Roles: []string{"reader"}}
	for name, c := range map[string]struct {
		dir    fakeDirectory
		cancel bool
		second bool
	}{
		"failing probe":                     {dir: fakeDirectory{probe: &ldap.UnavailableError{Reason: "probe_tenant_group"}}},
		"unreachable":                       {dir: fakeDirectory{err: &ldap.UnavailableError{Reason: "dial"}}},
		"ambiguous":                         {dir: fakeDirectory{err: &ldap.UnavailableError{Reason: "ambiguous"}}},
		"cancelled":                         {dir: fakeDirectory{answers: map[string]ldap.Answer{}}, cancel: true},
		"absent, never resolved":            {dir: fakeDirectory{answers: map[string]ldap.Answer{}}},
		"identities with different entries": {dir: fakeDirectory{answers: map[string]ldap.Answer{"sub-ana": member, "e-2": {Found: true, EntryUUID: "e-2", InPeople: true, InTenant: true}}}, second: true},
	} {
		t.Run(name, func(t *testing.T) {
			db, _ := kittest.Open(t)
			ana := person(t, db, "ana")
			if c.second {
				inTx(t, db, func(tx *sql.Tx) error { return identity.Link(context.Background(), tx, ana, ldap.Issuer, "e-2") })
			}
			record(t, db, ana, []string{"editor"}, []string{"editor", "reader"}, t0)
			before := mustCleanup(t, db, ana)
			h := &hooks{}
			now := t0.Add(25 * time.Hour)
			var log bytes.Buffer
			r := &directory.Runner{DB: db, Hook: h.hook, Now: func() time.Time { return now },
				Log: slog.New(slog.NewJSONHandler(&log, nil)),
				Resolve: func(ctx context.Context, userID string) ([]string, error) {
					return directory.Fresh(ctx, db, &c.dir, userID)
				}}
			ctx, cancel := context.WithCancel(context.Background())
			if c.cancel {
				cancel()
			}
			defer cancel()
			_ = r.Pass(ctx)
			if len(h.calls) != 0 {
				t.Fatalf("the hook ran: %v", h.calls)
			}
			if got := mustCleanup(t, db, ana); got != before {
				t.Fatalf("record %+v, want it untouched: %+v", got, before)
			}
			if strings.Contains(log.String(), "sub-ana") || strings.Contains(log.String(), "e-2") {
				t.Fatalf("the log names the person: %s", log.String())
			}
		})
	}
	for name, a := range map[string]ldap.Answer{
		"absent":                  {},
		"out of sso_people":       {Found: true, EntryUUID: "e-1", InTenant: true, Roles: []string{"editor", "reader"}},
		"out of the tenant group": {Found: true, EntryUUID: "e-1", InPeople: true, Roles: []string{"editor", "reader"}},
	} {
		t.Run(name, func(t *testing.T) {
			db, _ := kittest.Open(t)
			ana := person(t, db, "ana")
			// Once resolved: the entry it was resolved to is stored.
			exec(t, db, `UPDATE identities SET entry_uuid = 'e-1' WHERE user_id = $1`, ana)
			record(t, db, ana, []string{"editor"}, []string{"editor", "reader"}, t0)
			h := &hooks{}
			now := t0.Add(25 * time.Hour)
			dir := &fakeDirectory{answers: map[string]ldap.Answer{"sub-ana": a}}
			r := &directory.Runner{DB: db, Hook: h.hook, Now: func() time.Time { return now },
				Log: slog.New(slog.DiscardHandler),
				Resolve: func(ctx context.Context, userID string) ([]string, error) {
					return directory.Fresh(ctx, db, dir, userID)
				}}
			pass(t, r)
			if len(h.calls) != 1 || len(h.calls[0].New) != 0 || !slices.Equal(h.calls[0].Old, []string{"editor", "reader"}) {
				t.Fatalf("hook calls %v, want one with old [editor reader] and no new role", h.calls)
			}
		})
	}
}

// TestRunnerHoldsAboveTheCap: when the records due now or within a day, with those run in the last day, are more than
// max(2, 10% of directory users), the unrun ones are held and nothing runs (decision 26, OQ-13); at the cap they run.
// Held records count toward no later check.
func TestRunnerHoldsAboveTheCap(t *testing.T) {
	for name, c := range map[string]struct {
		users, ran, due int
		hold            bool
	}{
		"at the floor of 2":           {users: 5, due: 2},
		"above the floor of 2":        {users: 5, due: 3, hold: true},
		"at 10% of 40":                {users: 40, due: 4},
		"above 10% of 40":             {users: 40, due: 5, hold: true},
		"at 10% of 40, counting runs": {users: 40, ran: 2, due: 2},
		"above 10%, counting runs":    {users: 40, ran: 2, due: 3, hold: true},
	} {
		t.Run(name, func(t *testing.T) {
			db, _ := kittest.Open(t)
			ids := people(t, db, "p", c.users)
			now := t0.Add(24 * time.Hour)
			for _, id := range ids[:c.ran] {
				record(t, db, id, []string{"editor"}, []string{"editor"}, t0.Add(-2*time.Hour))
				exec(t, db, `UPDATE tenantkit_role_cleanup SET ran_at = $1 WHERE user_id = $2`, now.Add(-23*time.Hour).Unix(), id)
			}
			// A run older than a day counts for nothing; N is exactly c.users.
			old := ids[len(ids)-2]
			record(t, db, old, []string{"editor"}, []string{"editor"}, t0.Add(-48*time.Hour))
			exec(t, db, `UPDATE tenantkit_role_cleanup SET ran_at = $1 WHERE user_id = $2`, now.Add(-25*time.Hour).Unix(), old)
			due := ids[c.ran : c.ran+c.due]
			for _, id := range due {
				record(t, db, id, []string{"editor"}, []string{"editor"}, t0)
			}
			f, h := &fresh{}, &hooks{}
			r, log := runner(db, &now, f, h)
			pass(t, r)
			held := 0
			for _, id := range due {
				if mustCleanup(t, db, id).Held {
					held++
				}
			}
			switch {
			case c.hold && (held != c.due || len(h.calls) != 0 || len(f.asked) != 0):
				t.Fatalf("held %d of %d, hook %v, asked %v; want all held and nothing run", held, c.due, h.calls, f.asked)
			case !c.hold && (held != 0 || len(h.calls) != c.due):
				t.Fatalf("held %d, ran %d; want %d run", held, len(h.calls), c.due)
			}
			if c.hold {
				if !strings.Contains(log.String(), fmt.Sprintf(`"held":%d`, c.due)) {
					t.Fatalf("the hold is not logged with its count: %s", log.String())
				}
				// A later loss is not held for the held batch.
				later := ids[len(ids)-1]
				record(t, db, later, []string{"editor"}, []string{"editor"}, t0.Add(time.Hour))
				now = now.Add(time.Hour)
				pass(t, r)
				if len(h.calls) != 1 || h.calls[0].UserID != later {
					t.Fatalf("after a hold, hook calls %v, want the later record's alone", h.calls)
				}
			}
			for _, id := range ids {
				if strings.Contains(log.String(), id) {
					t.Fatalf("the log names a user: %s", log.String())
				}
			}
		})
	}
}

// TestRunnerHoldsAfterThreeFailures: a hook that fails keeps the record pending, counts the failure and rolls back its
// own writes; the third failure holds the record, and a held record is never run again. The log names the kind of
// failure without the hook's text, which can quote a person's name.
func TestRunnerHoldsAfterThreeFailures(t *testing.T) {
	db, _ := kittest.Open(t)
	ids := people(t, db, "p", 30)
	ana := ids[0]
	record(t, db, ana, []string{"editor"}, []string{"editor"}, t0)
	f := &fresh{}
	h := &hooks{fail: map[string]error{ana: fmt.Errorf("clean up after p-0: %w", noTable(t, db))}}
	now := t0.Add(24 * time.Hour)
	r, log := runner(db, &now, f, h)
	for i := 1; i <= 3; i++ {
		pass(t, r)
		got := mustCleanup(t, db, ana)
		if got.Failures != i || got.Held != (i == 3) || got.Ran.Valid {
			t.Fatalf("after failure %d: %+v", i, got)
		}
		if strings.HasSuffix(username(t, db, ana), "-cleaned") {
			t.Fatal("a failed hook's write was committed")
		}
		now = now.Add(time.Minute)
	}
	if out := log.String(); !strings.Contains(out, `"error":"`+kittest.NoTableClass(db)+`"`) || strings.Contains(out, "p-0") {
		t.Fatalf("log %s: want the kind of failure, and nothing the hook's error quotes", out)
	}
	pass(t, r)
	if len(h.calls) != 3 {
		t.Fatalf("hook ran %d times, want 3", len(h.calls))
	}
}

// TestHeldRecordNeverRuns: a held record, due or not, is neither checked nor run by a pass; the owner's Apply runs the
// fresh check and the hook, and Cancel deletes it.
func TestHeldRecordNeverRuns(t *testing.T) {
	db, _ := kittest.Open(t)
	ids := people(t, db, "p", 30)
	ana, bo := ids[0], ids[1]
	record(t, db, ana, []string{"editor"}, []string{"editor"}, t0)
	record(t, db, bo, []string{"editor"}, []string{"editor"}, t0)
	exec(t, db, `UPDATE tenantkit_role_cleanup SET held = TRUE`)
	f, h := &fresh{}, &hooks{}
	now := t0.Add(72 * time.Hour)
	r, _ := runner(db, &now, f, h)
	pass(t, r)
	if len(f.asked) != 0 || len(h.calls) != 0 {
		t.Fatalf("a held record was checked %v or run %v", f.asked, h.calls)
	}
	list, err := r.List(context.Background())
	if err != nil || len(list) != 2 || !list[0].Held || !slices.Equal(list[0].Lost, []string{"editor"}) {
		t.Fatalf("List: %+v, %v", list, err)
	}
	f.errs = map[string]error{ana: &ldap.UnavailableError{Reason: "dial"}}
	if _, err := r.Apply(context.Background(), ana); err == nil {
		t.Fatal("Apply ran without the directory's answer")
	}
	if len(h.calls) != 0 || !mustCleanup(t, db, ana).Held {
		t.Fatal("a failed Apply changed the record")
	}
	f.errs = nil
	if out, err := r.Apply(context.Background(), ana); err != nil || out != directory.Ran || len(h.calls) != 1 {
		t.Fatalf("Apply: %v, %v, hook %v", out, err, h.calls)
	}
	if got := mustCleanup(t, db, ana); !got.Ran.Valid {
		t.Fatalf("an applied record is not marked run: %+v", got)
	}
	if err := r.Cancel(context.Background(), bo); err != nil {
		t.Fatal(err)
	}
	if _, ok := cleanup(t, db, bo); ok {
		t.Fatal("Cancel kept the record")
	}
	if _, err := r.Apply(context.Background(), bo); !errors.Is(err, directory.ErrNoCleanup) {
		t.Fatalf("Apply of no record: %v", err)
	}
}

// TestSuspensionSurvivesRestart: the suspension is a row in the database, so a new runner over it (a restart) runs
// nothing and logs it once per pass, until Resume.
func TestSuspensionSurvivesRestart(t *testing.T) {
	db, _ := kittest.Open(t)
	ids := people(t, db, "p", 30)
	record(t, db, ids[0], []string{"editor"}, []string{"editor"}, t0)
	f, h := &fresh{}, &hooks{}
	now := t0.Add(24 * time.Hour)
	first, _ := runner(db, &now, f, h)
	if err := first.Suspend(context.Background()); err != nil {
		t.Fatal(err)
	}
	restarted, log := runner(db, &now, f, h)
	if s, err := restarted.Suspended(context.Background()); err != nil || !s {
		t.Fatalf("Suspended after a restart: %v, %v", s, err)
	}
	pass(t, restarted)
	pass(t, restarted)
	if len(f.asked) != 0 || len(h.calls) != 0 {
		t.Fatalf("a suspended runner checked %v or ran %v", f.asked, h.calls)
	}
	if n := strings.Count(log.String(), "suspended"); n != 2 {
		t.Fatalf("%d suspension lines in two passes, want 2: %s", n, log.String())
	}
	if err := restarted.Resume(context.Background()); err != nil {
		t.Fatal(err)
	}
	pass(t, restarted)
	if len(h.calls) != 1 {
		t.Fatalf("a resumed runner ran %d records, want 1", len(h.calls))
	}
}

// noTable is the error of a statement on a table that does not exist.
func noTable(t *testing.T, db *store.DB) error {
	t.Helper()
	_, err := db.Writer().ExecContext(context.Background(), `DELETE FROM no_such_table`)
	if err == nil {
		t.Fatal("no_such_table exists")
	}
	return err
}

// firstLine is a log that ends the task writing to it at its first line.
type firstLine struct {
	bytes.Buffer
	stop context.CancelFunc
}

func (l *firstLine) Write(p []byte) (int, error) {
	defer l.stop()
	return l.Buffer.Write(p)
}

// TestAFailedPassLogsItsClass: each of serve's two tasks logs a pass that failed by the kind of failure.
func TestAFailedPassLogsItsClass(t *testing.T) {
	db, _ := kittest.Open(t)
	exec(t, db, `DROP TABLE tenantkit_cleanup_runner`)
	exec(t, db, `ALTER TABLE identities RENAME TO identities_gone`)
	now := func() time.Time { return t0 }
	for msg, run := range map[string]func(context.Context, *slog.Logger) error{
		"role cleanup: the pass failed": func(ctx context.Context, log *slog.Logger) error {
			return (&directory.Runner{DB: db, Resolve: (&fresh{}).resolve, Hook: (&hooks{}).hook, Now: now, Log: log}).Run(ctx, time.Millisecond)
		},
		"directory: the pass failed": func(ctx context.Context, log *slog.Logger) error {
			return (&directory.Refresher{DB: db, Directory: &fakeLDAP{}, Now: now, Log: log, Bound: time.Hour}).Run(ctx, time.Millisecond)
		},
	} {
		ctx, stop := context.WithTimeout(context.Background(), 30*time.Second)
		log := &firstLine{stop: stop}
		if err := run(ctx, slog.New(slog.NewJSONHandler(log, nil))); err != nil {
			t.Fatal(err)
		}
		if want := `"msg":"` + msg + `","error":"` + kittest.NoTableClass(db) + `"`; !strings.Contains(log.String(), want) {
			t.Errorf("log %q lacks %s", log.String(), want)
		}
	}
}

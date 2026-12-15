package importer_test

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/davcs86/homelab-tenant-kit/go/acl"
	"github.com/davcs86/homelab-tenant-kit/go/identity/ldap"
	"github.com/davcs86/homelab-tenant-kit/go/importer"
	"github.com/davcs86/homelab-tenant-kit/go/internal/kittest"
)

// fakeDirectory answers by subject; resolveErr and probeErr make it fail as an unreachable directory does.
type fakeDirectory struct {
	entries    map[string]ldap.Answer
	resolveErr error
	probeErr   error
	asked      []ldap.Person
}

func (d *fakeDirectory) Resolve(_ context.Context, p ldap.Person) (ldap.Answer, error) {
	d.asked = append(d.asked, p)
	if d.resolveErr != nil {
		return ldap.Answer{}, d.resolveErr
	}
	return d.entries[p.Subject], nil
}

func (d *fakeDirectory) Probe(context.Context) error { return d.probeErr }

// matching is a directory where every enabled imported directory user holds the role the source implied.
func matching() *fakeDirectory {
	entry := func(uuid, uid string, roles ...string) ldap.Answer {
		return ldap.Answer{Found: true, EntryUUID: uuid, UID: uid, InPeople: true, InTenant: true, Roles: roles}
	}
	return &fakeDirectory{entries: map[string]ldap.Answer{
		"sub-ana": entry("uuid-ana", "Ana.L", "admin", "viewer"),
		"sub-bo":  entry("uuid-bo", "bo", "admin"),
	}}
}

var unreachable = &ldap.UnavailableError{Reason: "dial", Err: errors.New("connection refused")}

func TestDirectoryPreFlightRecordsEachResolution(t *testing.T) {
	db := rolesDB(t)
	ctx := context.Background()
	inTx(t, db, func(tx *sql.Tx) {
		if _, err := importer.ImportUsers(ctx, tx, legacyUsers(), userOpts); err != nil {
			t.Fatal(err)
		}
		dir := matching()
		problems, err := importer.DirectoryPreFlight(ctx, tx, dir, legacyUsers())
		if err != nil || len(problems) > 0 {
			t.Fatalf("problems %v, err %v", problems, err)
		}
		// Only the enabled users with an identity are asked: the disabled one is resolved before re-enabling.
		var subjects []string
		for _, p := range dir.asked {
			subjects = append(subjects, p.Subject)
		}
		if !slices.Equal(subjects, []string{"sub-ana", "sub-bo"}) {
			t.Fatalf("asked %v, want sub-ana and sub-bo only", subjects)
		}
		got := query(t, tx, `SELECT i.user_id || ' ' || COALESCE(i.entry_uuid, '-') || ' ' || COALESCE(i.directory_user_id, '-') ||
			' ' || (u.checked_at IS NOT NULL) FROM identities i JOIN users u ON u.id = i.user_id WHERE i.issuer <> 'local' ORDER BY i.user_id`)
		want := []string{
			"0b5c3e9a-1111-4aaa-8bbb-000000000001 uuid-ana ana.l 1",
			"0b5c3e9a-2222-4aaa-8bbb-000000000002 uuid-bo bo 1",
			"0b5c3e9a-3333-4aaa-8bbb-000000000003 - - 0",
		}
		if !slices.Equal(got, want) {
			t.Fatalf("recorded\n%v\nwant\n%v", got, want)
		}
	})
	// Without a transaction (migrate --import-check --directory) nothing is written.
	if problems, err := importer.DirectoryPreFlight(ctx, nil, matching(), legacyUsers()); err != nil || len(problems) > 0 {
		t.Fatalf("without a transaction: problems %v, err %v", problems, err)
	}
}

func TestDirectoryPreFlightMismatchCountsOnly(t *testing.T) {
	ctx := context.Background()
	const ana, bo = "0b5c3e9a-1111-4aaa-8bbb-000000000001", "0b5c3e9a-2222-4aaa-8bbb-000000000002"
	for _, c := range []struct {
		name  string
		edit  func(d *fakeDirectory)
		code  string
		users []string
	}{
		{"not found", func(d *fakeDirectory) { delete(d.entries, "sub-bo") }, "directory_unresolved", []string{bo}},
		{"out of sso_people", func(d *fakeDirectory) { a := d.entries["sub-bo"]; a.InPeople = false; d.entries["sub-bo"] = a }, "directory_groups", []string{bo}},
		{"out of the tenant's group", func(d *fakeDirectory) { a := d.entries["sub-ana"]; a.InTenant = false; d.entries["sub-ana"] = a }, "directory_groups", []string{ana}},
		{"without the implied role", func(d *fakeDirectory) {
			a := d.entries["sub-bo"]
			a.Roles = []string{"viewer"}
			d.entries["sub-bo"] = a
		}, "directory_role", []string{bo}},
		{"both", func(d *fakeDirectory) { delete(d.entries, "sub-ana"); delete(d.entries, "sub-bo") }, "directory_unresolved", []string{ana, bo}},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := matching()
			c.edit(dir)
			problems, err := importer.DirectoryPreFlight(ctx, nil, dir, legacyUsers())
			var r *importer.Refusal
			if !errors.As(err, &r) || r.Code != importer.CodeDirectoryMismatch || r.Retryable() {
				t.Fatalf("err %v, want the refusal %s, not retryable", err, importer.CodeDirectoryMismatch)
			}
			// The refusal carries counts only; the ids are the problems, for the terminal.
			if r.Counts["directory_users"] != 2 || r.Counts["directory_mismatched"] != int64(len(c.users)) {
				t.Fatalf("counts %v, want 2 users and %d mismatched", r.Counts, len(c.users))
			}
			if want := "importer: the import is refused: directory_mismatch"; err.Error() != want {
				t.Fatalf("the refusal says %q, want only %q", err, want)
			}
			var want []importer.Problem
			for _, id := range c.users {
				want = append(want, importer.Problem{Code: c.code, ID: id})
			}
			if !slices.Equal(problems, want) {
				t.Fatalf("problems %v, want %v", problems, want)
			}
		})
	}

	// Through Run: refused before the marker, nothing written, and the log line holds the code and counts only.
	f := newFixture(t, 0)
	if _, err := f.db.Writer().Exec(`INSERT INTO roles (name) VALUES ('admin'), ('viewer')`); err != nil {
		t.Fatal(err)
	}
	dir := matching()
	delete(dir.entries, "sub-bo")
	f.s.Directory = dir
	out, err := f.run(t, userSource{users: legacyUsers()})
	refusedWith(t, err, importer.CodeDirectoryMismatch)
	if !slices.Contains(out.Problems, importer.Problem{Code: "directory_unresolved", ID: bo}) {
		t.Fatalf("outcome problems %v, want bo unresolved", out.Problems)
	}
	if f.marker(t) {
		t.Fatal("a mismatched directory wrote the marker")
	}
	var n int
	if err := f.db.Reader().QueryRow(`SELECT count(*) FROM users`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("users after the refusal: %d, err %v", n, err)
	}
	log := f.log.String()
	if !strings.Contains(log, `"reason":"directory_mismatch"`) || !strings.Contains(log, `"directory_mismatched":1`) {
		t.Fatalf("the log line lacks the code or the count: %s", log)
	}
	for _, u := range legacyUsers() {
		if strings.Contains(log, u.ID) || strings.Contains(log, `"`+u.Username+`"`) {
			t.Fatalf("the log names a user: %s", log)
		}
	}
}

func TestDirectoryUnavailableIsRetryable(t *testing.T) {
	ctx := context.Background()
	for name, dir := range map[string]*fakeDirectory{
		"a failing probe":   {probeErr: unreachable},
		"a failing resolve": {resolveErr: unreachable},
		"an ambiguous answer": {resolveErr: &ldap.UnavailableError{Reason: "ambiguous",
			Err: errors.New("several entries answer one question")}},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := importer.DirectoryPreFlight(ctx, nil, dir, legacyUsers())
			var r *importer.Refusal
			if !errors.As(err, &r) || r.Code != importer.CodeDirectoryUnavailable || !r.Retryable() {
				t.Fatalf("err %v, want the retryable refusal %s", err, importer.CodeDirectoryUnavailable)
			}
		})
	}

	// Through Run: the next start tries again, and imports once the directory answers.
	f := newFixture(t, 0)
	if _, err := f.db.Writer().Exec(`INSERT INTO roles (name) VALUES ('admin'), ('viewer')`); err != nil {
		t.Fatal(err)
	}
	f.s.Directory = &fakeDirectory{resolveErr: unreachable}
	_, err := f.run(t, userSource{users: legacyUsers()})
	refusedWith(t, err, importer.CodeDirectoryUnavailable)
	f.reopen(t)
	f.s.Directory = matching()
	if _, err := f.run(t, userSource{users: legacyUsers()}); err != nil {
		t.Fatalf("the retry: %v", err)
	}
	if !f.marker(t) {
		t.Fatal("the retry wrote no marker")
	}
}

// The rehearsal runs migrate --import with no network and no directory settings: its directory part is skipped, and
// the import is otherwise whole. --import-check --directory, and serve, need the settings.
func TestRehearsalWithoutDirectorySkipsIt(t *testing.T) {
	none := func(string) string { return "" }
	settings := func(k string) string {
		if k == "LDAP_URL" {
			return "ldaps://directory.example.test"
		}
		return ""
	}
	opened := 0
	open := func() (importer.Directory, error) { opened++; return matching(), nil }

	dir, err := importer.PreFlightDirectory(none, false, open)
	if err != nil || dir != nil || opened != 0 {
		t.Fatalf("migrate --import without settings: dir %v, err %v, opened %d; want it skipped", dir, err, opened)
	}
	if _, err := importer.PreFlightDirectory(none, true, open); err == nil || !strings.Contains(err.Error(), "LDAP_URL") || opened != 0 {
		t.Fatalf("--import-check --directory without settings: err %v, opened %d; want a refusal naming LDAP_URL", err, opened)
	}
	if dir, err := importer.PreFlightDirectory(settings, false, open); err != nil || dir == nil || opened != 1 {
		t.Fatalf("migrate --import with settings: dir %v, err %v, opened %d; want the directory", dir, err, opened)
	}
	broken := errors.New("config: LDAP_BIND_DN is required")
	if _, err := importer.PreFlightDirectory(settings, false, func() (importer.Directory, error) { return nil, broken }); !errors.Is(err, broken) {
		t.Fatalf("settings that do not load: err %v, want it returned", err)
	}

	// Skipped, the import is whole: users, identities and roles, the marker, and no directory asked.
	f := newFixture(t, 0)
	if _, err := f.db.Writer().Exec(`INSERT INTO roles (name) VALUES ('admin'), ('viewer')`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.run(t, userSource{users: legacyUsers()}); err != nil {
		t.Fatal(err)
	}
	if !f.marker(t) {
		t.Fatal("no marker")
	}

	// migrate --import-check --directory: the source's checks, then the directory's, problems by id on the terminal.
	g := newFixture(t, 0)
	dirty := matching()
	delete(dirty.entries, "sub-bo")
	g.s.Directory = dirty
	var out bytes.Buffer
	err = importer.CheckOnly(context.Background(), g.s, userSource{users: legacyUsers()}, &out)
	refusedWith(t, err, importer.CodeDirectoryMismatch)
	if !strings.Contains(out.String(), "directory_unresolved 0b5c3e9a-2222-4aaa-8bbb-000000000002") {
		t.Fatalf("--import-check --directory printed:\n%s", out.String())
	}
}

// rulesDirectory is fakeDirectory that, as *ldap.Directory does, says which role set its answers are of.
type rulesDirectory struct {
	*fakeDirectory
	rs acl.RoleSet
}

func (d rulesDirectory) RoleSet() acl.RoleSet { return d.rs }

// TestDirectoryPreFlightRefusesAConflict is the pre-flight's row (spec 2026-12-09 §6.9, §7.2): an imported directory
// user whose groups give both roles of an exclusive pair is refused with directory_mismatch, as directory_conflict, by
// id and counts only; with the import's transaction, so is one given a role that can never hold grants while holding an
// imported grant.
func TestDirectoryPreFlightRefusesAConflict(t *testing.T) {
	ctx := context.Background()
	const ana, bo = "0b5c3e9a-1111-4aaa-8bbb-000000000001", "0b5c3e9a-2222-4aaa-8bbb-000000000002"
	rs := kittest.Roles(t, `roles:
  admin: [x:manage]
  viewer: [x:read]
  guardian: [x:write]
grant_only:
  guardian: {holders: [viewer]}
exclusive:
  - [admin, viewer]
`)
	refused := func(t *testing.T, problems []importer.Problem, err error, ids ...string) {
		t.Helper()
		var r *importer.Refusal
		if !errors.As(err, &r) || r.Code != importer.CodeDirectoryMismatch || r.Counts["directory_mismatched"] != int64(len(ids)) {
			t.Fatalf("err %v, want %s for %d", err, importer.CodeDirectoryMismatch, len(ids))
		}
		var want []importer.Problem
		for _, id := range ids {
			want = append(want, importer.Problem{Code: "directory_conflict", ID: id})
		}
		if !slices.Equal(problems, want) {
			t.Fatalf("problems %v, want %v", problems, want)
		}
	}
	// ana's entry gives admin and viewer.
	problems, err := importer.DirectoryPreFlight(ctx, nil, rulesDirectory{matching(), rs}, legacyUsers())
	refused(t, problems, err, ana)
	// Without the rules, the same entries pass, as before.
	if problems, err := importer.DirectoryPreFlight(ctx, nil, matching(), legacyUsers()); err != nil || len(problems) > 0 {
		t.Fatalf("without rules: problems %v, err %v", problems, err)
	}

	// bo, an admin, holds an imported grant.
	db := rolesDB(t)
	if _, err := db.Writer().Exec(`INSERT INTO roles (name) VALUES ('guardian')`); err != nil {
		t.Fatal(err)
	}
	inTx(t, db, func(tx *sql.Tx) {
		if _, err := importer.ImportUsers(ctx, tx, legacyUsers(), userOpts); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(`INSERT INTO grants (user_id, resource_type, resource_id, role) VALUES ($1, 'kid', 'k1', 'guardian')`, bo); err != nil {
			t.Fatal(err)
		}
		dir := matching()
		dir.entries["sub-ana"] = ldap.Answer{Found: true, EntryUUID: "uuid-ana", UID: "ana", InPeople: true, InTenant: true,
			Roles: []string{"admin"}}
		problems, err := importer.DirectoryPreFlight(ctx, tx, rulesDirectory{dir, rs}, legacyUsers())
		refused(t, problems, err, bo)
	})
}

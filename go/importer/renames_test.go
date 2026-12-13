package importer_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/davcs86/homelab-tenant-kit/go/importer"
)

// renameUsers are synthetic, in import order: names the kit keeps (ana, bo, bo-ef56ab, cy), one stripped of its
// leading '_' (_zed), one that collides once stripped and takes 6 of the id's [a-z0-9] (.ana), and one whose 6-character
// candidate is taken too and takes 8 (-bo).
func renameUsers() []importer.ImportedUser {
	return []importer.ImportedUser{
		{ID: "0b5c3e9a-1111-4aaa-8bbb-000000000001", Username: "ana", CreatedAt: 1700000000},
		{ID: "0b5c3e9a-2222-4aaa-8bbb-000000000002", Username: "_zed", CreatedAt: 1700000100},
		{ID: "ab12cd34-3333-4aaa-8bbb-000000000003", Username: ".ana", CreatedAt: 1700000200},
		{ID: "ef56ab78-4444-4aaa-8bbb-000000000004", Username: "-bo", CreatedAt: 1700000300},
		{ID: "0b5c3e9a-5555-4aaa-8bbb-000000000005", Username: "bo", CreatedAt: 1700000400},
		{ID: "0b5c3e9a-6666-4aaa-8bbb-000000000006", Username: "bo-ef56ab", CreatedAt: 1700000500},
		{ID: "0b5c3e9a-7777-4aaa-8bbb-000000000007", Username: "cy", CreatedAt: 1700000600},
	}
}

// usersOnly is a UserSource whose Import writes notes only, never handing its users to ImportUsers; err fails Users.
type usersOnly struct {
	noteSource
	users []importer.ImportedUser
	err   error
}

func (s usersOnly) Users(context.Context, *sql.DB) ([]importer.ImportedUser, error) {
	return s.users, s.err
}

// checkOnly runs migrate --import-check against f's source with an empty DATA_DIR, and fails if it writes there.
func checkOnly(t *testing.T, f *fixture, src importer.Source) (string, error) {
	t.Helper()
	data := t.TempDir()
	var out strings.Builder
	err := importer.CheckOnly(context.Background(), importer.Settings{DataDir: data, From: f.from, File: "legacy.db"}, src, &out)
	if entries, _ := os.ReadDir(data); len(entries) != 0 {
		t.Fatalf("--import-check left %v in DATA_DIR", entries)
	}
	return out.String(), err
}

func printed(t *testing.T, o importer.Outcome) string {
	t.Helper()
	var b strings.Builder
	if err := o.Print(&b); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func reversed[T any](s []T) []T {
	out := slices.Clone(s)
	slices.Reverse(out)
	return out
}

func renamedLines(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if strings.HasPrefix(l, "renamed: ") {
			out = append(out, l)
		}
	}
	return out
}

// Decision 21: the rehearsal shows affected users on the host terminal. migrate --import-check prints, writing nothing,
// the renames migrate --import then applies and prints: one line per renamed user in import order, the two names only,
// nothing for a name kept, and nothing in the log.
func TestImportCheckAndImportPrintTheRenames(t *testing.T) {
	forward := []string{"renamed: _zed -> zed", "renamed: .ana -> ana-ab12cd", "renamed: -bo -> bo-ef56ab78"}
	for name, c := range map[string]struct {
		users []importer.ImportedUser
		want  []string
	}{
		"in the source's order": {renameUsers(), forward},
		"in the reverse order":  {reversed(renameUsers()), reversed(forward)},
	} {
		t.Run(name, func(t *testing.T) {
			src := userSource{users: c.users}
			f := newFixture(t, 0)
			lines := strings.Join(c.want, "\n") + "\n"

			check, err := checkOnly(t, f, src)
			if err != nil {
				t.Fatal(err)
			}
			if want := "source sqlite_master_sha256 notes-v1\n" + lines + "problems: 0\n"; check != want {
				t.Fatalf("--import-check printed\n%s\nwant\n%s", check, want)
			}

			out, err := f.run(t, src)
			if err != nil {
				t.Fatal(err)
			}
			imported := printed(t, out)
			if want := "rows assignments: 0\nrows directory_roles: 0\nrows identities: 0\nrows users: 7\n" + lines + "problems: 0\n"; imported != want {
				t.Fatalf("--import printed\n%s\nwant\n%s", imported, want)
			}
			if !slices.Equal(renamedLines(check), renamedLines(imported)) {
				t.Fatalf("check and import disagree:\n%s\n%s", check, imported)
			}
			// What was printed is what was written.
			for _, r := range c.want {
				from, to, _ := strings.Cut(strings.TrimPrefix(r, "renamed: "), " -> ")
				var n int
				if err := f.db.Reader().QueryRow(`SELECT count(*) FROM users u WHERE u.username = $1`, to).Scan(&n); err != nil || n != 1 {
					t.Fatalf("%s: %d users named %q, err %v", from, n, to, err)
				}
			}
			log := f.log.String()
			if strings.Contains(log, "renamed") {
				t.Fatalf("the log holds a rename: %s", log)
			}
			for _, u := range c.users {
				if strings.Contains(log, u.ID) || strings.Contains(log, `"`+u.Username+`"`) {
					t.Fatalf("the log names a user: %s", log)
				}
			}

			// A second run finds the marker and applies nothing, so it prints no rename.
			again, err := f.run(t, src)
			if err != nil {
				t.Fatal(err)
			}
			if s := printed(t, again); strings.Contains(s, "renamed") {
				t.Fatalf("a run after the marker printed %q", s)
			}
		})
	}
}

// A name the rule cannot resolve refuses as before, and nothing prints it as renamed: --import-check names its id as a
// rename problem; --import refuses check_failed, prints no rename and writes nothing.
func TestUnresolvedRenamePrintsNoRename(t *testing.T) {
	const unresolved = "0b5c3e9a-9999-4aaa-8bbb-000000000009"
	users := []importer.ImportedUser{
		{ID: "0b5c3e9a-2222-4aaa-8bbb-000000000002", Username: "_zed", CreatedAt: 1700000100},
		{ID: unresolved, Username: "._-", CreatedAt: 1700000200},
	}
	f := newFixture(t, 0)

	check, err := checkOnly(t, f, userSource{users: users})
	refusedWith(t, err, importer.CodeCheckFailed)
	if want := "source sqlite_master_sha256 notes-v1\nrenamed: _zed -> zed\nproblems: 1\nrename " + unresolved + "\n"; check != want {
		t.Fatalf("--import-check printed\n%s\nwant\n%s", check, want)
	}

	// Through ImportUsers, which refuses the name.
	out, err := f.run(t, userSource{users: users})
	refusedWith(t, err, importer.CodeCheckFailed)
	if s := printed(t, out); strings.Contains(s, "renamed") {
		t.Fatalf("a refused import printed %q", s)
	}

	// A UserSource whose Import does not hand its users to ImportUsers: Run itself refuses the name.
	g := newFixture(t, 0)
	out, err = g.run(t, usersOnly{users: users})
	refusedWith(t, err, importer.CodeCheckFailed)
	if s := printed(t, out); strings.Contains(s, "renamed") || !slices.Contains(out.Problems, importer.Problem{Code: "rename", ID: unresolved}) {
		t.Fatalf("a refused import printed %q, problems %v", s, out.Problems)
	}
	for _, db := range []*fixture{f, g} {
		if db.marker(t) {
			t.Fatal("an unresolved name wrote the marker")
		}
	}
	var n int
	if err := f.db.Reader().QueryRow(`SELECT count(*) FROM users`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("users after the refusal: %d, err %v", n, err)
	}
}

// A Source that is no UserSource (webhooks-mcp's) prints no rename; a UserSource whose Users fails refuses
// check_failed.
func TestRenamesOnlyFromAUserSource(t *testing.T) {
	f := newFixture(t, 2)
	check, err := checkOnly(t, f, noteSource{})
	if err != nil || check != "source sqlite_master_sha256 notes-v1\nproblems: 0\n" {
		t.Fatalf("--import-check printed %q, err %v", check, err)
	}
	out, err := f.run(t, noteSource{})
	if err != nil {
		t.Fatal(err)
	}
	if s := printed(t, out); s != "rows notes: 2\nproblems: 0\n" {
		t.Fatalf("--import printed %q", s)
	}

	failing := usersOnly{err: errors.New("legacy: users unreadable")}
	g := newFixture(t, 0)
	check, err = checkOnly(t, g, failing)
	refusedWith(t, err, importer.CodeCheckFailed)
	if check != "" {
		t.Fatalf("--import-check printed %q before refusing", check)
	}
	_, err = g.run(t, failing)
	refusedWith(t, err, importer.CodeCheckFailed)
	if g.marker(t) {
		t.Fatal("a failing Users wrote the marker")
	}
}

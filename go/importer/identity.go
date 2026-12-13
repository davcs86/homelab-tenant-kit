package importer

import (
	"cmp"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"fmt"
	"maps"
	"slices"

	"github.com/davcs86/homelab-tenant-kit/go/acl"
	"github.com/davcs86/homelab-tenant-kit/go/identity"
	"github.com/davcs86/homelab-tenant-kit/go/identity/local"
)

// The identity helpers (spec 2026-12-09 §6.3, v1.3): a tenant's importer hands its legacy users and grants to
// ImportUsers and ImportGrants in Import, and the same slices to CheckUsers and CheckGrants in Check.

// ImportedUser is one legacy user as a tenant's importer reads it. ID is kept as the kit's user id; Username goes
// through the rename rule (RenameUsername); CreatedAt and UpdatedAt are Unix seconds, a zero UpdatedAt (a source that
// keeps none) taking CreatedAt; PasswordHash, when set, becomes the local
// identity's hash byte for byte and must be an argon2id hash with the kit's parameters; External are the user's
// identities at a provider or the directory, kept verbatim; Role is the role the source implied, if any.
type ImportedUser struct {
	ID, Username string
	Disabled     bool
	CreatedAt    int64
	UpdatedAt    int64
	PasswordHash string
	External     []ExternalIdentity
	Role         string
}

// updatedAt is the user's last change as the kit keeps it: UpdatedAt, or CreatedAt when the source kept none.
func (u ImportedUser) updatedAt() int64 {
	if u.UpdatedAt == 0 {
		return u.CreatedAt
	}
	return u.UpdatedAt
}

// ExternalIdentity is an identity at a provider (Issuer the provider's URL) or the directory (Issuer ldap).
type ExternalIdentity struct {
	Issuer, Subject string
}

// UserOptions are what CheckUsers holds the users to: OIDCIssuer is the API's OIDC_ISSUER, which every imported
// identity's issuer must equal byte for byte, or the kit admits none of them (OQ-20).
type UserOptions struct {
	OIDCIssuer string
}

// Rename is a username the rename rule changed: for the host terminal only, never a log.
type Rename struct {
	ID, From, To string
}

// Renames are the renames of an import, in the users' order.
type Renames []Rename

// UserSource is a Source whose import carries users: Users returns them as Import hands them to ImportUsers. The
// directory pre-flight resolves them (Settings.Directory), and migrate --import-check and --import print, from them,
// each username the rename rule changes (decision 21: the rehearsal shows affected users on the host terminal).
type UserSource interface {
	Users(ctx context.Context, src *sql.DB) ([]ImportedUser, error)
}

// ErrRenameUnresolved refuses an import whose usernames the rename rule cannot resolve; it names no one.
type ErrRenameUnresolved struct{ Count int }

func (e *ErrRenameUnresolved) Error() string {
	return fmt.Sprintf("importer: the rename rule cannot resolve %d imported usernames", e.Count)
}

// ImportUsers writes users into the kit's tables through tx (spec 2026-12-09 §6.3, §7.2): each user under its id with
// the username the rename rule gives; a local identity (subject = the id) with the hash when PasswordHash is set; each
// external identity verbatim, with no secret. Roles are seeded as the source implies: directory_roles for an enabled
// user with an external identity, none for a disabled one (resolved again before re-enabling), and assignments for a
// user with none, enabled or not (OQ-19). An unknown role refuses with acl.ErrUnknownRole, a name the rule cannot
// resolve with *ErrRenameUnresolved; either writes nothing the caller keeps, since the caller rolls tx back. opt is
// what CheckUsers will hold the users to.
func ImportUsers(ctx context.Context, tx *sql.Tx, users []ImportedUser, _ UserOptions) (Renames, error) {
	names, renames, unresolved := rename(users)
	if len(unresolved) > 0 {
		return nil, &ErrRenameUnresolved{Count: len(unresolved)}
	}
	known := map[string]bool{}
	for _, u := range users {
		if u.Role == "" || known[u.Role] {
			continue
		}
		var ok bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM roles WHERE name = $1)`, u.Role).Scan(&ok); err != nil {
			return nil, fmt.Errorf("importer: read roles: %w", err)
		}
		if !ok {
			return nil, fmt.Errorf("importer: %w %q", acl.ErrUnknownRole, u.Role)
		}
		known[u.Role] = true
	}
	for _, u := range users {
		if _, err := tx.ExecContext(ctx, `INSERT INTO users (id, username, disabled, created_at, updated_at) VALUES ($1, $2, $3, $4, $5)`,
			u.ID, names[u.ID], boolInt(u.Disabled), u.CreatedAt, u.updatedAt()); err != nil {
			return nil, fmt.Errorf("importer: write users: %w", err)
		}
		if u.PasswordHash != "" {
			if _, err := tx.ExecContext(ctx, `INSERT INTO identities (user_id, issuer, subject, secret_hash) VALUES ($1, $2, $3, $4)`,
				u.ID, identity.LocalIssuer, u.ID, u.PasswordHash); err != nil {
				return nil, fmt.Errorf("importer: write identities: %w", err)
			}
		}
		for _, e := range u.External {
			if _, err := tx.ExecContext(ctx, `INSERT INTO identities (user_id, issuer, subject) VALUES ($1, $2, $3)`,
				u.ID, e.Issuer, e.Subject); err != nil {
				return nil, fmt.Errorf("importer: write identities: %w", err)
			}
		}
		if table := seededTable(u); table != "" {
			if _, err := tx.ExecContext(ctx, `INSERT INTO `+table+` (user_id, role) VALUES ($1, $2)`, u.ID, u.Role); err != nil {
				return nil, fmt.Errorf("importer: write %s: %w", table, err)
			}
		}
	}
	return renames, nil
}

// seededTable is where u's role goes (OQ-19): none without a role, or for a disabled user with an external identity;
// directory_roles for an enabled one; assignments for a user with no external identity.
func seededTable(u ImportedUser) string {
	switch {
	case u.Role == "":
		return ""
	case len(u.External) == 0:
		return "assignments"
	case u.Disabled:
		return ""
	}
	return "directory_roles"
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// row is one row of a kit table as Check compares it: its user id and its other columns.
type row struct {
	user string
	cols []string
}

// tableRows are the rows of one table, for one side, sorted.
type tableRows []row

func (rs tableRows) sorted() tableRows {
	out := slices.Clone(rs)
	slices.SortFunc(out, func(a, b row) int {
		return cmp.Or(cmp.Compare(a.user, b.user), slices.Compare(a.cols, b.cols))
	})
	return out
}

// sum is SHA-256 over every row's columns, each length-prefixed, in sorted order.
func (rs tableRows) sum() [32]byte {
	h := sha256.New()
	for _, r := range rs.sorted() {
		for _, c := range append([]string{r.user}, r.cols...) {
			_ = binary.Write(h, binary.BigEndian, uint64(len(c)))
			h.Write([]byte(c))
		}
	}
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
}

// byUser groups the rows by user id.
func (rs tableRows) byUser() map[string]tableRows {
	out := map[string]tableRows{}
	for _, r := range rs.sorted() {
		out[r.user] = append(out[r.user], r)
	}
	return out
}

// CheckUsers holds what ImportUsers wrote through tx to src, users as the source holds them (spec 2026-12-09 §6.3,
// §8.2): the kit's users, identities, directory_roles and assignments, each by count and SHA-256 over every carried
// column, against what src implies; each rename re-derived by the rule; each hash an argon2id hash with the kit's
// parameters; each identity's issuer byte-equal to opt.OIDCIssuer (OQ-20); the seeded roles as the source implies. It
// returns the kit tables' counts and the problems by user id, for the terminal only: user, rename, identity, roles,
// hash, issuer, and checksum (by table) should the sums differ with no user found.
func CheckUsers(ctx context.Context, tx *sql.Tx, src []ImportedUser, opt UserOptions) (Counts, []Problem, error) {
	names, renames, unresolved := rename(src)
	renamed := map[string]bool{}
	for _, r := range renames {
		renamed[r.ID] = true
	}
	var problems []Problem
	add := func(code, id string) {
		if p := (Problem{Code: code, ID: id}); !slices.Contains(problems, p) {
			problems = append(problems, p)
		}
	}
	for _, id := range unresolved {
		add("rename", id)
	}

	want := map[string]tableRows{}
	for _, u := range src {
		want["users"] = append(want["users"], row{u.ID, []string{names[u.ID], fmt.Sprint(boolInt(u.Disabled)), fmt.Sprint(u.CreatedAt),
			fmt.Sprint(u.updatedAt())}})
		if u.PasswordHash != "" {
			want["identities"] = append(want["identities"], row{u.ID, []string{identity.LocalIssuer, u.ID, u.PasswordHash}})
			if local.CheckHash(u.PasswordHash) != nil {
				add("hash", u.ID)
			}
		}
		for _, e := range u.External {
			want["identities"] = append(want["identities"], row{u.ID, []string{e.Issuer, e.Subject, "\x00"}})
			if e.Issuer != opt.OIDCIssuer {
				add("issuer", u.ID)
			}
		}
		if table := seededTable(u); table != "" {
			want[table] = append(want[table], row{u.ID, []string{u.Role}})
		}
	}

	got := map[string]tableRows{}
	queries := map[string]string{
		"users":           `SELECT id, username, CAST(disabled AS TEXT), CAST(created_at AS TEXT), CAST(updated_at AS TEXT) FROM users`,
		"identities":      `SELECT user_id, issuer, subject, COALESCE(secret_hash, char(0)) FROM identities`,
		"directory_roles": `SELECT user_id, role FROM directory_roles`,
		"assignments":     `SELECT user_id, role FROM assignments`,
	}
	counts := Counts{}
	for _, table := range slices.Sorted(maps.Keys(queries)) {
		rs, err := readRows(ctx, tx, queries[table])
		if err != nil {
			return nil, nil, fmt.Errorf("importer: read %s: %w", table, err)
		}
		got[table] = rs
		counts[table] = int64(len(rs))
	}

	codes := map[string]string{"users": "user", "identities": "identity", "directory_roles": "roles", "assignments": "roles"}
	for _, table := range slices.Sorted(maps.Keys(queries)) {
		if want[table].sum() == got[table].sum() {
			continue
		}
		w, g := want[table].byUser(), got[table].byUser()
		found := false
		for _, id := range slices.Sorted(maps.Keys(union(w, g))) {
			if slices.EqualFunc(w[id], g[id], func(a, b row) bool { return slices.Equal(a.cols, b.cols) }) {
				continue
			}
			found = true
			code := codes[table]
			if table == "users" && renamed[id] && len(w[id]) == 1 && len(g[id]) == 1 &&
				slices.Equal(w[id][0].cols[1:], g[id][0].cols[1:]) {
				code = "rename"
			}
			add(code, id)
		}
		if !found {
			add("checksum", table)
		}
	}
	slices.SortFunc(problems, func(a, b Problem) int { return cmp.Or(cmp.Compare(a.Code, b.Code), cmp.Compare(a.ID, b.ID)) })
	return counts, problems, nil
}

func union(a, b map[string]tableRows) map[string]bool {
	out := map[string]bool{}
	for k := range a {
		out[k] = true
	}
	for k := range b {
		out[k] = true
	}
	return out
}

// readRows reads q's rows: a user id, then text columns.
func readRows(ctx context.Context, tx *sql.Tx, q string) (tableRows, error) {
	rows, err := tx.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	n, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	var out tableRows
	for rows.Next() {
		vals := make([]string, len(n))
		ptrs := make([]any, len(n))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		out = append(out, row{vals[0], vals[1:]})
	}
	return out, rows.Err()
}

// ImportedGrant is one legacy grant: a user's role on one resource (spec 2026-12-09 §6.3; first used by
// happybabytracker, OQ-24).
type ImportedGrant struct {
	UserID, ResourceType, ResourceID, Role string
}

// ImportGrants writes grants into the kit's grants table through tx. An unknown role refuses with acl.ErrUnknownRole.
func ImportGrants(ctx context.Context, tx *sql.Tx, grants []ImportedGrant) error {
	for _, g := range grants {
		res, err := tx.ExecContext(ctx, `INSERT INTO grants (user_id, resource_type, resource_id, role)
			SELECT $1, $2, $3, name FROM roles WHERE name = $4`, g.UserID, g.ResourceType, g.ResourceID, g.Role)
		if err != nil {
			return fmt.Errorf("importer: write grants: %w", err)
		}
		if n, err := res.RowsAffected(); err != nil {
			return fmt.Errorf("importer: write grants: %w", err)
		} else if n == 0 {
			return fmt.Errorf("importer: %w %q", acl.ErrUnknownRole, g.Role)
		}
	}
	return nil
}

// CheckGrants holds the kit's grants to src by count and SHA-256 over every column; a difference is a problem grant by
// user id.
func CheckGrants(ctx context.Context, tx *sql.Tx, src []ImportedGrant) (Counts, []Problem, error) {
	var want tableRows
	for _, g := range src {
		want = append(want, row{g.UserID, []string{g.ResourceType, g.ResourceID, g.Role}})
	}
	got, err := readRows(ctx, tx, `SELECT user_id, resource_type, resource_id, role FROM grants`)
	if err != nil {
		return nil, nil, fmt.Errorf("importer: read grants: %w", err)
	}
	counts := Counts{"grants": int64(len(got))}
	if want.sum() == got.sum() {
		return counts, nil, nil
	}
	w, g := want.byUser(), got.byUser()
	var problems []Problem
	for _, id := range slices.Sorted(maps.Keys(union(w, g))) {
		if !slices.EqualFunc(w[id], g[id], func(a, b row) bool { return slices.Equal(a.cols, b.cols) }) {
			problems = append(problems, Problem{Code: "grant", ID: id})
		}
	}
	if len(problems) == 0 {
		problems = append(problems, Problem{Code: "checksum", ID: "grants"})
	}
	return counts, problems, nil
}

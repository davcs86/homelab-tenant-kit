package useradmin_test

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/davcs86/homelab-tenant-kit/go/acl"
	"github.com/davcs86/homelab-tenant-kit/go/identity"
	"github.com/davcs86/homelab-tenant-kit/go/internal/kittest"
	"github.com/davcs86/homelab-tenant-kit/go/rpc"
	"github.com/davcs86/homelab-tenant-kit/go/session"
	"github.com/davcs86/homelab-tenant-kit/go/store"
	"github.com/davcs86/homelab-tenant-kit/go/useradmin"
)

const inviteIssuer = "https://sso.example.test"

// inviteWorld is a tenant on happybabytracker's access model with a table of its own invitations, an admin with the
// directory's sign-in change callback, and a session manager. told collects what the callback is told.
func inviteWorld(t *testing.T) (db *store.DB, admin *useradmin.Admin, sessions *session.Manager, told *[]string) {
	t.Helper()
	db, rs := kittest.OpenWith(t, familyRoles)
	told = new([]string)
	changes := func(_ context.Context, _ *sql.Tx, userID string, from, to []string, _ time.Time) error {
		*told = append(*told, userID+" "+strings.Join(from, ",")+" > "+strings.Join(to, ","))
		return nil
	}
	admin = useradmin.New(db, rs, nil, useradmin.WithSignInChanges(changes))
	internal, err := rpc.InternalTokenAuthenticator(strings.Repeat("i", 40))
	if err != nil {
		t.Fatal(err)
	}
	if sessions, err = session.NewManager(db, internal, time.Hour); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Writer().Exec(`CREATE TABLE tenant_invites (token TEXT NOT NULL, spent_by TEXT)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Writer().Exec(`INSERT INTO tenant_invites (token) VALUES ('inv-1')`); err != nil {
		t.Fatal(err)
	}
	return db, admin, sessions, told
}

// redeem is a tenant's service-only SSO invitation RPC: in one transaction it spends the invitation, links the claims'
// identity to the user the invitation names, admits the person with AdmitTx, starts their session with CreateTx, and
// then runs after, the rest of the tenant's writes.
func redeem(ctx context.Context, db *store.DB, admin *useradmin.Admin, sessions *session.Manager, userID string, res identity.Result,
	after func(tx *sql.Tx) error) (token string, adm identity.Admitted, err error) {
	tx, err := db.Writer().BeginTx(ctx, nil)
	if err != nil {
		return "", identity.Admitted{}, err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	spent, err := tx.ExecContext(ctx, `UPDATE tenant_invites SET spent_by = $1 WHERE token = 'inv-1' AND spent_by IS NULL`, userID)
	if err != nil {
		return "", identity.Admitted{}, err
	}
	if n, err := spent.RowsAffected(); err != nil || n != 1 {
		return "", identity.Admitted{}, errors.New("the invitation is spent")
	}
	if err = identity.Link(ctx, tx, userID, res.Issuer, res.Subject); err != nil {
		return "", identity.Admitted{}, err
	}
	if adm, err = admin.AdmitTx(ctx, tx, res, "t-"); err != nil {
		return "", adm, err
	}
	if token, _, err = sessions.CreateTx(ctx, tx, adm.ID, "oidc", session.Meta{}); err != nil {
		return "", adm, err
	}
	if err = after(tx); err != nil {
		return "", adm, err
	}
	return token, adm, tx.Commit()
}

// invited adds the user an invitation names, as the admin's CreateUserTx does: a parent with no identity yet.
func invited(t *testing.T, db *store.DB, username string) string {
	t.Helper()
	tx, err := db.Writer().Begin()
	if err != nil {
		t.Fatal(err)
	}
	id, err := identity.CreateUserTx(context.Background(), tx, username, "parent")
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	return id
}

// TestAdmitTxRedeemsAnSSOInvitationInOneTransaction (spec 2026-12-09 G26, Phase 6 Task A7; Review Focus 6): AdmitTx
// admits inside the caller's transaction as Admit does, filling the role rules, the roles from the groups, the sign-in
// change callback, the record and the directory user id, so an SSO invitation's spend, link, admission, session and the
// tenant's own writes commit together or not at all. A later failure rolls every one back and leaves the invitation
// usable.
func TestAdmitTxRedeemsAnSSOInvitationInOneTransaction(t *testing.T) {
	db, admin, sessions, told := inviteWorld(t)
	ctx := context.Background()
	pam := invited(t, db, "pam")
	// t-guardian is a grant-only role's group: GroupRoles never gives it.
	res := identity.Result{Issuer: inviteIssuer, Subject: "s-pam", Username: "Pam", Groups: []string{"t-parent", "t-guardian"}}
	if _, err := db.Writer().Exec(`CREATE TABLE tenant_profiles (user_id TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	profile := func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO tenant_profiles (user_id) VALUES ($1)`, pam)
		return err
	}
	later := errors.New("the tenant's own write failed")
	nothing := func() {
		t.Helper()
		if got := stateOf(t, db, pam); got != (state{assignments: 1}) {
			t.Fatalf("after a rolled-back redemption pam is %+v, want only the invitation's assignment", got)
		}
		if n := count(t, db, `SELECT count(*) FROM tenant_invites WHERE spent_by IS NULL`) +
			count(t, db, `SELECT count(*) FROM tenant_profiles`); n != 1 {
			t.Fatal("a rolled-back redemption spent the invitation or wrote the tenant's row")
		}
	}

	if _, _, err := redeem(ctx, db, admin, sessions, pam, res, func(tx *sql.Tx) error {
		if err := profile(tx); err != nil {
			return err
		}
		return later
	}); !errors.Is(err, later) {
		t.Fatalf("redeem with a later failure: %v", err)
	}
	nothing()

	*told = nil
	token, adm, err := redeem(ctx, db, admin, sessions, pam, res, profile)
	if err != nil {
		t.Fatal(err)
	}
	if adm.ID != pam || adm.Created {
		t.Fatalf("admitted %+v, want the invitation's user pam, not a new one", adm)
	}
	if roles := rolesOf(t, db, pam); !slices.Equal(roles, []string{"parent"}) {
		t.Fatalf("pam's roles %v, want the directory's parent", roles)
	}
	if n := count(t, db, `SELECT count(*) FROM directory_roles WHERE user_id = $1 AND role = 'parent'`, pam); n != 1 {
		t.Fatal("the admission did not record the directory's roles")
	}
	if n := count(t, db, `SELECT count(*) FROM identities WHERE user_id = $1 AND issuer = $2 AND subject = 's-pam'
		AND directory_user_id = 'pam'`, pam, inviteIssuer); n != 1 {
		t.Fatal("the sign-in did not record the folded username as the directory user id")
	}
	if n := count(t, db, `SELECT count(*) FROM users WHERE id = $1 AND signed_in_at IS NOT NULL`, pam); n != 1 {
		t.Fatal("the sign-in was not recorded")
	}
	// Linked, pam's roles come from the directory only: from none to parent, told once, in the transaction.
	if want := []string{pam + "  > parent"}; !slices.Equal(*told, want) {
		t.Fatalf("told %q, want %q", *told, want)
	}
	if p, err := sessions.Resolve(ctx, token); err != nil || p.UserID != pam {
		t.Fatalf("the session resolves to %+v, %v", p, err)
	}
	if n := count(t, db, `SELECT count(*) FROM tenant_invites WHERE spent_by = $1`, pam) +
		count(t, db, `SELECT count(*) FROM tenant_profiles WHERE user_id = $1`, pam); n != 2 {
		t.Fatal("the committed redemption lost the spend or the tenant's row")
	}
	// The invitation is spent: a second redemption is refused and changes nothing.
	if _, _, err := redeem(ctx, db, admin, sessions, pam, res, profile); err == nil {
		t.Fatal("a spent invitation was redeemed again")
	}
}

// TestAdmitTxTellsTheSignInChange: AdmitTx tells the admin's sign-in change callback (WithSignInChanges) of a change to
// a holder's roles, inside the caller's transaction; a rollback undoes what the callback wrote with it.
func TestAdmitTxTellsTheSignInChange(t *testing.T) {
	db, admin, _, told := inviteWorld(t)
	ctx := context.Background()
	pam := signIn(t, admin, "pam", "t-parent")
	*told = nil
	tx, err := db.Writer().BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	res := identity.Result{Issuer: inviteIssuer, Subject: "pam", Username: "pam", Groups: []string{"t-parent", "t-admin"}}
	if _, err := admin.AdmitTx(ctx, tx, res, "t-"); !errors.Is(err, acl.ErrRoleConflict) {
		t.Fatalf("a holder whose groups give both exclusive roles: %v", err)
	}
	if want := []string{pam + " parent > admin,parent"}; !slices.Equal(*told, want) {
		t.Fatalf("told %q, want %q", *told, want)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if roles := rolesOf(t, db, pam); !slices.Equal(roles, []string{"parent"}) {
		t.Fatalf("pam's roles %v after the rollback, want parent", roles)
	}
}

// TestAdmitTxRefusesAConflictWritingNothingForANewPerson (spec 2026-12-09 §6.9; Review Focus 6): a person whose groups
// give both of an exclusive pair is refused with acl.ErrRoleConflict; for a new person nothing is written, the
// invitation stays usable and no session starts. AdmitTx never creates a user: an identity linked to nobody is
// identity.ErrNotLinked, writing nothing, so an invitation always names the user it admits.
func TestAdmitTxRefusesAConflictWritingNothingForANewPerson(t *testing.T) {
	db, admin, sessions, told := inviteWorld(t)
	ctx := context.Background()
	users := count(t, db, `SELECT count(*) FROM users`)

	both := identity.Result{Issuer: inviteIssuer, Subject: "s-cid", Username: "cid", Groups: []string{"t-admin", "t-parent"}}
	// The invitation's user is created in the same transaction: a new person.
	_, _, err := func() (string, identity.Admitted, error) {
		tx, err := db.Writer().BeginTx(ctx, nil)
		if err != nil {
			return "", identity.Admitted{}, err
		}
		defer func() { _ = tx.Rollback() }()
		id, err := identity.CreateUserTx(ctx, tx, "cid", "parent")
		if err != nil {
			return "", identity.Admitted{}, err
		}
		if err := identity.Link(ctx, tx, id, both.Issuer, both.Subject); err != nil {
			return "", identity.Admitted{}, err
		}
		adm, err := admin.AdmitTx(ctx, tx, both, "t-")
		if err != nil {
			return "", adm, err
		}
		token, _, err := sessions.CreateTx(ctx, tx, adm.ID, "oidc", session.Meta{})
		if err != nil {
			return "", adm, err
		}
		return token, adm, tx.Commit()
	}()
	if !errors.Is(err, acl.ErrRoleConflict) {
		t.Fatalf("a new person with both exclusive roles: %v", err)
	}
	if n := count(t, db, `SELECT count(*) FROM users`); n != users {
		t.Fatalf("%d users after a refused new person, want %d", n, users)
	}
	if n := count(t, db, `SELECT count(*) FROM identities WHERE issuer <> 'local'`) + count(t, db, `SELECT count(*) FROM sessions`) +
		count(t, db, `SELECT count(*) FROM directory_roles`); n != 0 {
		t.Fatalf("a refused new person left %d identities, sessions or roles", n)
	}

	// The callback was told inside the transaction the refusal rolled back; what it wrote went with it.
	if len(*told) != 1 || !strings.HasSuffix((*told)[0], "  > admin,parent") {
		t.Fatalf("told %q", *told)
	}
	*told = nil

	// Linked to nobody: refused, writing nothing, even with roles that do not conflict.
	tx, err := db.Writer().BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	stranger := identity.Result{Issuer: inviteIssuer, Subject: "s-dan", Username: "dan", Groups: []string{"t-parent"}}
	if _, err := admin.AdmitTx(ctx, tx, stranger, "t-"); !errors.Is(err, identity.ErrNotLinked) {
		t.Fatalf("an identity linked to nobody: %v", err)
	}
	if n := countTx(t, tx, `SELECT count(*) FROM users`); n != users {
		t.Fatal("AdmitTx created a user")
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	// A refused person in none of the tenant's role groups is identity.ErrNoRole.
	nobody := identity.Result{Issuer: inviteIssuer, Subject: "s-eve", Username: "eve", Groups: []string{"t-guardian", "other"}}
	eve := invited(t, db, "eve")
	if _, _, err := redeem(ctx, db, admin, sessions, eve, nobody, func(*sql.Tx) error { return nil }); !errors.Is(err, identity.ErrNoRole) {
		t.Fatalf("a person in no role group: %v", err)
	}
	if got := stateOf(t, db, eve); got != (state{assignments: 1}) || count(t, db, `SELECT count(*) FROM tenant_invites WHERE spent_by IS NULL`) != 1 {
		t.Fatalf("a refused redemption wrote: %+v", got)
	}
	if len(*told) != 0 {
		t.Fatalf("told %q of people refused before any role was recorded", *told)
	}
}

func countTx(t *testing.T, tx *sql.Tx, q string, args ...any) int {
	t.Helper()
	var n int
	if err := tx.QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

package directory_test

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/davcs86/homelab-tenant-kit/go/acl"
	"github.com/davcs86/homelab-tenant-kit/go/directory"
	"github.com/davcs86/homelab-tenant-kit/go/identity"
	"github.com/davcs86/homelab-tenant-kit/go/internal/kittest"
	"github.com/davcs86/homelab-tenant-kit/go/store"
	"github.com/davcs86/homelab-tenant-kit/go/useradmin"
)

// signInRoles is a role set with three roles, so a sign-in can lose one and keep others.
const signInRoles = `roles:
  reader: [report:read]
  editor: [report:read, report:write]
  admin: [tenantkit_users:read, tenantkit_users:manage, report:read]
`

// signer signs people in through single sign-on as the session service does with the directory: identity.Admit records
// the roles and tells directory.SignIn of a change.
type signer struct {
	t       *testing.T
	db      *store.DB
	roleSet acl.RoleSet
}

func newSigner(t *testing.T) *signer {
	db, roles := kittest.OpenWith(t, signInRoles)
	return &signer{t: t, db: db, roleSet: roles}
}

func (s *signer) result(name string) identity.Result {
	return identity.Result{Issuer: ssoIssuer, Subject: "sub-" + name, Username: name}
}

// signIn admits name with roles as a recorded sign-in with the directory's change recorder.
func (s *signer) signIn(name string, roles ...string) (identity.Admitted, error) {
	return identity.Admit(context.Background(), s.db, identity.Admission{Result: s.result(name), Roles: roles, Record: true,
		DirectoryUserID: name, Changes: directory.SignIn})
}

// holder creates name holding roles, with two sessions, and returns their id.
func (s *signer) holder(name string, roles ...string) string {
	s.t.Helper()
	a, err := identity.Admit(context.Background(), s.db, identity.Admission{Result: s.result(name), Roles: roles, Record: true})
	if err != nil {
		s.t.Fatal(err)
	}
	for _, h := range []string{"a", "b"} {
		exec(s.t, s.db, `INSERT INTO sessions (token_hash, id, user_id, source, created_at, last_seen_at, expires_at) VALUES ($1, $1, $2, 'oidc', 0, 0, $3)`,
			h+"-"+a.ID, a.ID, time.Now().Add(12*time.Hour).Unix())
	}
	return a.ID
}

func (s *signer) roles(id string) []string {
	s.t.Helper()
	roles, err := acl.UserRoles(context.Background(), s.db, id)
	if err != nil {
		s.t.Fatal(err)
	}
	return roles
}

func (s *signer) sessions(id string) int {
	s.t.Helper()
	var n int
	if err := s.db.Reader().QueryRow(`SELECT count(*) FROM sessions WHERE user_id = $1`, id).Scan(&n); err != nil {
		s.t.Fatal(err)
	}
	return n
}

func (s *signer) cleanups() int {
	s.t.Helper()
	var n int
	if err := s.db.Reader().QueryRow(`SELECT count(*) FROM tenantkit_role_cleanup`).Scan(&n); err != nil {
		s.t.Fatal(err)
	}
	return n
}

// dueNear fails unless due is Delay after a time between before and after, to the second.
func dueNear(t *testing.T, due int64, before, after time.Time) {
	t.Helper()
	if due < before.Add(directory.Delay).Unix() || due > after.Add(directory.Delay).Unix() {
		t.Fatalf("due at %d, want a day after the sign-in (%d to %d)", due, before.Add(directory.Delay).Unix(),
			after.Add(directory.Delay).Unix())
	}
}

// TestSignInLossRecordsACleanup: a sign-in that confirms a role loss records it as a refresh does (spec 2026-12-09
// decision 20, decision 26, §6.8): one record holding the roles lost and the set held before, due a day after the
// sign-in, and the person's earlier sessions end; the sign-in's roles are the source's.
func TestSignInLossRecordsACleanup(t *testing.T) {
	s := newSigner(t)
	ana := s.holder("ana", "editor", "reader")
	before := time.Now()
	if _, err := s.signIn("ana", "reader"); err != nil {
		t.Fatal(err)
	}
	got := mustCleanup(t, s.db, ana)
	dueNear(t, got.Due, before, time.Now())
	if got.Lost != "editor" || got.Old != "editor reader" || got.Failures != 0 || got.Held || got.Ran.Valid {
		t.Fatalf("cleanup %+v, want editor lost from editor reader", got)
	}
	if roles, n := s.roles(ana), s.sessions(ana); !slices.Equal(roles, []string{"reader"}) || n != 0 {
		t.Fatalf("roles %v and %d sessions, want [reader] and none", roles, n)
	}
	if n := s.cleanups(); n != 1 {
		t.Fatalf("%d cleanup records, want 1", n)
	}
	// A loss with a gain records the role lost.
	bo := s.holder("bo", "reader")
	if _, err := s.signIn("bo", "editor"); err != nil {
		t.Fatal(err)
	}
	if got := mustCleanup(t, s.db, bo); got.Lost != "reader" || got.Old != "reader" {
		t.Fatalf("cleanup %+v, want reader lost from reader", got)
	}
}

// TestSignInGainRecordsNothing: a sign-in that only gains roles records no cleanup; it ends the earlier sessions, as any
// change to the role set does (decision 20). One that changes nothing records nothing and ends nothing.
func TestSignInGainRecordsNothing(t *testing.T) {
	s := newSigner(t)
	ana := s.holder("ana", "reader")
	if _, err := s.signIn("ana", "editor", "reader"); err != nil {
		t.Fatal(err)
	}
	if _, ok := cleanup(t, s.db, ana); ok {
		t.Fatal("a gain recorded a cleanup")
	}
	if roles, n := s.roles(ana), s.sessions(ana); !slices.Equal(roles, []string{"editor", "reader"}) || n != 0 {
		t.Fatalf("after a gain: roles %v and %d sessions, want [editor reader] and none", roles, n)
	}
	bo := s.holder("bo", "editor", "reader")
	if _, err := s.signIn("bo", "reader", "editor"); err != nil {
		t.Fatal(err)
	}
	if _, ok := cleanup(t, s.db, bo); ok {
		t.Fatal("an unchanged sign-in recorded a cleanup")
	}
	if n := s.sessions(bo); n != 2 {
		t.Fatalf("an unchanged sign-in left %d sessions, want 2", n)
	}
	// A first sign-in creates the user with their roles: nothing is lost.
	c, err := s.signIn("carol", "reader")
	if err != nil || !c.Created {
		t.Fatalf("first sign-in: %+v, %v", c, err)
	}
	if n := s.cleanups(); n != 0 {
		t.Fatalf("%d cleanup records, want none", n)
	}
}

// TestSignInLossMergesAPendingCleanup: a loss at sign-in merges into the person's pending record as
// TestRecordMergesLossesAndDelays expects: the lost roles and the old sets join, the record falls due a day after the
// sign-in, and its failures start again.
func TestSignInLossMergesAPendingCleanup(t *testing.T) {
	s := newSigner(t)
	ana := s.holder("ana", "admin", "reader")
	record(t, s.db, ana, []string{"editor"}, []string{"editor", "reader"}, t0)
	exec(t, s.db, `UPDATE tenantkit_role_cleanup SET failures = 2`)
	before := time.Now()
	if _, err := s.signIn("ana", "reader"); err != nil {
		t.Fatal(err)
	}
	got := mustCleanup(t, s.db, ana)
	dueNear(t, got.Due, before, time.Now())
	if got.Lost != "admin editor" || got.Old != "admin editor reader" || got.Failures != 0 {
		t.Fatalf("cleanup %+v, want admin editor lost from admin editor reader, no failures", got)
	}
	if n := s.cleanups(); n != 1 {
		t.Fatalf("%d cleanup records, want 1", n)
	}
}

// TestSignInClearingRolesRecordsTheLoss: a sign-in refused because the person holds no role group clears a holder's
// roles (identity.go Admit), and a sign-in the directory refuses because the person is outside the tenant withdraws them
// (Withdraw): each is a loss found at sign-in and records it (spec 2026-12-09 §6.8, decision 20).
func TestSignInClearingRolesRecordsTheLoss(t *testing.T) {
	s := newSigner(t)
	ana := s.holder("ana", "editor", "reader")
	if _, err := s.signIn("ana"); !errors.Is(err, identity.ErrNoRole) {
		t.Fatalf("err %v, want ErrNoRole", err)
	}
	if got := mustCleanup(t, s.db, ana); got.Lost != "editor reader" || got.Old != "editor reader" {
		t.Fatalf("no role group: cleanup %+v", got)
	}
	if roles, n := s.roles(ana), s.sessions(ana); len(roles) != 0 || n != 0 {
		t.Fatalf("no role group: roles %v and %d sessions, want none", roles, n)
	}
	bo := s.holder("bo", "reader")
	id, err := identity.WithdrawWith(context.Background(), s.db, s.result("bo"), directory.SignIn)
	if err != nil || id != bo {
		t.Fatalf("withdraw: %q, %v", id, err)
	}
	if got := mustCleanup(t, s.db, bo); got.Lost != "reader" || got.Old != "reader" {
		t.Fatalf("outside the tenant: cleanup %+v", got)
	}
	if roles, n := s.roles(bo), s.sessions(bo); len(roles) != 0 || n != 0 {
		t.Fatalf("outside the tenant: roles %v and %d sessions, want none", roles, n)
	}
}

// TestSignInRefusalsRecordNothing: a refused sign-in that changes no role (a disabled holder, a person no user holds, a
// person in no role group who already holds none) records nothing and ends no session.
func TestSignInRefusalsRecordNothing(t *testing.T) {
	s := newSigner(t)
	ana := s.holder("ana", "reader")
	if err := useradmin.New(s.db, acl.RoleSet{}, nil).SetDisabled(context.Background(), useradmin.HostOperator, ana, true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.signIn("ana"); !errors.Is(err, identity.ErrDisabled) {
		t.Fatalf("disabled: err %v", err)
	}
	if _, err := identity.Admit(context.Background(), s.db, identity.Admission{Result: s.result("stranger"), Roles: []string{"reader"},
		Record: true, Accounts: identity.ExistingAccounts, Changes: directory.SignIn}); !errors.Is(err, identity.ErrNotLinked) {
		t.Fatalf("stranger: err %v", err)
	}
	bo := s.holder("bo", "reader")
	inTx(t, s.db, func(tx *sql.Tx) error { return acl.SetDirectoryRoles(context.Background(), tx, bo, nil) })
	if _, err := s.signIn("bo"); !errors.Is(err, identity.ErrNoRole) {
		t.Fatalf("no role, none held: err %v", err)
	}
	if n := s.sessions(bo); n != 2 {
		t.Fatalf("a refusal that changed nothing left %d sessions, want 2", n)
	}
	if id, err := identity.WithdrawWith(context.Background(), s.db, s.result("bo"), directory.SignIn); err != nil || id != "" {
		t.Fatalf("withdraw of a person holding none: %q, %v", id, err)
	}
	if n := s.cleanups(); n != 0 {
		t.Fatalf("%d cleanup records, want none", n)
	}
}

// TestSignInWithoutTheDirectoryRecordsNothing: without tenantkit.yaml's directory, nothing is told of a change: a loss
// at sign-in records nothing and ends no session, as before v1.3.
func TestSignInWithoutTheDirectoryRecordsNothing(t *testing.T) {
	s := newSigner(t)
	ana := s.holder("ana", "editor", "reader")
	if _, err := identity.Admit(context.Background(), s.db, identity.Admission{Result: s.result("ana"), Roles: []string{"reader"},
		Record: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := identity.Withdraw(context.Background(), s.db, s.result("ana")); err != nil {
		t.Fatal(err)
	}
	if n, k := s.cleanups(), s.sessions(ana); n != 0 || k != 2 {
		t.Fatalf("%d cleanup records and %d sessions, want none and 2", n, k)
	}
}

// TestSignInLossLogsNoName: the kit's admission with the directory writes no line naming the person: no username, no
// subject, no directory user id.
func TestSignInLossLogsNoName(t *testing.T) {
	s := newSigner(t)
	var log bytes.Buffer
	admin := useradmin.New(s.db, s.roleSet, slog.New(slog.NewJSONHandler(&log, nil)), useradmin.WithSignInChanges(directory.SignIn))
	res := identity.Result{Issuer: ssoIssuer, Subject: "sub-dora", Username: "Dora", Groups: []string{"ref-editor", "ref-reader"}}
	ctx := context.Background()
	dora, err := admin.Admit(ctx, res, "ref-", identity.ProvisionAccounts, true)
	if err != nil {
		t.Fatal(err)
	}
	res.Groups = []string{"ref-reader"}
	if _, err := admin.Admit(ctx, res, "ref-", identity.ProvisionAccounts, true); err != nil {
		t.Fatal(err)
	}
	res.Groups = nil
	if _, err := admin.Admit(ctx, res, "ref-", identity.ProvisionAccounts, true); !errors.Is(err, identity.ErrNoRole) {
		t.Fatalf("err %v, want ErrNoRole", err)
	}
	if got := mustCleanup(t, s.db, dora.ID); got.Lost != "editor reader" {
		t.Fatalf("cleanup %+v, want editor reader lost", got)
	}
	out := log.String()
	for _, name := range []string{"dora", "Dora", "sub-dora"} {
		if strings.Contains(out, name) {
			t.Fatalf("the log holds %q: %s", name, out)
		}
	}
}

// TestSignInChangeErrorAbortsTheSignIn: an error recording the change rolls the sign-in back: the roles, the sessions and
// the sign-in time stay as they were.
func TestSignInChangeErrorAbortsTheSignIn(t *testing.T) {
	s := newSigner(t)
	ana := s.holder("ana", "editor", "reader")
	exec(t, s.db, `UPDATE users SET signed_in_at = 1 WHERE id = $1`, ana)
	boom := errors.New("boom")
	failing := func(ctx context.Context, tx *sql.Tx, userID string, from, to []string, at time.Time) error {
		if err := directory.SignIn(ctx, tx, userID, from, to, at); err != nil {
			return err
		}
		return boom
	}
	if _, err := identity.Admit(context.Background(), s.db, identity.Admission{Result: s.result("ana"), Roles: []string{"reader"},
		Record: true, Changes: failing}); !errors.Is(err, boom) {
		t.Fatalf("err %v, want boom", err)
	}
	if roles, n := s.roles(ana), s.sessions(ana); !slices.Equal(roles, []string{"editor", "reader"}) || n != 2 {
		t.Fatalf("roles %v and %d sessions, want unchanged", roles, n)
	}
	var at int64
	if err := s.db.Reader().QueryRow(`SELECT signed_in_at FROM users WHERE id = $1`, ana).Scan(&at); err != nil || at != 1 {
		t.Fatalf("signed in at %d, %v; want unchanged", at, err)
	}
	if n := s.cleanups(); n != 0 {
		t.Fatalf("%d cleanup records, want none", n)
	}
}

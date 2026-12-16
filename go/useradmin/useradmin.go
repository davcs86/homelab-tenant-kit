// Package useradmin holds the user-administration operations that the admin CLI and AdminService share.
// Every mutation writes one audit line naming ids only, never a password or a token.
package useradmin

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"time"

	"github.com/davcs86/homelab-tenant-kit/go/acl"
	"github.com/davcs86/homelab-tenant-kit/go/directory"
	identityv1 "github.com/davcs86/homelab-tenant-kit/go/gen/tenantkit/identity/v1"
	"github.com/davcs86/homelab-tenant-kit/go/identity"
	"github.com/davcs86/homelab-tenant-kit/go/identity/local"
	"github.com/davcs86/homelab-tenant-kit/go/session"
	"github.com/davcs86/homelab-tenant-kit/go/store"
)

var (
	// ErrLastManager refuses a change that would leave no enabled user holding the users-manage permission.
	ErrLastManager = errors.New("useradmin: refused (last manager): no other enabled user would hold " +
		identityv1.PermTenantkitUsersManage + "; give it to another user first")
	// ErrDenied is the caller's refusal of a change before it reaches an operation here.
	ErrDenied = errors.New("useradmin: denied")
	// ErrLocalUsersOff refuses creating a local user or setting a local password while password sign-in is off.
	ErrLocalUsersOff = errors.New("useradmin: password sign-in is off")
)

// NotLocalError refuses a password operation on a user with no local identity.
type NotLocalError struct{ Source string }

func (e *NotLocalError) Error() string {
	return "useradmin: the user's identity comes from " + e.Source + "; only a local user has a password here"
}

// UndeclaredScopeError refuses a token scope that roles.yaml does not declare.
type UndeclaredScopeError struct{ Scope string }

func (e *UndeclaredScopeError) Error() string {
	return fmt.Sprintf("admin: scope %q is not declared in roles.yaml", e.Scope)
}

// EmptyScopeError refuses a token scope whose permission list is empty: it would grant nothing.
type EmptyScopeError struct{ Scope string }

func (e *EmptyScopeError) Error() string {
	return fmt.Sprintf("admin: scope %q grants no permission", e.Scope)
}

// Actor kinds an audit line names.
const (
	ActorUser = "user"
	ActorHost = "host"
	// ActorIssuer is an external identity source creating a user on first use.
	ActorIssuer = "issuer"
)

// Actor is who makes a change. The host operator, at the admin CLI, has no id.
type Actor struct {
	Kind string
	ID   string
}

// HostOperator is the person running the admin CLI on the host.
var HostOperator = Actor{Kind: ActorHost}

// UserActor is the signed-in user with id.
func UserActor(id string) Actor { return Actor{Kind: ActorUser, ID: id} }

// Admin runs the operations over one database and role set; log receives the audit lines.
type Admin struct {
	db    *store.DB
	roles acl.RoleSet
	log   *slog.Logger
	// noLocalSignIn: nobody signs in with a password, so a local user's assigned roles manage nothing.
	noLocalSignIn bool
	// roleLoss is the tenant's role-loss hook, which a disable runs; nil runs none.
	roleLoss directory.Hook
	// preChange is the tenant's pre-change hook, which each change to a person's access runs first; nil runs none.
	preChange acl.PreChangeHook
	// signInChanges is told of a change a sign-in makes to a holder's roles; nil tells nothing.
	signInChanges identity.RoleChange
}

// Option configures New.
type Option func(*Admin)

// WithoutLocalSignIn is for a service where password sign-in is off (AUTH_MODE oidc, or no local source): the
// lock-out guard then counts only directory users, by the roles their last sign-in recorded.
func WithoutLocalSignIn() Option { return func(a *Admin) { a.noLocalSignIn = true } }

// WithRoleLossHook has a disable run h, the tenant's role-loss hook, inside its transaction (spec 2026-12-09 decision 26).
func WithRoleLossHook(h directory.Hook) Option { return func(a *Admin) { a.roleLoss = h } }

// WithPreChangeHook has h, the tenant's pre-change hook, run first inside the transaction of a disable, an assignment,
// a revocation, a grant, an ungrant and an unlink of the user's last single sign-on or directory identity, before
// the role-loss hook; an error from h aborts the change (spec 2026-12-09 §6.9, G19).
func WithPreChangeHook(h acl.PreChangeHook) Option { return func(a *Admin) { a.preChange = h } }

// WithSignInChanges has Admit and Withdraw tell f, inside their transaction, of a change they make to a holder's roles:
// with tenantkit.yaml's directory, directory.SignIn ends the person's sessions and records the delayed cleanup of a
// loss (spec 2026-12-09 decision 20, §6.8).
func WithSignInChanges(f identity.RoleChange) Option { return func(a *Admin) { a.signInChanges = f } }

// New returns the operations over db; a nil log discards the audit lines.
func New(db *store.DB, roles acl.RoleSet, log *slog.Logger, opts ...Option) *Admin {
	if log == nil {
		log = slog.New(slog.NewJSONHandler(io.Discard, nil))
	}
	a := &Admin{db: db, roles: roles, log: log}
	for _, o := range opts {
		o(a)
	}
	return a
}

// User is a user with their roles (acl.UserRoles).
type User struct {
	identity.User
	Roles []string
}

// List returns every user with their roles, ordered by username.
func (a *Admin) List(ctx context.Context) ([]User, error) {
	users, err := identity.List(ctx, a.db)
	if err != nil {
		return nil, err
	}
	out := make([]User, len(users))
	for i, u := range users {
		out[i].User = u
		if out[i].Roles, err = acl.UserRoles(ctx, a.db, u.ID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Get returns the user with userID, or identity.ErrNoUser.
func (a *Admin) Get(ctx context.Context, userID string) (User, error) {
	u, err := identity.Lookup(ctx, a.db, userID)
	if err != nil {
		return User{}, err
	}
	roles, err := acl.UserRoles(ctx, a.db, userID)
	if err != nil {
		return User{}, err
	}
	return User{User: u, Roles: roles}, nil
}

// Audit writes the one line for a change refused before it reached an operation here.
func (a *Admin) Audit(ctx context.Context, actor Actor, action, target string, err error) {
	a.log.InfoContext(ctx, "audit",
		slog.String("actor_kind", actor.Kind),
		slog.String("actor_id", actor.ID),
		slog.String("action", action),
		slog.String("target_id", target),
		slog.String("outcome", Outcome(err)))
}

// Outcome names err for an audit line: ok, a refusal's reason, or error.
func Outcome(err error) string {
	var notLocal *NotLocalError
	var undeclared *UndeclaredScopeError
	var empty *EmptyScopeError
	switch {
	case err == nil:
		return "ok"
	case errors.Is(err, ErrLastManager):
		return "last_manager"
	case errors.Is(err, ErrDenied):
		return "denied"
	case errors.As(err, &notLocal), errors.Is(err, ErrLocalUsersOff):
		return "not_local"
	case errors.Is(err, identity.ErrNoUser), errors.Is(err, acl.ErrNoTarget), errors.Is(err, session.ErrNoToken),
		errors.Is(err, ErrNoIdentity), errors.Is(err, directory.ErrNoCleanup):
		return "not_found"
	case errors.Is(err, local.ErrUsernameTaken), errors.Is(err, identity.ErrUsernameTaken), errors.Is(err, session.ErrTokenNameTaken),
		errors.Is(err, identity.ErrIdentityTaken), errors.Is(err, identity.ErrLinkRequired), errors.Is(err, identity.ErrAlreadyLinked),
		errors.Is(err, acl.ErrOneRolePerResource):
		return "exists"
	case errors.Is(err, identity.ErrNoRole):
		return "no_role"
	case errors.Is(err, acl.ErrRoleConflict):
		return "role_conflict"
	case errors.Is(err, identity.ErrNotLinked):
		return "not_linked"
	case errors.Is(err, identity.ErrDisabled):
		return "disabled"
	case errors.Is(err, acl.ErrDirectoryUser):
		return "directory_user"
	case errors.As(err, &undeclared), errors.As(err, &empty), errors.Is(err, acl.ErrUnknownRole), errors.Is(err, acl.ErrGrantOnly),
		errors.Is(err, local.ErrPasswordLength),
		errors.Is(err, local.ErrUsernameFormat), errors.Is(err, identity.ErrNoUsername), errors.Is(err, identity.ErrLocalIssuer),
		errors.Is(err, identity.ErrUsernameFormat):
		return "invalid"
	}
	return "error"
}

// CreateUser adds a local user with a password and roles; it returns the new user's id. A grant-only role is refused
// with acl.ErrGrantOnly, and both roles of an exclusive pair with acl.ErrRoleConflict (spec 2026-12-09 §6.9).
func (a *Admin) CreateUser(ctx context.Context, actor Actor, username, password string, roles ...string) (id string, err error) {
	defer func() { a.Audit(ctx, actor, "CreateUser", id, err) }()
	if err := a.roles.CheckRoles(roles); err != nil {
		return "", err
	}
	return local.Create(ctx, a.db, username, password, roles...)
}

// CreateExternalUser adds a user whose only identity is (issuer, subject); their roles come from that
// source's groups. It returns the new user's id.
func (a *Admin) CreateExternalUser(ctx context.Context, actor Actor, username, issuer, subject string) (id string, err error) {
	defer func() { a.Audit(ctx, actor, "CreateExternalUser", id, err) }()
	return identity.CreateExternal(ctx, a.db, username, issuer, subject)
}

// LinkIdentity gives an existing user the identity (issuer, subject); from then on the user's roles come
// from that source's groups. It returns ErrLastManager, changing nothing, when that would leave no manager.
func (a *Admin) LinkIdentity(ctx context.Context, actor Actor, userID, issuer, subject string) (err error) {
	defer func() { a.Audit(ctx, actor, "LinkIdentity", userID, err) }()
	return a.guarded(ctx, func(tx *sql.Tx) error { return identity.Link(ctx, tx, userID, issuer, subject) })
}

// Admit lets in the person res proves, mapping res.Groups named <groupPrefix><role> to roles and creating the user
// on first use under identity.Admit's rule. It is the one decision for every external identity source; record is
// set by a sign-in through the provider. A creation and a refusal are audited.
func (a *Admin) Admit(ctx context.Context, res identity.Result, groupPrefix string, accounts identity.ExternalAccounts, record bool) (adm identity.Admitted, err error) {
	defer func() {
		if adm.Created || err != nil {
			a.Audit(ctx, Actor{Kind: ActorIssuer}, "ProvisionUser", adm.ID, err)
		}
	}()
	adm, err = identity.Admit(ctx, a.db, identity.Admission{Result: res, Roles: a.roles.GroupRoles(groupPrefix, res.Groups),
		Rules: a.roles, Accounts: accounts, Record: record, DirectoryUserID: directoryUserID(res, record), Changes: a.signInChanges})
	return adm, err
}

// AdmitTx is Admit for a sign-in through the provider, made inside the caller's tx with identity.AdmitTx: the roles
// res.Groups map to under groupPrefix, roles.yaml's rules, the sign-in change callback (WithSignInChanges), the record
// and the directory user id are filled as Admit fills them, so a tenant cannot leave one out. It is how a tenant's
// service-only RPC redeems an SSO invitation (spec 2026-12-09 G26): spend the invitation, identity.Link the claims'
// identity to the user it names, AdmitTx, then session.Manager.CreateTx, in one transaction. It never creates a user
// (identity.ExistingAccounts): an identity linked to nobody is identity.ErrNotLinked, so an invitation always names the
// user it admits. Its refusals are identity.AdmitTx's, after which the caller rolls tx back; it writes no audit line,
// so run it in Guarded's change or audit the redemption yourself.
func (a *Admin) AdmitTx(ctx context.Context, tx *sql.Tx, res identity.Result, groupPrefix string) (identity.Admitted, error) {
	return identity.AdmitTx(ctx, tx, identity.Admission{Result: res, Roles: a.roles.GroupRoles(groupPrefix, res.Groups),
		Rules: a.roles, Accounts: identity.ExistingAccounts, Record: true, DirectoryUserID: directoryUserID(res, true),
		Changes: a.signInChanges})
}

// directoryUserID is the LLDAP user id a recorded sign-in gives (spec 2026-12-09 decision 20): the username the source
// proved, folded, which is the folded preferred_username for single sign-on and the uid for ldap.
func directoryUserID(res identity.Result, record bool) string {
	if !record {
		return ""
	}
	return identity.FoldUsername(res.Username)
}

// Withdraw clears the directory roles of the user holding res's identity, which its source says is no longer in the
// tenant; a change is audited, and with nothing to clear nothing is written or audited.
func (a *Admin) Withdraw(ctx context.Context, res identity.Result) error {
	id, err := identity.WithdrawWith(ctx, a.db, res, a.signInChanges)
	if id != "" {
		a.Audit(ctx, Actor{Kind: ActorIssuer}, "WithdrawRoles", id, err)
	}
	return err
}

// LinkSignedIn gives the signed-in user userID the identity res, which they have just proved at the provider, and
// records the roles res.Groups map to. A person holding none of the tenant's role groups is identity.ErrNoRole; one
// whose roles conflict (acl.RoleSet.Conflicted) is acl.ErrRoleConflict; a link that would leave no manager is
// ErrLastManager. Each changes nothing.
func (a *Admin) LinkSignedIn(ctx context.Context, userID string, res identity.Result, groupPrefix string) (err error) {
	defer func() { a.Audit(ctx, UserActor(userID), "LinkIdentity", userID, err) }()
	roles := a.roles.GroupRoles(groupPrefix, res.Groups)
	if len(roles) == 0 {
		return identity.ErrNoRole
	}
	return a.guarded(ctx, func(tx *sql.Tx) error {
		if err := identity.Link(ctx, tx, userID, res.Issuer, res.Subject); err != nil {
			return err
		}
		// Linking is a sign-in through the provider: it starts the user's session.
		if err := identity.RecordSignIn(ctx, tx, userID, res.Issuer, res.Subject, directoryUserID(res, true), time.Now()); err != nil {
			return err
		}
		if err := acl.SetDirectoryRoles(ctx, tx, userID, roles); err != nil {
			return err
		}
		if conflict, err := a.roles.Conflicted(ctx, tx, userID, roles); err != nil || conflict {
			return cmp.Or(err, acl.ErrRoleConflict)
		}
		return nil
	})
}

// SetDisabled disables or enables a user; disabling also deletes the user's sessions and access tokens, and runs the
// cleanup of every role the user loses (spec 2026-12-09 decision 26): in the same transaction, the role-loss hook with
// the user's current roles joined with a pending cleanup's old set as the old roles and none as the new, and the
// pending cleanup is deleted. A hook error aborts the disable. It returns ErrLastManager, changing nothing, when the
// change would leave no manager.
func (a *Admin) SetDisabled(ctx context.Context, actor Actor, userID string, disabled bool) (err error) {
	defer func() { a.Audit(ctx, actor, "SetUserDisabled", userID, err) }()
	return a.guarded(ctx, func(tx *sql.Tx) error { return a.SetDisabledTx(ctx, tx, userID, disabled) })
}

// SetDisabledTx is SetDisabled's change inside tx, with no audit line: run it in Guarded's change, which guards and
// audits it, beside the tenant's own writes. A disable runs the pre-change hook first.
func (a *Admin) SetDisabledTx(ctx context.Context, tx *sql.Tx, userID string, disabled bool) error {
	if disabled {
		if err := exists(ctx, tx, userID); err != nil {
			return err
		}
		if err := a.before(ctx, tx, acl.Change{Op: acl.OpDisable, UserID: userID}); err != nil {
			return err
		}
	}
	res, err := tx.ExecContext(ctx, `UPDATE users SET disabled = $1, updated_at = $3 WHERE id = $2`, disabled, userID, time.Now().Unix())
	if err != nil {
		return fmt.Errorf("useradmin: update user: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return fmt.Errorf("useradmin: update user: %w", err)
	} else if n == 0 {
		return identity.ErrNoUser
	}
	if !disabled {
		return nil
	}
	if err := identity.RevokeAll(ctx, tx, userID); err != nil {
		return err
	}
	current, err := acl.UserRolesTx(ctx, tx, userID)
	if err != nil {
		return err
	}
	return a.cleanUp(ctx, tx, userID, current)
}

// cleanUp runs, inside tx, the cleanup of a user who loses every role, current being the roles they held: the hook with
// those joined with the pending record's old set, and the pending record deleted.
func (a *Admin) cleanUp(ctx context.Context, tx *sql.Tx, userID string, current []string) error {
	pending, err := directory.Take(ctx, tx, userID)
	if err != nil {
		return err
	}
	if a.roleLoss == nil {
		return nil
	}
	old := slices.Concat(current, pending)
	slices.Sort(old)
	return a.roleLoss(ctx, tx, userID, slices.Compact(old), nil)
}

// before runs the pre-change hook, if any, on c inside tx.
func (a *Admin) before(ctx context.Context, tx *sql.Tx, c acl.Change) error {
	if a.preChange == nil {
		return nil
	}
	return a.preChange(ctx, tx, c)
}

// ErrNoIdentity refuses a relink of a user who holds no identity from the issuer.
var ErrNoIdentity = errors.New("useradmin: the user holds no identity from this issuer")

// Unlink removes userID's identity from issuer and ends their sessions (spec 2026-12-09 G24, decision 26). When it was
// their last identity from a directory or a provider, the same transaction clears their directory_roles and assignments
// (acl.UserRoles would fall back to the assignments), drops any hold of a pass, and runs the cleanup of every role they
// held: the role-loss hook with their roles joined with a pending record's old set as the old roles and none as the new,
// the pending record deleted; a hook error aborts the unlink. One that leaves another such identity, or removes nothing,
// as legacy allows, only ends the sessions. It returns ErrLastManager, changing nothing, when it would leave no manager.
func (a *Admin) Unlink(ctx context.Context, actor Actor, userID, issuer string) (err error) {
	defer func() { a.Audit(ctx, actor, "UnlinkIdentity", userID, err) }()
	if issuer == identity.LocalIssuer {
		return identity.ErrLocalIssuer
	}
	return a.guarded(ctx, func(tx *sql.Tx) error { return a.UnlinkTx(ctx, tx, userID, issuer) })
}

// UnlinkTx is Unlink's change inside tx, with no audit line: run it in Guarded's change, which guards and audits it,
// beside the tenant's own writes.
func (a *Admin) UnlinkTx(ctx context.Context, tx *sql.Tx, userID, issuer string) error {
	if issuer == identity.LocalIssuer {
		return identity.ErrLocalIssuer
	}
	if err := exists(ctx, tx, userID); err != nil {
		return err
	}
	// The pre-change hook runs first when this unlink removes the user's last identity from a directory or a provider.
	var last bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM identities WHERE user_id = $1 AND issuer = $2)
		AND NOT EXISTS (SELECT 1 FROM identities WHERE user_id = $1 AND issuer <> $2 AND issuer <> $3)`,
		userID, issuer, identity.LocalIssuer).Scan(&last); err != nil {
		return fmt.Errorf("useradmin: read identities: %w", err)
	}
	if last {
		if err := a.before(ctx, tx, acl.Change{Op: acl.OpUnlink, UserID: userID}); err != nil {
			return err
		}
	}
	current, err := acl.UserRolesTx(ctx, tx, userID)
	if err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM identities WHERE user_id = $1 AND issuer = $2`, userID, issuer)
	if err != nil {
		return fmt.Errorf("useradmin: unlink: %w", err)
	}
	removed, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("useradmin: unlink: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = $1`, userID); err != nil {
		return fmt.Errorf("useradmin: end the sessions: %w", err)
	}
	if removed == 0 {
		return nil
	}
	if err := identity.Touch(ctx, tx, userID, time.Now()); err != nil {
		return err
	}
	var others bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM identities WHERE user_id = $1 AND issuer <> $2)`,
		userID, identity.LocalIssuer).Scan(&others); err != nil {
		return fmt.Errorf("useradmin: read identities: %w", err)
	}
	if others {
		return nil
	}
	for _, q := range []string{`DELETE FROM directory_roles WHERE user_id = $1`, `DELETE FROM assignments WHERE user_id = $1`,
		`DELETE FROM tenantkit_directory_hold WHERE user_id = $1`} {
		if _, err := tx.ExecContext(ctx, q, userID); err != nil {
			return fmt.Errorf("useradmin: clear the roles: %w", err)
		}
	}
	return a.cleanUp(ctx, tx, userID, current)
}

// Relink replaces userID's identity from issuer with one whose subject is subject, in one transaction (spec 2026-12-09
// G24): the new identity has no recorded directory user id or entryUUID, so the person is resolved afresh, while their
// roles, sessions, pending cleanup and last successful check (kept per user) stay. It runs no hook. It is guarded like
// every identity change, which it cannot trip, since it keeps the roles. It returns ErrNoIdentity when the user holds no
// identity from issuer, and identity.ErrIdentityTaken when another user holds the new one.
func (a *Admin) Relink(ctx context.Context, actor Actor, userID, issuer, subject string) (err error) {
	defer func() { a.Audit(ctx, actor, "RelinkIdentity", userID, err) }()
	if err := checkRelink(issuer, subject); err != nil {
		return err
	}
	return a.guarded(ctx, func(tx *sql.Tx) error { return a.RelinkTx(ctx, tx, userID, issuer, subject) })
}

// RelinkTx is Relink's change inside tx, with no audit line: run it in Guarded's change, which guards and audits it,
// beside the tenant's own writes.
func (a *Admin) RelinkTx(ctx context.Context, tx *sql.Tx, userID, issuer, subject string) error {
	if err := checkRelink(issuer, subject); err != nil {
		return err
	}
	if err := exists(ctx, tx, userID); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM identities WHERE user_id = $1 AND issuer = $2`, userID, issuer)
	if err != nil {
		return fmt.Errorf("useradmin: relink: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return fmt.Errorf("useradmin: relink: %w", err)
	} else if n == 0 {
		return ErrNoIdentity
	}
	return identity.Link(ctx, tx, userID, issuer, subject)
}

func checkRelink(issuer, subject string) error {
	switch {
	case issuer == identity.LocalIssuer:
		return identity.ErrLocalIssuer
	case issuer == "" || subject == "":
		return errors.New("useradmin: a relink needs the issuer and the new subject")
	}
	return nil
}

// RevokeRole removes a role from a user; removing a role the user lacks is not an error. It returns
// ErrLastManager, changing nothing, when the change would leave no manager.
func (a *Admin) RevokeRole(ctx context.Context, actor Actor, userID, role string) (err error) {
	defer func() { a.Audit(ctx, actor, "RevokeRole", userID, err) }()
	return a.guarded(ctx, func(tx *sql.Tx) error {
		if err := exists(ctx, tx, userID); err != nil {
			return err
		}
		if err := a.before(ctx, tx, acl.Change{Op: acl.OpRevoke, UserID: userID, Role: role}); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM assignments WHERE user_id = $1 AND role = $2`, userID, role); err != nil {
			return fmt.Errorf("useradmin: revoke role: %w", err)
		}
		return nil
	})
}

// AssignRole gives a local user a role from the role set; holding it already is not an error. roles.yaml's rules
// refuse a grant-only role and a role conflicting with those held (acl.RoleSet.AssignTx). The pre-change hook runs
// first, in the same transaction.
func (a *Admin) AssignRole(ctx context.Context, actor Actor, userID, role string) (err error) {
	defer func() { a.Audit(ctx, actor, "AssignRole", userID, err) }()
	if _, err := a.Get(ctx, userID); err != nil {
		return err
	}
	return a.guarded(ctx, func(tx *sql.Tx) error {
		if err := a.before(ctx, tx, acl.Change{Op: acl.OpAssign, UserID: userID, Role: role}); err != nil {
			return err
		}
		return a.roles.AssignTx(ctx, a.db, tx, userID, role)
	})
}

// Grant gives a user a role on one resource, whatever the user's identity source, after the pre-change hook, in one
// transaction (acl.GrantTx). A target GrantTx refuses (acl.ErrNoTarget) is audited as an unknown one is: unnamed.
func (a *Admin) Grant(ctx context.Context, actor Actor, userID, resourceType, resourceID, role string) (err error) {
	defer func() {
		target := userID
		if errors.Is(err, acl.ErrNoTarget) {
			target = ""
		}
		a.Audit(ctx, actor, "Grant", target, err)
	}()
	return a.guarded(ctx, func(tx *sql.Tx) error {
		c := acl.Change{Op: acl.OpGrant, UserID: userID, Role: role, ResourceType: resourceType, ResourceID: resourceID}
		if err := a.before(ctx, tx, c); err != nil {
			return err
		}
		return acl.GrantTx(ctx, tx, a.roles, userID, resourceType, resourceID, role)
	})
}

// Ungrant removes one grant, after the pre-change hook, in one transaction; removing a grant that does not exist is not
// an error.
func (a *Admin) Ungrant(ctx context.Context, actor Actor, userID, resourceType, resourceID, role string) (err error) {
	defer func() { a.Audit(ctx, actor, "Ungrant", userID, err) }()
	return a.guarded(ctx, func(tx *sql.Tx) error {
		c := acl.Change{Op: acl.OpUngrant, UserID: userID, Role: role, ResourceType: resourceType, ResourceID: resourceID}
		if err := a.before(ctx, tx, c); err != nil {
			return err
		}
		return acl.UngrantTx(ctx, tx, userID, resourceType, resourceID, role)
	})
}

// ResetPassword replaces the local password of a user who has a local identity, whatever other
// identities they hold, and deletes the user's sessions and access tokens.
func (a *Admin) ResetPassword(ctx context.Context, actor Actor, userID, password string) (err error) {
	defer func() { a.Audit(ctx, actor, "ResetPassword", userID, err) }()
	u, err := identity.Lookup(ctx, a.db, userID)
	if err != nil {
		return err
	}
	err = local.ChangePassword(ctx, a.db, userID, password, "")
	if errors.Is(err, identity.ErrNoUser) {
		return &NotLocalError{Source: u.Source}
	}
	return err
}

// CheckScopes refuses the first scope roles.yaml does not declare, or declares with no permissions.
func (a *Admin) CheckScopes(scopes []string) error {
	declared := a.roles.Scopes()
	for _, s := range scopes {
		perms, ok := declared[s]
		switch {
		case !ok:
			return &UndeclaredScopeError{Scope: s}
		case len(perms) == 0:
			return &EmptyScopeError{Scope: s}
		}
	}
	return nil
}

// CreateToken issues an access token for an enabled user; every scope must be declared in roles.yaml.
func (a *Admin) CreateToken(ctx context.Context, actor Actor, userID, name string, scopes []string, ttl time.Duration) (token, id string, err error) {
	defer func() { a.Audit(ctx, actor, "CreateToken", id, err) }()
	if err := a.CheckScopes(scopes); err != nil {
		return "", "", err
	}
	return session.NewTokens(a.db).Create(ctx, userID, name, scopes, ttl)
}

// RevokeToken deletes the user's token with id; another user's id answers as an unknown one.
func (a *Admin) RevokeToken(ctx context.Context, actor Actor, userID, id string) (err error) {
	defer func() { a.Audit(ctx, actor, "RevokeToken", id, err) }()
	return session.NewTokens(a.db).Revoke(ctx, userID, id)
}

// Guarded runs change in one write transaction behind the last-manager guard and writes one audit line for it, naming
// actor, action and target, an id: it is how a tenant runs UnlinkTx, SetDisabledTx or RelinkTx, with the role-loss hook
// they run, and its own writes, all committed or none. Any error from change rolls everything back; a change that
// leaves no manager is ErrLastManager.
func (a *Admin) Guarded(ctx context.Context, actor Actor, action, target string, change func(tx *sql.Tx) error) (err error) {
	defer func() { a.Audit(ctx, actor, action, target, err) }()
	return a.guarded(ctx, change)
}

// guardLock serialises every guarded change, so each counts managers after the last one committed.
const guardLock = "tenantkit.useradmin.managers"

// guarded runs change in one write transaction holding guardLock, and rolls it back with ErrLastManager when
// it took the number of enabled managers from some to none.
func (a *Admin) guarded(ctx context.Context, change func(*sql.Tx) error) (err error) {
	tx, err := a.db.Writer().BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("useradmin: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	if err = a.db.LockTx(ctx, tx, guardLock); err != nil {
		return err
	}
	before, err := managers(ctx, tx, a.noLocalSignIn)
	if err != nil {
		return err
	}
	if err = change(tx); err != nil {
		return err
	}
	after, err := managers(ctx, tx, a.noLocalSignIn)
	if err != nil {
		return err
	}
	if before > 0 && after == 0 {
		return ErrLastManager
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("useradmin: %w", err)
	}
	return nil
}

// managers counts enabled users holding users-manage: local users by assigned roles (none when directoryOnly),
// directory users by the roles their last sign-in recorded (acl.UserRoles).
func managers(ctx context.Context, tx *sql.Tx, directoryOnly bool) (int, error) {
	var n int
	err := tx.QueryRowContext(ctx, `SELECT count(DISTINCT r.user_id) FROM (
			SELECT a.user_id, a.role FROM assignments a WHERE NOT $2 AND NOT EXISTS (
				SELECT 1 FROM identities i WHERE i.user_id = a.user_id AND i.issuer <> 'local')
			UNION ALL
			SELECT d.user_id, d.role FROM directory_roles d WHERE EXISTS (
				SELECT 1 FROM identities i WHERE i.user_id = d.user_id AND i.issuer <> 'local')
		) r
		JOIN role_permissions rp ON rp.role = r.role
		JOIN users u ON u.id = r.user_id
		WHERE rp.permission = $1 AND u.disabled = FALSE`,
		identityv1.PermTenantkitUsersManage, directoryOnly).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("useradmin: count managers: %w", err)
	}
	return n, nil
}

func exists(ctx context.Context, tx *sql.Tx, userID string) error {
	var ok bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE id = $1)`, userID).Scan(&ok); err != nil {
		return fmt.Errorf("useradmin: read users: %w", err)
	}
	if !ok {
		return identity.ErrNoUser
	}
	return nil
}

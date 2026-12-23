// Package identity proves who a person is and finds their user record by (issuer, subject), never by username.
package identity

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/davcs86/homelab-tenant-kit/go/acl"
	"github.com/davcs86/homelab-tenant-kit/go/store"
)

// LocalIssuer is the issuer of password identities held in the tenant's database.
const LocalIssuer = "local"

var (
	// ErrInvalidCredentials is the one answer to a wrong password, an unknown username or a disabled user.
	ErrInvalidCredentials = errors.New("identity: invalid credentials")
	// ErrLoginClosed refuses password login while no user exists.
	ErrLoginClosed = errors.New("identity: login is closed until the first user is created")
	// ErrLinkRequired refuses a first directory login whose username belongs to an existing user.
	ErrLinkRequired = errors.New("identity: username taken; sign in locally and link the directory account")
	ErrDisabled     = errors.New("identity: user is disabled")
	ErrNoUser       = errors.New("identity: no such user")
	// ErrUnavailable is a source that could not decide: the person is neither proven nor refused, and nothing changes.
	ErrUnavailable = errors.New("identity: the identity source is unavailable")
)

// Result is a proven identity.
type Result struct {
	Issuer   string
	Subject  string
	Username string
	Groups   []string
}

// Source proves a person's identity from a username and password.
type Source interface {
	Name() string
	Authenticate(ctx context.Context, username, password string) (Result, error)
}

// NewUserID returns a random user id.
func NewUserID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

// FindUser returns the id of the enabled user holding res's identity. A directory identity whose
// username matches an existing user is refused with ErrLinkRequired and writes nothing.
func FindUser(ctx context.Context, db *store.DB, res Result) (string, error) {
	if res.Issuer == "" || res.Subject == "" {
		return "", errors.New("identity: result has no issuer or subject")
	}
	var id string
	var disabled bool
	err := db.Reader().QueryRowContext(ctx, `SELECT u.id, u.disabled FROM identities i JOIN users u ON u.id = i.user_id
		WHERE i.issuer = $1 AND i.subject = $2`, res.Issuer, res.Subject).Scan(&id, &disabled)
	switch {
	case err == nil && disabled:
		return "", ErrDisabled
	case err == nil:
		return id, nil
	case !errors.Is(err, sql.ErrNoRows):
		return "", fmt.Errorf("identity: read identities: %w", err)
	case res.Issuer == LocalIssuer:
		return "", ErrNoUser
	}
	var taken bool
	if err := db.Reader().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE username = $1)`, FoldUsername(res.Username)).Scan(&taken); err != nil {
		return "", fmt.Errorf("identity: read users: %w", err)
	}
	if taken {
		return "", ErrLinkRequired
	}
	// Creating the user on a first directory login belongs to the directory sources.
	return "", ErrNoUser
}

// UserID returns the id of the user named username.
func UserID(ctx context.Context, db *store.DB, username string) (string, error) {
	var id string
	err := db.Reader().QueryRowContext(ctx, `SELECT id FROM users WHERE username = $1`, FoldUsername(username)).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNoUser
	}
	if err != nil {
		return "", fmt.Errorf("identity: read users: %w", err)
	}
	return id, nil
}

// RevokeAll deletes a user's sessions and access tokens inside tx.
func RevokeAll(ctx context.Context, tx *sql.Tx, userID string) error {
	return RevokeAllExcept(ctx, tx, userID, "")
}

// RevokeAllExcept is RevokeAll keeping the one session whose token hash is keepSession.
func RevokeAllExcept(ctx context.Context, tx *sql.Tx, userID, keepSession string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = $1 AND token_hash <> $2`, userID, keepSession); err != nil {
		return fmt.Errorf("identity: revoke sessions: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM access_tokens WHERE user_id = $1`, userID); err != nil {
		return fmt.Errorf("identity: revoke access_tokens: %w", err)
	}
	return nil
}

// User is one row of List.
type User struct {
	ID       string
	Username string
	Disabled bool
	// Source is LocalIssuer, or the issuer of the user's directory identity when there is one.
	Source string
}

// userColumns selects User's fields from users u.
const userColumns = `SELECT u.id, u.username, u.disabled, COALESCE((SELECT min(i.issuer)
	FROM identities i WHERE i.user_id = u.id AND i.issuer <> 'local'), 'local') FROM users u`

// Lookup returns the user with id, or ErrNoUser.
func Lookup(ctx context.Context, db *store.DB, id string) (User, error) {
	var u User
	err := db.Reader().QueryRowContext(ctx, userColumns+` WHERE u.id = $1`, id).Scan(&u.ID, &u.Username, &u.Disabled, &u.Source)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNoUser
	}
	if err != nil {
		return User{}, fmt.Errorf("identity: read users: %w", err)
	}
	return u, nil
}

// LinkedTo reports whether the user userID holds an identity from issuer.
func LinkedTo(ctx context.Context, db *store.DB, userID, issuer string) (bool, error) {
	var linked bool
	if err := db.Reader().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM identities WHERE user_id = $1 AND issuer = $2)`,
		userID, issuer).Scan(&linked); err != nil {
		return false, fmt.Errorf("identity: read identities: %w", err)
	}
	return linked, nil
}

// List returns every user, ordered by username.
func List(ctx context.Context, db *store.DB) ([]User, error) {
	rows, err := db.Reader().QueryContext(ctx, userColumns+` ORDER BY u.username`)
	if err != nil {
		return nil, fmt.Errorf("identity: list users: %w", err)
	}
	defer rows.Close()
	var out []User
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Username, &u.Disabled, &u.Source); err != nil {
			return nil, fmt.Errorf("identity: list users: %w", err)
		}
		out = append(out, u)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("identity: list users: %w", err)
	}
	return out, nil
}

// ExternalAccounts decides what becomes of a person an external identity source (sso, ldap) vouches
// for whose (issuer, subject) no user holds.
type ExternalAccounts string

const (
	// ProvisionAccounts creates the user and its identity on first use. It is the default.
	ProvisionAccounts ExternalAccounts = "provision"
	// ExistingAccounts admits only identities linked to a user beforehand.
	ExistingAccounts ExternalAccounts = "existing"
)

// ErrExternalAccounts refuses a setting other than provision or existing; it never holds the value.
var ErrExternalAccounts = errors.New("must be provision or existing")

// ParseExternalAccounts reads the setting; empty means ProvisionAccounts.
func ParseExternalAccounts(v string) (ExternalAccounts, error) {
	switch ExternalAccounts(v) {
	case "", ProvisionAccounts:
		return ProvisionAccounts, nil
	case ExistingAccounts:
		return ExistingAccounts, nil
	}
	return "", ErrExternalAccounts
}

var (
	// ErrNoUsername refuses to create a user for an identity that names no username.
	ErrNoUsername = errors.New("identity: the identity names no username")
	// ErrIdentityTaken refuses to link an (issuer, subject) that a user already holds.
	ErrIdentityTaken = errors.New("identity: a user already holds this identity")
	// ErrAlreadyLinked refuses to link a user who already holds an identity from that issuer.
	ErrAlreadyLinked = errors.New("identity: the user already holds an identity from this issuer")
	// ErrLocalIssuer refuses an external operation on the local issuer.
	ErrLocalIssuer = errors.New("identity: the local issuer holds passwords, not external identities")
)

// UsernamePattern is what every username must match: a local one as given, an external one lowercased.
var UsernamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

// ErrUsernameFormat refuses an external username that, lowercased, does not match UsernamePattern.
var ErrUsernameFormat = fmt.Errorf("identity: an external username, lowercased, must match %s", UsernamePattern)

var (
	// ErrNoRole refuses a person who holds none of this tenant's role groups: no user is created, and a holder's
	// recorded roles are cleared.
	ErrNoRole = errors.New("identity: the person holds none of this tenant's role groups")
	// ErrNotLinked refuses a person no user holds when accounts are not provisioned.
	ErrNotLinked = errors.New("identity: no user holds this identity; an operator must link it first")
)

// Admission is what Admit decides from: a proven external identity and the roles of this tenant its groups map to.
type Admission struct {
	Result
	Roles    []string
	Accounts ExternalAccounts
	// Record makes Roles the user's directory roles: set on a sign-in through the provider. A created user's are
	// recorded either way.
	Record bool
	// DirectoryUserID is the person's LLDAP user id, recorded on the identity with the user's sign-in time when Record
	// admits them (spec 2026-12-09 decision 20): the folded preferred_username for single sign-on, the uid for ldap.
	DirectoryUserID string
	// Changes, when set, is told of a change this admission makes to a holder's roles, in its transaction.
	Changes RoleChange
	// Rules are roles.yaml's grant_only and exclusive (spec 2026-12-09 §6.9): a person whose Roles conflict
	// (acl.RoleSet.Conflicted) is refused with acl.ErrRoleConflict. A new person is not created; a holder's Roles are
	// recorded, when Record is set, and the change told, as for one in no role group.
	Rules acl.RoleSet
}

// RoleChange is told, inside the transaction that makes it, of a change a sign-in makes to a holder's roles: from the
// set held before to the set the source gives now (each sorted), at the sign-in's time; its error rolls the sign-in
// back. It is set only with tenantkit.yaml's directory, to directory.SignIn, which ends the person's sessions and records
// the delayed cleanup of each lost role (spec 2026-12-09 decision 20, §6.8); identity cannot import directory.
type RoleChange func(ctx context.Context, tx *sql.Tx, userID string, from, to []string, at time.Time) error

// Admitted is the user an Admission let in.
type Admitted struct {
	ID, Username string
	// Created is set when this call created the user.
	Created bool
}

// Admit lets in the enabled holder of the identity, or creates one under ProvisionAccounts, given a role. Refusals write
// nothing but a holder's cleared or conflicting roles: ErrNoRole and acl.ErrRoleConflict (each with the holder's id),
// ErrDisabled, ErrNotLinked, ErrLinkRequired.
// A change to a holder's roles, cleared or recorded, is told to a.Changes in the same transaction. The first admitted
// Record sign-in of a CreateExternal user runs the user-created hook there too, with a.Roles (kit v1.5.2).
func Admit(ctx context.Context, db *store.DB, a Admission) (Admitted, error) {
	res := a.Result
	if _, err := checkAdmission(a); err != nil {
		return Admitted{}, err
	}
	var out Admitted
	var disabled bool
	// Outside the transaction only a found holder is final: the reads are not one snapshot.
	err := db.Reader().QueryRowContext(ctx, `SELECT u.id, u.username, u.disabled FROM identities i JOIN users u ON u.id = i.user_id
		WHERE i.issuer = $1 AND i.subject = $2`, res.Issuer, res.Subject).Scan(&out.ID, &out.Username, &disabled)
	switch {
	case err == nil && disabled:
		return Admitted{}, ErrDisabled
	case err == nil && !a.Record && len(a.Roles) > 0:
		conflict, err := a.Rules.Conflicted(ctx, db.Reader(), out.ID, a.Roles)
		switch {
		case err != nil:
			return Admitted{}, err
		case conflict:
			return out, acl.ErrRoleConflict
		}
		return out, nil
	case err != nil && !errors.Is(err, sql.ErrNoRows):
		return Admitted{}, fmt.Errorf("identity: read identities: %w", err)
	}
	var noRole, conflict bool
	err = writeTx(ctx, db, func(tx *sql.Tx) error {
		var err error
		out, err = AdmitTx(ctx, tx, a)
		// The holder's cleared roles are committed, then the person refused.
		if errors.Is(err, ErrNoRole) {
			noRole = true
			return nil
		}
		// So are a conflicted holder's roles (an id comes only with roles recorded in tx).
		if errors.Is(err, acl.ErrRoleConflict) && out.ID != "" {
			conflict = true
			return nil
		}
		return err
	})
	// Losing a race to a concurrent first use: the winner's committed user is the answer.
	if errors.Is(err, ErrLinkRequired) || errors.Is(err, ErrIdentityTaken) {
		if again, aerr := Admit(ctx, db, Admission{Result: res, Roles: a.Roles, Accounts: ExistingAccounts, Record: a.Record,
			DirectoryUserID: a.DirectoryUserID, Changes: a.Changes, Rules: a.Rules}); aerr == nil ||
			errors.Is(aerr, ErrDisabled) || errors.Is(aerr, acl.ErrRoleConflict) {
			return again, aerr
		}
	}
	if err == nil && noRole {
		return out, ErrNoRole
	}
	if err == nil && conflict {
		return out, acl.ErrRoleConflict
	}
	if err != nil {
		return Admitted{}, err
	}
	return out, nil
}

// AdmitTx is Admit's decision made inside the caller's tx, so that one transaction can also, say, spend an invitation
// and start the person's session (Manager.CreateTx). Its refusals are Admit's, and ErrNoRole comes with the holder's id
// and username after their roles are cleared in tx: they stay cleared only if the caller commits; acl.ErrRoleConflict
// likewise, after a conflicted holder's roles are recorded (Admission.Rules). It does not retry a
// lost race to a concurrent first use: ErrLinkRequired or ErrIdentityTaken then leaves tx unusable on PostgreSQL, and
// the caller retries in a new transaction.
func AdmitTx(ctx context.Context, tx *sql.Tx, a Admission) (Admitted, error) {
	res := a.Result
	accounts, err := checkAdmission(a)
	if err != nil {
		return Admitted{}, err
	}
	var out Admitted
	var disabled bool
	err = tx.QueryRowContext(ctx, `SELECT u.id, u.username, u.disabled FROM identities i JOIN users u ON u.id = i.user_id
		WHERE i.issuer = $1 AND i.subject = $2`, res.Issuer, res.Subject).Scan(&out.ID, &out.Username, &disabled)
	switch {
	case err == nil && disabled:
		return Admitted{}, ErrDisabled
	case err == nil:
	case !errors.Is(err, sql.ErrNoRows):
		return Admitted{}, fmt.Errorf("identity: read identities: %w", err)
	case accounts != ProvisionAccounts:
		return Admitted{}, ErrNotLinked
	case len(a.Roles) == 0:
		return Admitted{}, ErrNoRole
	case errors.Is(a.Rules.CheckRoles(a.Roles), acl.ErrRoleConflict):
		// A new person whose roles conflict is not created (spec 2026-12-09 §6.9); a new user holds no grant.
		return Admitted{}, acl.ErrRoleConflict
	default:
		if out.ID, err = createExternal(ctx, tx, res.Username, res.Issuer, res.Subject); err != nil {
			return Admitted{}, err
		}
		out.Username, out.Created = FoldUsername(res.Username), true
	}
	now := time.Now()
	// A holder in no role group keeps no stale roles: they are cleared, then the person refused.
	if len(a.Roles) == 0 {
		if err := setRoles(ctx, tx, out.ID, nil, a.Changes, now); err != nil {
			return Admitted{}, err
		}
		return Admitted{ID: out.ID, Username: out.Username}, ErrNoRole
	}
	// A holder whose roles conflict is refused (spec 2026-12-09 §6.9). With Record, the roles are recorded as their
	// source gives them, so the change ends their sessions, and acl.ErrRoleConflict comes with the holder's id: they stay
	// recorded only if the caller commits. Without Record nothing is written.
	conflict, err := a.Rules.Conflicted(ctx, tx, out.ID, a.Roles)
	switch {
	case err != nil:
		return Admitted{}, err
	case conflict && !a.Record:
		return Admitted{}, acl.ErrRoleConflict
	case conflict:
		if err := setRoles(ctx, tx, out.ID, a.Roles, a.Changes, now); err != nil {
			return Admitted{}, err
		}
		return Admitted{ID: out.ID, Username: out.Username}, acl.ErrRoleConflict
	}
	if !a.Record && !out.Created {
		return out, nil
	}
	if a.Record {
		if err := RecordSignIn(ctx, tx, out.ID, res.Issuer, res.Subject, a.DirectoryUserID, now); err != nil {
			return Admitted{}, err
		}
	}
	if err := setRoles(ctx, tx, out.ID, a.Roles, a.Changes, now); err != nil {
		return Admitted{}, err
	}
	if out.Created {
		if err := userCreatedTx(ctx, tx, out.ID, out.Username, a.Roles); err != nil {
			return Admitted{}, err
		}
	} else if a.Record {
		if err := pendingUserCreatedTx(ctx, tx, out.ID, out.Username, a.Roles); err != nil {
			return Admitted{}, err
		}
	}
	return out, nil
}

// checkAdmission refuses an admission with no external issuer or subject, or with an unknown accounts setting.
func checkAdmission(a Admission) (ExternalAccounts, error) {
	if a.Issuer == "" || a.Subject == "" || a.Issuer == LocalIssuer {
		return "", errors.New("identity: admission needs an external issuer and a subject")
	}
	return ParseExternalAccounts(string(a.Accounts))
}

// RecordSignIn records, inside tx, a sign-in through a directory source: the LLDAP user id directoryUserID on the
// identity (issuer, subject), when given, and at as the user's last sign-in (spec 2026-12-09 decision 20, §6.8).
func RecordSignIn(ctx context.Context, tx *sql.Tx, userID, issuer, subject, directoryUserID string, at time.Time) error {
	if directoryUserID != "" {
		if _, err := tx.ExecContext(ctx, `UPDATE identities SET directory_user_id = $1 WHERE user_id = $2 AND issuer = $3 AND subject = $4`,
			directoryUserID, userID, issuer, subject); err != nil {
			return fmt.Errorf("identity: record the directory user id: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE users SET signed_in_at = $1 WHERE id = $2`, at.Unix(), userID); err != nil {
		return fmt.Errorf("identity: record the sign-in: %w", err)
	}
	return nil
}

// setRoles makes roles userID's directory roles inside tx and, when change is set and the set differs from the one held
// before, tells change.
func setRoles(ctx context.Context, tx *sql.Tx, userID string, roles []string, change RoleChange, at time.Time) error {
	var from []string
	if change != nil {
		var err error
		if from, err = acl.UserRolesTx(ctx, tx, userID); err != nil {
			return err
		}
	}
	if err := acl.SetDirectoryRoles(ctx, tx, userID, roles); err != nil {
		return err
	}
	if change == nil {
		return nil
	}
	// Sorted here, whatever order the database's collation reads them in.
	slices.Sort(from)
	to := slices.Compact(slices.Sorted(slices.Values(roles)))
	if slices.Equal(from, to) {
		return nil
	}
	return change(ctx, tx, userID, from, to, at)
}

// Withdraw clears the directory roles of the user holding res's identity and returns that user's id. With no such
// user, or one holding none, it returns "" and only reads: no write transaction is opened for a stranger.
func Withdraw(ctx context.Context, db *store.DB, res Result) (userID string, err error) {
	return WithdrawWith(ctx, db, res, nil)
}

// WithdrawWith is Withdraw telling change, when set, of the roles cleared, in the transaction that clears them.
func WithdrawWith(ctx context.Context, db *store.DB, res Result, change RoleChange) (userID string, err error) {
	err = db.Reader().QueryRowContext(ctx, `SELECT i.user_id FROM identities i WHERE i.issuer = $1 AND i.subject = $2
		AND EXISTS (SELECT 1 FROM directory_roles d WHERE d.user_id = i.user_id)`, res.Issuer, res.Subject).Scan(&userID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return "", nil
	case err != nil:
		return "", fmt.Errorf("identity: read identities: %w", err)
	}
	return userID, writeTx(ctx, db, func(tx *sql.Tx) error { return setRoles(ctx, tx, userID, nil, change, time.Now()) })
}

// CreateExternal adds a user whose only identity is (issuer, subject); it holds no password or role. The tenant's
// user-created hook does not run here: the user is marked to run it at their first sign-in through the issuer, with the
// roles their groups give then (kit v1.5.2).
func CreateExternal(ctx context.Context, db *store.DB, username, issuer, subject string) (id string, err error) {
	if issuer == "" || subject == "" {
		return "", errors.New("identity: an external identity needs an issuer and a subject")
	}
	if issuer == LocalIssuer {
		return "", ErrLocalIssuer
	}
	err = writeTx(ctx, db, func(tx *sql.Tx) error {
		if err := identityFree(ctx, tx, issuer, subject); err != nil {
			return err
		}
		if id, err = createExternal(ctx, tx, username, issuer, subject); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE users SET created_hook_pending = TRUE WHERE id = $1`, id); err != nil {
			return fmt.Errorf("identity: mark the user-created hook pending: %w", err)
		}
		return nil
	})
	return id, err
}

// Link gives the user userID the identity (issuer, subject) inside tx. From then on the user's roles come
// from that source's groups, never from assignments.
func Link(ctx context.Context, tx *sql.Tx, userID, issuer, subject string) error {
	if issuer == "" || subject == "" {
		return errors.New("identity: an external identity needs an issuer and a subject")
	}
	if issuer == LocalIssuer {
		return ErrLocalIssuer
	}
	var ok bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE id = $1)`, userID).Scan(&ok); err != nil {
		return fmt.Errorf("identity: read users: %w", err)
	}
	if !ok {
		return ErrNoUser
	}
	if err := identityFree(ctx, tx, issuer, subject); err != nil {
		return err
	}
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM identities WHERE user_id = $1 AND issuer = $2)`,
		userID, issuer).Scan(&ok); err != nil {
		return fmt.Errorf("identity: read identities: %w", err)
	}
	if ok {
		return ErrAlreadyLinked
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO identities (user_id, issuer, subject) VALUES ($1, $2, $3)`, userID, issuer, subject); err != nil {
		if store.IsUniqueViolation(err) {
			return ErrIdentityTaken
		}
		return fmt.Errorf("identity: link: %w", err)
	}
	return Touch(ctx, tx, userID, time.Now())
}

// Touch records at as the user's last change (users.updated_at, Unix seconds) inside tx. Every change to a user's
// record calls it, or sets updated_at in its own statement: creation, disabling or enabling, a password set, an identity
// linked, unlinked or relinked. A sign-in and a directory check do not.
func Touch(ctx context.Context, tx *sql.Tx, userID string, at time.Time) error {
	if _, err := tx.ExecContext(ctx, `UPDATE users SET updated_at = $1 WHERE id = $2`, at.Unix(), userID); err != nil {
		return fmt.Errorf("identity: record the user's change: %w", err)
	}
	return nil
}

func identityFree(ctx context.Context, tx *sql.Tx, issuer, subject string) error {
	var taken bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM identities WHERE issuer = $1 AND subject = $2)`,
		issuer, subject).Scan(&taken); err != nil {
		return fmt.Errorf("identity: read identities: %w", err)
	}
	if taken {
		return ErrIdentityTaken
	}
	return nil
}

func createExternal(ctx context.Context, tx *sql.Tx, username, issuer, subject string) (string, error) {
	if username == "" {
		return "", ErrNoUsername
	}
	id, err := createUser(ctx, tx, username)
	if errors.Is(err, ErrUsernameTaken) {
		return "", ErrLinkRequired
	}
	if err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO identities (user_id, issuer, subject) VALUES ($1, $2, $3)`, id, issuer, subject); err != nil {
		if store.IsUniqueViolation(err) {
			return "", ErrIdentityTaken
		}
		return "", fmt.Errorf("identity: create identity: %w", err)
	}
	return id, nil
}

// ErrUsernameTaken refuses to create a user whose username, ignoring ASCII case, another user holds.
var ErrUsernameTaken = errors.New("identity: the username is taken")

// CreateUserTx adds, inside tx, a user named username, folded, holding no identity, password or session, and assigns
// them roles, which acl.UserRoles reads until an external identity is linked (OQ-7). It returns the new user's id. An
// unknown role is acl.ErrUnknownRole, a username that does not match UsernamePattern once folded is ErrUsernameFormat,
// and a username in use is ErrUsernameTaken; the caller rolls tx back on any error. roles.yaml's grant_only and exclusive
// are the caller's to apply first, with acl.RoleSet.CheckRoles, as useradmin's CreateUser does (spec 2026-12-09 §6.9).
// Last, it runs the tenant's user-created hook (SetUserCreatedHook) in tx, whose error it returns.
func CreateUserTx(ctx context.Context, tx *sql.Tx, username string, roles ...string) (string, error) {
	id, err := createUser(ctx, tx, username)
	if err != nil {
		return "", err
	}
	for _, role := range roles {
		res, err := tx.ExecContext(ctx, `INSERT INTO assignments (user_id, role) SELECT $1, name FROM roles WHERE name = $2
			ON CONFLICT DO NOTHING`, id, role)
		if err != nil {
			return "", fmt.Errorf("identity: assign role: %w", err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return "", fmt.Errorf("identity: assign role: %w", err)
		}
		if n > 0 {
			continue
		}
		var known bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM roles WHERE name = $1)`, role).Scan(&known); err != nil {
			return "", fmt.Errorf("identity: read roles: %w", err)
		}
		if !known {
			return "", fmt.Errorf("%w %q", acl.ErrUnknownRole, role)
		}
	}
	if err := userCreatedTx(ctx, tx, id, username, roles); err != nil {
		return "", err
	}
	return id, nil
}

// createUser adds the users row for username, folded, inside tx.
func createUser(ctx context.Context, tx *sql.Tx, username string) (string, error) {
	// Any non-ASCII byte is refused before the case change: Unicode case folding maps distinct names to one.
	for i := range len(username) {
		if username[i] >= utf8.RuneSelf {
			return "", ErrUsernameFormat
		}
	}
	username = FoldUsername(username)
	if !UsernamePattern.MatchString(username) {
		return "", ErrUsernameFormat
	}
	var taken bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE username = $1)`, username).Scan(&taken); err != nil {
		return "", fmt.Errorf("identity: read users: %w", err)
	}
	if taken {
		return "", ErrUsernameTaken
	}
	id, err := NewUserID()
	if err != nil {
		return "", err
	}
	// A concurrent transaction can take the username after the check: the constraint refuses.
	now := time.Now().Unix()
	if _, err := tx.ExecContext(ctx, `INSERT INTO users (id, username, created_at, updated_at) VALUES ($1, $2, $3, $3)`, id, username, now); err != nil {
		if store.IsUniqueViolation(err) {
			return "", ErrUsernameTaken
		}
		return "", fmt.Errorf("identity: create user: %w", err)
	}
	return id, nil
}

// writeTx runs change in one write transaction.
func writeTx(ctx context.Context, db *store.DB, change func(*sql.Tx) error) (err error) {
	tx, err := db.Writer().BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("identity: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	if err = change(tx); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("identity: %w", err)
	}
	return nil
}

// FoldUsername is the form a username is stored and looked up in: A to Z lowered, every other byte kept.
// Usernames are ASCII; this never depends on a database collation.
func FoldUsername(s string) string {
	b := []byte(s)
	for i, c := range b {
		if 'A' <= c && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

// Package session holds sign-in sessions and personal access tokens as SHA-256 hashes of random tokens.
package session

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"time"

	"github.com/davcs86/homelab-tenant-kit/go/acl"
	"github.com/davcs86/homelab-tenant-kit/go/principal"
	"github.com/davcs86/homelab-tenant-kit/go/rpc"
	"github.com/davcs86/homelab-tenant-kit/go/store"
)

const tokenBytes = 32

var (
	// ErrInvalid is the one answer to an unknown, expired or malformed token, or a disabled user's.
	ErrInvalid         = errors.New("session: invalid or expired token")
	errNoInternalToken = errors.New("session: a session token needs the internal token")
	// ErrNoSession is the one answer to an unknown session id and to another user's.
	ErrNoSession = errors.New("session: no such session")
	// ErrDeviceLabel refuses a device label that does not match DeviceLabelPattern.
	ErrDeviceLabel = errors.New("session: a device label is 1 to 48 letters, digits and spaces")
)

// DeviceLabelPattern is a session's device label: a coarse name for the browser, such as "Firefox on Linux"
// (happybabytracker's constants.go:38), never the user agent's own text.
const DeviceLabelPattern = `^[A-Za-z0-9 ]{1,48}$`

var deviceLabel = regexp.MustCompile(DeviceLabelPattern)

// Policy is how long a session lasts (tenantkit.yaml's sessions, spec 2026-12-09 §6.8). A fixed session ends TTL after
// its creation. A sliding one's expiry moves to now + TTL on a use once expires − now < TTL − TouchInterval, so it is
// touched, and its last use recorded, at most once per TouchInterval.
type Policy struct {
	TTL           time.Duration
	Sliding       bool
	TouchInterval time.Duration
}

// problem describes what is wrong with p, or returns "".
func (p Policy) problem() string {
	switch {
	case p.TTL <= 0 || p.TTL%time.Second != 0:
		return fmt.Sprintf("the lifetime %v must be positive whole seconds", p.TTL)
	case p.Sliding && (p.TouchInterval <= 0 || p.TouchInterval%time.Second != 0):
		return fmt.Sprintf("the touch interval %v must be positive whole seconds", p.TouchInterval)
	case p.Sliding && p.TouchInterval >= p.TTL:
		return fmt.Sprintf("the touch interval %v must be shorter than the lifetime %v", p.TouchInterval, p.TTL)
	}
	return ""
}

// shorter orders policies for a user holding several: the shorter lifetime, then a fixed one, then the shorter touch.
func (p Policy) shorter(q Policy) bool {
	switch {
	case p.TTL != q.TTL:
		return p.TTL < q.TTL
	case p.Sliding != q.Sliding:
		return !p.Sliding
	}
	return p.TouchInterval < q.TouchInterval
}

// Meta is what a session records beside its user and source.
type Meta struct {
	// DeviceLabel matches DeviceLabelPattern, or is empty when the UI server sent none.
	DeviceLabel string
}

// Info describes one of a user's sessions; it never carries the token. DeviceLabel is empty when none was recorded.
type Info struct {
	ID          string
	DeviceLabel string
	CreatedAt   time.Time
	LastSeenAt  time.Time
	ExpiresAt   time.Time
}

// newToken returns a random token and the hash that is stored in its place.
func newToken() (token, hash string, err error) {
	var b [tokenBytes]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", "", err
	}
	token = base64.RawURLEncoding.EncodeToString(b[:])
	return token, hashOf(token), nil
}

func decode(token string) ([]byte, error) { return base64.RawURLEncoding.DecodeString(token) }

// TokenHash is the stored form of a session or access token.
func TokenHash(token string) string { return hashOf(token) }

func hashOf(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// wellFormed rejects anything that newToken could not have produced before it reaches the database.
// The length check matters: the decoder skips CR and LF.
func wellFormed(token string) bool {
	if len(token) != base64.RawURLEncoding.EncodedLen(tokenBytes) {
		return false
	}
	b, err := decode(token)
	return err == nil && len(b) == tokenBytes
}

// Manager creates and resolves sessions. As an rpc.Authenticator it reads SessionHeader, and only on
// a request that also carries the internal token: sessions reach the API through the UI server only.
type Manager struct {
	db       *store.DB
	internal *rpc.InternalToken
	// def is the policy of a user none of whose roles roles names, and of a user with no role.
	def   Policy
	roles map[string]Policy
	// policies is set by WithPolicies, whose policies NewManager checks.
	policies bool
	now      func() time.Time
	check    RoleCheck
	log      *slog.Logger
	// touch moves a sliding session's expiry and records its use; tests replace it.
	touch func(ctx context.Context, hash string, now, expires int64) error
}

// RoleCheck re-checks, on a session's use, the roles of a user with a directory identity, given their last sign-in
// (zero when none is recorded); an error refuses the session.
type RoleCheck func(ctx context.Context, userID string, signedInAt time.Time) error

// Option configures NewManager.
type Option func(*Manager)

// WithRoleCheck has every use of a directory user's session run check before the roles are read (tenantkit.yaml's
// directory, spec 2026-12-09 §6.8).
func WithRoleCheck(check RoleCheck) Option { return func(m *Manager) { m.check = check } }

// WithPolicies replaces the manager's ttl, fixed, with def, and gives each role named in roles its own policy: a
// session lasts the shortest of its user's roles' policies, a role roles does not name taking def (tenantkit.yaml's
// sessions, spec 2026-12-09 §6.8 :466-468). The roles are read when the session is created and on each use.
func WithPolicies(def Policy, roles map[string]Policy) Option {
	return func(m *Manager) { m.def, m.roles, m.policies = def, roles, true }
}

// WithLogger has the manager log the cause of a failed touch, which leaves the session on its old expiry.
func WithLogger(log *slog.Logger) Option {
	return func(m *Manager) {
		if log != nil {
			m.log = log
		}
	}
}

var _ rpc.Authenticator = (*Manager)(nil)

// NewManager returns a manager whose sessions last ttl, fixed, unless WithPolicies says otherwise.
func NewManager(db *store.DB, internal *rpc.InternalToken, ttl time.Duration, opts ...Option) (*Manager, error) {
	if db == nil || internal == nil {
		return nil, errors.New("session: a manager needs a database and the internal token")
	}
	if ttl <= 0 {
		return nil, errors.New("session: the session lifetime must be positive")
	}
	m := &Manager{db: db, internal: internal, def: Policy{TTL: ttl}, now: time.Now, log: slog.New(slog.DiscardHandler)}
	m.touch = m.touchSession
	for _, o := range opts {
		o(m)
	}
	if !m.policies {
		return m, nil
	}
	if p := m.def.problem(); p != "" {
		return nil, errors.New("session: the default policy: " + p)
	}
	for role, policy := range m.roles {
		if p := policy.problem(); p != "" {
			return nil, fmt.Errorf("session: role %s's policy: %s", role, p)
		}
	}
	return m, nil
}

// policyFor is the policy of a user holding roles: the shortest of theirs, def standing for a role roles does not name.
func (m *Manager) policyFor(roles []string) Policy {
	if len(m.roles) == 0 || len(roles) == 0 {
		return m.def
	}
	var out Policy
	for i, r := range roles {
		p, ok := m.roles[r]
		if !ok {
			p = m.def
		}
		if i == 0 || p.shorter(out) {
			out = p
		}
	}
	return out
}

// Create starts a session for an enabled user and returns its token, which is not stored, and when it
// expires. source names the identity source that signed the user in.
func (m *Manager) Create(ctx context.Context, userID, source string) (string, time.Time, error) {
	return m.CreateWith(ctx, userID, source, Meta{})
}

// CreateWith is Create recording meta with the session.
func (m *Manager) CreateWith(ctx context.Context, userID, source string, meta Meta) (token string, expires time.Time, err error) {
	tx, err := m.db.Writer().BeginTx(ctx, nil)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("session: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	if token, expires, err = m.CreateTx(ctx, tx, userID, source, meta); err != nil {
		return "", time.Time{}, err
	}
	if err = tx.Commit(); err != nil {
		return "", time.Time{}, fmt.Errorf("session: %w", err)
	}
	return token, expires, nil
}

// CreateTx is CreateWith inside the caller's tx: the session exists only if the caller commits, and its lifetime
// follows the user's roles as tx reads them, so a user created or admitted earlier in tx gets their roles' policy. An
// SSO invitation spends its token, admits the person and starts their session in one transaction this way.
func (m *Manager) CreateTx(ctx context.Context, tx *sql.Tx, userID, source string, meta Meta) (string, time.Time, error) {
	if meta.DeviceLabel != "" && !deviceLabel.MatchString(meta.DeviceLabel) {
		return "", time.Time{}, ErrDeviceLabel
	}
	policy := m.def
	if len(m.roles) > 0 {
		roles, err := acl.UserRolesTx(ctx, tx, userID)
		if err != nil {
			return "", time.Time{}, err
		}
		policy = m.policyFor(roles)
	}
	token, hash, err := newToken()
	if err != nil {
		return "", time.Time{}, err
	}
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", time.Time{}, err
	}
	now := m.now()
	expires := time.Unix(now.Add(policy.TTL).Unix(), 0)
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= $1`, now.Unix()); err != nil {
		return "", time.Time{}, fmt.Errorf("session: purge expired: %w", err)
	}
	// The user row is held until the insert commits: a concurrent disable then revokes this session too.
	res, err := tx.ExecContext(ctx, `INSERT INTO sessions (token_hash, id, user_id, source, device_label, created_at, last_seen_at, expires_at)
		SELECT $1, $2, id, $3, $4, $5, $5, $6 FROM users WHERE id = $7 AND disabled = FALSE`+m.db.ForShare(),
		hash, hex.EncodeToString(raw[:]), source, sql.NullString{String: meta.DeviceLabel, Valid: meta.DeviceLabel != ""},
		now.Unix(), expires.Unix(), userID)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("session: create: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return "", time.Time{}, errors.New("session: no enabled user with that id")
	}
	return token, expires, nil
}

// Resolve returns the user principal of a live session, with roles read now.
func (m *Manager) Resolve(ctx context.Context, token string) (principal.Principal, error) {
	if !wellFormed(token) {
		return principal.Principal{}, ErrInvalid
	}
	var p principal.Principal
	var id string
	var expires int64
	var disabled, directory bool
	var signedIn sql.NullInt64
	hash := hashOf(token)
	err := m.db.Reader().QueryRowContext(ctx, `SELECT u.id, u.username, u.disabled, s.id, s.expires_at, u.signed_in_at,
		EXISTS (SELECT 1 FROM identities i WHERE i.user_id = u.id AND i.issuer <> 'local')
		FROM sessions s JOIN users u ON u.id = s.user_id WHERE s.token_hash = $1`, hash).
		Scan(&p.UserID, &p.Username, &disabled, &id, &expires, &signedIn, &directory)
	if errors.Is(err, sql.ErrNoRows) {
		return principal.Principal{}, ErrInvalid
	}
	if err != nil {
		return principal.Principal{}, fmt.Errorf("session: read: %w", err)
	}
	now := m.now().Unix()
	if disabled || now >= expires {
		return principal.Principal{}, ErrInvalid
	}
	if m.check != nil && directory {
		var at time.Time
		if signedIn.Valid {
			at = time.Unix(signedIn.Int64, 0)
		}
		if err := m.check(ctx, p.UserID, at); err != nil {
			return principal.Principal{}, err
		}
	}
	if p.Roles, err = acl.UserRoles(ctx, m.db, p.UserID); err != nil {
		return principal.Principal{}, err
	}
	policy := m.policyFor(p.Roles)
	// happybabytracker's rule (middleware.go:159): at most one touch per interval.
	if policy.Sliding && expires-now < int64((policy.TTL-policy.TouchInterval)/time.Second) {
		moved := now + int64(policy.TTL/time.Second)
		if err := m.touch(ctx, hash, now, moved); err != nil {
			// The session stays valid on its old expiry.
			m.log.WarnContext(ctx, "session: touch failed", slog.String("error", store.ErrorClass(err)))
		} else {
			expires = moved
		}
	}
	p.Kind, p.Session = principal.User, true
	p.SessionID, p.SessionExpires, p.SessionSliding = id, time.Unix(expires, 0), policy.Sliding
	return p, nil
}

// touchSession moves a live session's expiry and records its use.
func (m *Manager) touchSession(ctx context.Context, hash string, now, expires int64) error {
	_, err := m.db.Writer().ExecContext(ctx, `UPDATE sessions SET expires_at = $1, last_seen_at = $2
		WHERE token_hash = $3 AND expires_at > $2`, expires, now, hash)
	return err
}

// List returns the user's live sessions, newest first.
func (m *Manager) List(ctx context.Context, userID string) ([]Info, error) {
	rows, err := m.db.Reader().QueryContext(ctx, `SELECT id, coalesce(device_label, ''), created_at, last_seen_at, expires_at
		FROM sessions WHERE user_id = $1 AND expires_at > $2 ORDER BY created_at DESC, id DESC`, userID, m.now().Unix())
	if err != nil {
		return nil, fmt.Errorf("session: list: %w", err)
	}
	defer rows.Close()
	var out []Info
	for rows.Next() {
		var in Info
		var created, seen, expires int64
		if err := rows.Scan(&in.ID, &in.DeviceLabel, &created, &seen, &expires); err != nil {
			return nil, fmt.Errorf("session: list: %w", err)
		}
		in.CreatedAt, in.LastSeenAt, in.ExpiresAt = time.Unix(created, 0), time.Unix(seen, 0), time.Unix(expires, 0)
		out = append(out, in)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("session: list: %w", err)
	}
	return out, nil
}

// RevokeOwn ends the user's session with id; any other id, including another user's, is ErrNoSession.
func (m *Manager) RevokeOwn(ctx context.Context, userID, id string) error {
	res, err := m.db.Writer().ExecContext(ctx, `DELETE FROM sessions WHERE id = $1 AND user_id = $2`, id, userID)
	if err != nil {
		return fmt.Errorf("session: revoke: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return fmt.Errorf("session: revoke: %w", err)
	} else if n == 0 {
		return ErrNoSession
	}
	return nil
}

// Revoke ends the session token belongs to; an unknown token is not an error.
func (m *Manager) Revoke(ctx context.Context, token string) error {
	if _, err := m.db.Writer().ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = $1`, hashOf(token)); err != nil {
		return fmt.Errorf("session: revoke: %w", err)
	}
	return nil
}

// Authenticate resolves SessionHeader. ok is false without that header; with it, the request must
// also carry the internal token, and the session must resolve.
func (m *Manager) Authenticate(ctx context.Context, h http.Header) (principal.Principal, bool, error) {
	v := h.Values(rpc.SessionHeader)
	switch {
	case len(v) == 0:
		return principal.Principal{}, false, nil
	case len(v) > 1:
		return principal.Principal{}, false, ErrInvalid
	case !m.internal.Valid(h):
		return principal.Principal{}, false, errNoInternalToken
	}
	p, err := m.Resolve(ctx, v[0])
	if err != nil {
		return principal.Principal{}, false, err
	}
	return p, true, nil
}

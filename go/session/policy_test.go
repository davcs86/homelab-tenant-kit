package session

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/davcs86/homelab-tenant-kit/go/acl"
	"github.com/davcs86/homelab-tenant-kit/go/identity"
	"github.com/davcs86/homelab-tenant-kit/go/identity/local"
	"github.com/davcs86/homelab-tenant-kit/go/rpc"
)

// withPolicies replaces f.m with a manager on f's database and clock configured by opts.
func (f *fixture) withPolicies(t *testing.T, opts ...Option) {
	t.Helper()
	internal, err := rpc.InternalTokenAuthenticator(internalToken)
	if err != nil {
		t.Fatal(err)
	}
	m, err := NewManager(f.db, internal, 12*time.Hour, opts...)
	if err != nil {
		t.Fatal(err)
	}
	m.now = func() time.Time { return f.now }
	f.m = m
}

// stored reads the session's expiry and last use as Unix seconds.
func (f *fixture) stored(t *testing.T, token string) (expires, lastSeen int64) {
	t.Helper()
	if err := f.db.Reader().QueryRow(`SELECT expires_at, last_seen_at FROM sessions WHERE token_hash = $1`, hashOf(token)).
		Scan(&expires, &lastSeen); err != nil {
		t.Fatal(err)
	}
	return expires, lastSeen
}

var (
	fixed12h   = Policy{TTL: 12 * time.Hour, TouchInterval: time.Hour}
	sliding30d = Policy{TTL: 720 * time.Hour, Sliding: true, TouchInterval: time.Hour}
)

// TestSessionPolicyShortestRoleTTLWins: a session lasts its user's role's policy; a role sessions.roles does not name
// takes the default, a user with no role takes the default, and of several the shortest lifetime wins (spec 2026-12-09
// §6.8 :466-468).
func TestSessionPolicyShortestRoleTTLWins(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.withPolicies(t, WithPolicies(fixed12h, map[string]Policy{"reader": sliding30d}))
	_, expires, err := f.m.Create(ctx, f.uid, identity.LocalIssuer)
	if err != nil {
		t.Fatal(err)
	}
	if want := f.now.Add(720 * time.Hour); !expires.Equal(want) {
		t.Fatalf("reader: expires %v, want %v", expires, want)
	}
	ben, err := local.Create(ctx, f.db, "ben", strings.Repeat("q", 16))
	if err != nil {
		t.Fatal(err)
	}
	if _, expires, err = f.m.Create(ctx, ben, identity.LocalIssuer); err != nil || !expires.Equal(f.now.Add(12*time.Hour)) {
		t.Fatalf("no role: expires %v, %v; want the default's 12h", expires, err)
	}
	if err := acl.Assign(ctx, f.db, f.uid, "editor"); err != nil {
		t.Fatal(err)
	}
	if _, expires, err = f.m.Create(ctx, f.uid, identity.LocalIssuer); err != nil || !expires.Equal(f.now.Add(12*time.Hour)) {
		t.Fatalf("reader and an unnamed editor: expires %v, %v; want the default's 12h", expires, err)
	}
	f.withPolicies(t, WithPolicies(fixed12h, map[string]Policy{"reader": sliding30d, "editor": {TTL: 2 * time.Hour, TouchInterval: time.Hour}}))
	tok, expires, err := f.m.Create(ctx, f.uid, identity.LocalIssuer)
	if err != nil || !expires.Equal(f.now.Add(2*time.Hour)) {
		t.Fatalf("reader and editor: expires %v, %v; want editor's 2h", expires, err)
	}
	// The shortest is fixed: the session never slides, though reader's policy would.
	f.now = f.now.Add(90 * time.Minute)
	p, err := f.m.Resolve(ctx, tok)
	if err != nil || !p.SessionExpires.Equal(expires) || p.SessionSliding {
		t.Fatalf("resolve: %+v, %v; want the fixed 2h expiry", p, err)
	}
}

// TestSlidingSessionMovesAtMostOncePerTouchInterval: a sliding session's expiry moves to now + ttl when
// expires − now < ttl − touch_interval (happybabytracker's rule, middleware.go:159), recording the use; between touches
// it does not move, and an expired session is not revived.
func TestSlidingSessionMovesAtMostOncePerTouchInterval(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.withPolicies(t, WithPolicies(fixed12h, map[string]Policy{"reader": sliding30d}))
	created := f.now
	tok, expires, err := f.m.CreateWith(ctx, f.uid, identity.LocalIssuer, Meta{DeviceLabel: "Firefox on Linux"})
	if err != nil {
		t.Fatal(err)
	}
	f.now = created.Add(time.Hour)
	p, err := f.m.Resolve(ctx, tok)
	if err != nil {
		t.Fatal(err)
	}
	if e, seen := f.stored(t, tok); e != expires.Unix() || seen != created.Unix() || !p.SessionExpires.Equal(expires) || !p.SessionSliding {
		t.Fatalf("one touch interval in: expires %d, last seen %d, principal %+v; want no move", e, seen, p)
	}
	f.now = created.Add(time.Hour + time.Second)
	if p, err = f.m.Resolve(ctx, tok); err != nil {
		t.Fatal(err)
	}
	moved := f.now.Add(720 * time.Hour)
	if e, seen := f.stored(t, tok); e != moved.Unix() || seen != f.now.Unix() || !p.SessionExpires.Equal(moved) {
		t.Fatalf("past the touch interval: expires %d, last seen %d, principal expiry %v; want %d, %d", e, seen, p.SessionExpires, moved.Unix(), f.now.Unix())
	}
	touched := f.now
	for _, d := range []time.Duration{time.Second, 30 * time.Minute, time.Hour} {
		f.now = touched.Add(d)
		if p, err = f.m.Resolve(ctx, tok); err != nil {
			t.Fatal(err)
		}
		if e, seen := f.stored(t, tok); e != moved.Unix() || seen != touched.Unix() || !p.SessionExpires.Equal(moved) {
			t.Fatalf("%v after a touch: expires %d, last seen %d; want no move", d, e, seen)
		}
	}
	f.now = moved
	if _, err := f.m.Resolve(ctx, tok); !errors.Is(err, ErrInvalid) {
		t.Fatalf("at its expiry: %v, want ErrInvalid", err)
	}
	if e, _ := f.stored(t, tok); e != moved.Unix() {
		t.Fatalf("an expired session moved to %d", e)
	}
}

// TestFixedSessionNeverMoves: without a sliding policy, the default's included, use never moves the expiry or writes.
func TestFixedSessionNeverMoves(t *testing.T) {
	for name, opts := range map[string][]Option{
		"no policy":           nil,
		"fixed default":       {WithPolicies(fixed12h, nil)},
		"fixed role policy":   {WithPolicies(Policy{TTL: time.Hour, Sliding: true, TouchInterval: time.Minute}, map[string]Policy{"reader": fixed12h})},
		"sliding unused role": {WithPolicies(fixed12h, map[string]Policy{"editor": sliding30d})},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			ctx := context.Background()
			f.withPolicies(t, opts...)
			created := f.now
			tok, expires, err := f.m.Create(ctx, f.uid, identity.LocalIssuer)
			if err != nil {
				t.Fatal(err)
			}
			if !expires.Equal(created.Add(12 * time.Hour)) {
				t.Fatalf("expires %v, want 12h on", expires)
			}
			for _, d := range []time.Duration{time.Hour + time.Second, 6 * time.Hour, 12*time.Hour - time.Second} {
				f.now = created.Add(d)
				p, err := f.m.Resolve(ctx, tok)
				if err != nil {
					t.Fatal(err)
				}
				if e, seen := f.stored(t, tok); e != expires.Unix() || seen != created.Unix() || !p.SessionExpires.Equal(expires) || p.SessionSliding {
					t.Fatalf("%v on: expires %d, last seen %d, principal %+v; want no move", d, e, seen, p)
				}
			}
		})
	}
}

// TestFailedTouchKeepsTheOldExpiryAndIsLogged: a touch that fails leaves the session valid on its old expiry, and the
// kind of failure is logged, without the error's text or the token.
func TestFailedTouchKeepsTheOldExpiryAndIsLogged(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	var logs bytes.Buffer
	f.withPolicies(t, WithPolicies(sliding30d, nil), WithLogger(slog.New(slog.NewJSONHandler(&logs, nil))))
	tok, expires, err := f.m.Create(ctx, f.uid, identity.LocalIssuer)
	if err != nil {
		t.Fatal(err)
	}
	f.m.touch = func(context.Context, string, int64, int64) error { return errors.New("database is locked by ana") }
	f.now = f.now.Add(2 * time.Hour)
	p, err := f.m.Resolve(ctx, tok)
	if err != nil {
		t.Fatalf("a failed touch refused the session: %v", err)
	}
	if e, _ := f.stored(t, tok); e != expires.Unix() || !p.SessionExpires.Equal(expires) {
		t.Fatalf("expires %d, principal %v; want the old %v", e, p.SessionExpires, expires)
	}
	out := logs.String()
	if !strings.Contains(out, "session: touch failed") || !strings.Contains(out, `"error":"*errors.errorString"`) || strings.Contains(out, "ana") ||
		strings.Contains(out, tok) || strings.Contains(out, hashOf(tok)) {
		t.Fatalf("log %q: want the kind of failure, no text, token or hash", out)
	}
}

// TestSessionsListAndRevokeOwnOnly: a user lists their own live sessions, newest first, with their metadata, and
// revokes one by id; another user's id, or an unknown one, is ErrNoSession and ends nothing.
func TestSessionsListAndRevokeOwnOnly(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	ben, err := local.Create(ctx, f.db, "ben", strings.Repeat("q", 16))
	if err != nil {
		t.Fatal(err)
	}
	first, _, err := f.m.CreateWith(ctx, f.uid, identity.LocalIssuer, Meta{DeviceLabel: "Firefox on Linux"})
	if err != nil {
		t.Fatal(err)
	}
	firstAt := f.now
	f.now = f.now.Add(time.Minute)
	second, _, err := f.m.Create(ctx, f.uid, identity.LocalIssuer)
	if err != nil {
		t.Fatal(err)
	}
	bens, _, err := f.m.CreateWith(ctx, ben, identity.LocalIssuer, Meta{DeviceLabel: "Safari on iPhone"})
	if err != nil {
		t.Fatal(err)
	}
	list, err := f.m.List(ctx, f.uid)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[1].DeviceLabel != "Firefox on Linux" || list[0].DeviceLabel != "" ||
		!list[1].CreatedAt.Equal(firstAt) || !list[1].LastSeenAt.Equal(firstAt) || !list[1].ExpiresAt.Equal(firstAt.Add(time.Hour)) ||
		!list[0].CreatedAt.Equal(f.now) || list[0].ID == "" || list[0].ID == list[1].ID {
		t.Fatalf("ana's sessions %+v", list)
	}
	p, err := f.m.Resolve(ctx, second)
	if err != nil || p.SessionID != list[0].ID {
		t.Fatalf("the principal's session id %q, %v; want %q", p.SessionID, err, list[0].ID)
	}
	for _, s := range list {
		if strings.Contains(s.ID, second) || strings.Contains(s.ID, hashOf(second)) || strings.Contains(s.ID, hashOf(first)) {
			t.Fatalf("session id %q is part of a token or its hash", s.ID)
		}
	}
	benList, err := f.m.List(ctx, ben)
	if err != nil || len(benList) != 1 || benList[0].DeviceLabel != "Safari on iPhone" {
		t.Fatalf("ben's sessions %+v, %v", benList, err)
	}
	if err := f.m.RevokeOwn(ctx, ben, list[1].ID); !errors.Is(err, ErrNoSession) {
		t.Fatalf("ben revoking ana's session: %v, want ErrNoSession", err)
	}
	if err := f.m.RevokeOwn(ctx, f.uid, "0123456789abcdef0123456789abcdef"); !errors.Is(err, ErrNoSession) {
		t.Fatalf("an unknown id: %v, want ErrNoSession", err)
	}
	if _, err := f.m.Resolve(ctx, first); err != nil {
		t.Fatalf("a refused revoke ended the session: %v", err)
	}
	if err := f.m.RevokeOwn(ctx, f.uid, list[1].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.m.Resolve(ctx, first); !errors.Is(err, ErrInvalid) {
		t.Fatalf("a revoked session resolved: %v", err)
	}
	for _, tok := range []string{second, bens} {
		if _, err := f.m.Resolve(ctx, tok); err != nil {
			t.Fatalf("revoking one session ended another: %v", err)
		}
	}
	f.now = f.now.Add(time.Hour)
	if list, err := f.m.List(ctx, f.uid); err != nil || len(list) != 0 {
		t.Fatalf("expired sessions listed: %+v, %v", list, err)
	}
}

// TestDeviceLabelPattern: a device label matches ^[A-Za-z0-9 ]{1,48}$ (happybabytracker constants.go:38), or is empty.
func TestDeviceLabelPattern(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	for _, ok := range []string{"", "Chrome on Mac", strings.Repeat("a", 48)} {
		if _, _, err := f.m.CreateWith(ctx, f.uid, identity.LocalIssuer, Meta{DeviceLabel: ok}); err != nil {
			t.Errorf("label %q refused: %v", ok, err)
		}
	}
	for _, bad := range []string{strings.Repeat("a", 49), "Chrome/120", "line\nbreak", "Café"} {
		if _, _, err := f.m.CreateWith(ctx, f.uid, identity.LocalIssuer, Meta{DeviceLabel: bad}); !errors.Is(err, ErrDeviceLabel) {
			t.Errorf("label %q: %v, want ErrDeviceLabel", bad, err)
		}
	}
	var n int
	if err := f.db.Reader().QueryRow(`SELECT count(*) FROM sessions WHERE device_label IS NULL`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("an empty label is stored as NULL: %d rows, %v", n, err)
	}
}

// TestNewManagerRefusesBadPolicies: every policy's lifetime is positive, and a sliding one's touch interval is
// positive and shorter than its lifetime.
func TestNewManagerRefusesBadPolicies(t *testing.T) {
	f := newFixture(t)
	internal, _ := rpc.InternalTokenAuthenticator(internalToken)
	for name, p := range map[string]Policy{
		"zero ttl":           {},
		"negative ttl":       {TTL: -time.Hour},
		"sliding, no touch":  {TTL: time.Hour, Sliding: true},
		"touch equals ttl":   {TTL: time.Hour, Sliding: true, TouchInterval: time.Hour},
		"touch longer":       {TTL: time.Hour, Sliding: true, TouchInterval: 2 * time.Hour},
		"negative touch":     {TTL: time.Hour, Sliding: true, TouchInterval: -time.Minute},
		"fractional seconds": {TTL: time.Hour + time.Millisecond},
	} {
		if _, err := NewManager(f.db, internal, time.Hour, WithPolicies(p, nil)); err == nil {
			t.Errorf("default %s accepted", name)
		}
		if _, err := NewManager(f.db, internal, time.Hour, WithPolicies(fixed12h, map[string]Policy{"reader": p})); err == nil {
			t.Errorf("role %s accepted", name)
		}
	}
}

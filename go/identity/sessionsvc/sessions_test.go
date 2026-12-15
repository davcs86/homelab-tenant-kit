package sessionsvc

import (
	"context"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/davcs86/homelab-tenant-kit/go/acl"
	identityv1 "github.com/davcs86/homelab-tenant-kit/go/gen/tenantkit/identity/v1"
	"github.com/davcs86/homelab-tenant-kit/go/gen/tenantkit/identity/v1/identityv1connect"
	"github.com/davcs86/homelab-tenant-kit/go/identity/local"
	"github.com/davcs86/homelab-tenant-kit/go/internal/kittest"
	"github.com/davcs86/homelab-tenant-kit/go/rpc"
	"github.com/davcs86/homelab-tenant-kit/go/session"
)

// newPolicyEnv serves the session service, its manager configured by opts, for ana (reader, editor) and ben (reader).
func newPolicyEnv(t *testing.T, opts ...session.Option) (identityv1connect.SessionServiceClient, *env) {
	t.Helper()
	ctx := context.Background()
	db, roles := kittest.Open(t)
	internal, err := rpc.InternalTokenAuthenticator(internalToken)
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := session.NewManager(db, internal, time.Hour, opts...)
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewJSONHandler(io.Discard, nil))
	svc, err := New(db, local.NewSource(db), sessions, roles, AuthModeLocal, log)
	if err != nil {
		t.Fatal(err)
	}
	chain := rpc.NewHandler(maps.Clone(identityv1.Methods), []rpc.Authenticator{internal, sessions}, acl.NewAuthorizer(db, roles), rpc.WithLogger(log))
	mux := http.NewServeMux()
	mux.Handle(identityv1connect.NewSessionServiceHandler(svc, chain))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	e := &env{db: db, client: identityv1connect.NewSessionServiceClient(srv.Client(), srv.URL)}
	if e.ana, err = local.Create(ctx, db, "ana", anaPassword, "reader", "editor"); err != nil {
		t.Fatal(err)
	}
	if _, err := local.Create(ctx, db, "ben", benPassword, "reader"); err != nil {
		t.Fatal(err)
	}
	return e.client, e
}

func (e *env) signInFrom(t *testing.T, username, password, label string) *identityv1.SignInResponse {
	t.Helper()
	res, err := e.client.SignIn(context.Background(), internalReq(&identityv1.SignInRequest{
		Username: username, Password: password, ClientAddress: "192.0.2.1", DeviceLabel: label,
	}))
	if err != nil {
		t.Fatalf("sign in %s: %v", username, err)
	}
	return res.Msg
}

// TestWhoAmIReturnsTheSessionsExpiry: WhoAmI answers a session's expiry and whether it slides, so the UI server can
// re-set its cookie; a fixed session's never moves (Phase 6 Task A2).
func TestWhoAmIReturnsTheSessionsExpiry(t *testing.T) {
	client, e := newPolicyEnv(t)
	in := e.signInFrom(t, "ana", anaPassword, "")
	res, err := client.WhoAmI(context.Background(), userReq(in.GetSessionToken(), &identityv1.WhoAmIRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if got := res.Msg.GetExpiresAt(); got == nil || !got.AsTime().Equal(in.GetExpiresAt().AsTime()) || res.Msg.GetSliding() {
		t.Fatalf("WhoAmI expires_at %v, sliding %v; want the sign-in's %v, fixed", got, res.Msg.GetSliding(), in.GetExpiresAt().AsTime())
	}

	client, e = newPolicyEnv(t, session.WithPolicies(session.Policy{TTL: time.Hour, TouchInterval: time.Minute},
		map[string]session.Policy{"reader": {TTL: 720 * time.Hour, Sliding: true, TouchInterval: time.Hour}}))
	in = e.signInFrom(t, "ben", benPassword, "")
	if exp := in.GetExpiresAt().AsTime(); time.Until(exp) < 719*time.Hour {
		t.Fatalf("ben, a reader, signed in until %v, want reader's 720h", exp)
	}
	res, err = client.WhoAmI(context.Background(), userReq(in.GetSessionToken(), &identityv1.WhoAmIRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if !res.Msg.GetSliding() || !res.Msg.GetExpiresAt().AsTime().Equal(in.GetExpiresAt().AsTime()) {
		t.Fatalf("WhoAmI expires_at %v, sliding %v; want the sign-in's, sliding", res.Msg.GetExpiresAt().AsTime(), res.Msg.GetSliding())
	}
}

// TestListAndRevokeOwnSessions: ListSessions answers the caller's own live sessions with their device labels and
// which one is calling; RevokeSession ends one of them, and answers NotFound for another person's session exactly as
// for an unknown id.
func TestListAndRevokeOwnSessions(t *testing.T) {
	client, e := newPolicyEnv(t)
	ctx := context.Background()
	laptop := e.signInFrom(t, "ana", anaPassword, "Firefox on Linux").GetSessionToken()
	phone := e.signInFrom(t, "ana", anaPassword, "Safari on iPhone").GetSessionToken()
	bens := e.signInFrom(t, "ben", benPassword, "Chrome on Android").GetSessionToken()

	list, err := client.ListSessions(ctx, userReq(phone, &identityv1.ListSessionsRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	labels := map[string]*identityv1.SessionInfo{}
	for _, s := range list.Msg.GetSessions() {
		labels[s.GetDeviceLabel()] = s
		if s.GetId() == "" || s.GetCreatedAt() == nil || s.GetLastSeenAt() == nil || s.GetExpiresAt() == nil {
			t.Fatalf("session %+v lacks its metadata", s)
		}
	}
	if len(labels) != 2 || labels["Safari on iPhone"] == nil || !labels["Safari on iPhone"].GetCurrent() ||
		labels["Firefox on Linux"] == nil || labels["Firefox on Linux"].GetCurrent() {
		t.Fatalf("ana's sessions %+v", list.Msg.GetSessions())
	}
	benList, err := client.ListSessions(ctx, userReq(bens, &identityv1.ListSessionsRequest{}))
	if err != nil || len(benList.Msg.GetSessions()) != 1 || benList.Msg.GetSessions()[0].GetDeviceLabel() != "Chrome on Android" {
		t.Fatalf("ben's sessions %+v, %v", benList.Msg.GetSessions(), err)
	}

	laptopID := labels["Firefox on Linux"].GetId()
	_, err = client.RevokeSession(ctx, userReq(bens, &identityv1.RevokeSessionRequest{SessionId: laptopID}))
	wantCode(t, err, connect.CodeNotFound)
	_, unknown := client.RevokeSession(ctx, userReq(bens, &identityv1.RevokeSessionRequest{SessionId: "0123456789abcdef0123456789abcdef"}))
	wantCode(t, unknown, connect.CodeNotFound)
	if err.Error() != unknown.Error() {
		t.Fatalf("another person's session %q and an unknown one %q answer differently", err, unknown)
	}
	if _, err := e.whoAmI(laptop); err != nil {
		t.Fatalf("a refused revoke ended the session: %v", err)
	}
	if _, err := client.RevokeSession(ctx, userReq(phone, &identityv1.RevokeSessionRequest{SessionId: laptopID})); err != nil {
		t.Fatal(err)
	}
	_, err = e.whoAmI(laptop)
	wantCode(t, err, connect.CodeUnauthenticated)
	for _, tok := range []string{phone, bens} {
		if _, err := e.whoAmI(tok); err != nil {
			t.Fatalf("revoking one session ended another: %v", err)
		}
	}
}

// TestOwnSessionsNeedASession: the internal token alone is no caller with sessions.
func TestOwnSessionsNeedASession(t *testing.T) {
	client, _ := newPolicyEnv(t)
	ctx := context.Background()
	_, err := client.ListSessions(ctx, internalReq(&identityv1.ListSessionsRequest{}))
	if err == nil {
		t.Fatal("ListSessions answered the internal token alone")
	}
	_, err = client.RevokeSession(ctx, internalReq(&identityv1.RevokeSessionRequest{SessionId: "0123456789abcdef0123456789abcdef"}))
	if err == nil {
		t.Fatal("RevokeSession answered the internal token alone")
	}
}

// TestSignInRefusesAMalformedDeviceLabel: the label is the UI server's closed-set name for the browser
// (^[A-Za-z0-9 ]{1,48}$, happybabytracker constants.go:38), never the user agent's text.
func TestSignInRefusesAMalformedDeviceLabel(t *testing.T) {
	_, e := newPolicyEnv(t)
	for _, bad := range []string{"Mozilla/5.0 (X11)", "a\nb", "0123456789012345678901234567890123456789012345678"} {
		_, err := e.client.SignIn(context.Background(), internalReq(&identityv1.SignInRequest{
			Username: "ana", Password: anaPassword, ClientAddress: "192.0.2.1", DeviceLabel: bad,
		}))
		wantCode(t, err, connect.CodeInvalidArgument)
	}
	if n := e.count(t, "sessions"); n != 0 {
		t.Fatalf("%d sessions after refused sign-ins", n)
	}
}

// TestCreateOIDCSessionRecordsTheDeviceLabel: a sign-in through the provider keeps the label the UI server sent.
func TestCreateOIDCSessionRecordsTheDeviceLabel(t *testing.T) {
	e := newOIDCEnv(t, AuthModeOIDC, "")
	msg := person("sub-ana", "ana", "ref-editor")
	msg.DeviceLabel = "Edge on Windows"
	res, err := e.create(msg)
	if err != nil {
		t.Fatal(err)
	}
	list, err := e.client.ListSessions(context.Background(), userReq(res.GetSessionToken(), &identityv1.ListSessionsRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if s := list.Msg.GetSessions(); len(s) != 1 || s[0].GetDeviceLabel() != "Edge on Windows" || !s[0].GetCurrent() {
		t.Fatalf("sessions %+v", s)
	}
}

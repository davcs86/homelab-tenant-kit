package sessionsvc

import (
	"context"
	"testing"

	identityv1 "github.com/davcs86/homelab-tenant-kit/go/gen/tenantkit/identity/v1"
	"github.com/davcs86/homelab-tenant-kit/go/gen/tenantkit/identity/v1/identityv1connect"
	"github.com/davcs86/homelab-tenant-kit/go/identity"
	"github.com/davcs86/homelab-tenant-kit/go/identity/local"
	"github.com/davcs86/homelab-tenant-kit/go/store"
)

// passwordSignIn signs username in and returns the session's token, sso_linked of the answer and of WhoAmI's.
func passwordSignIn(t *testing.T, client identityv1connect.SessionServiceClient, username, password string) (token string, answered, who bool) {
	t.Helper()
	res, err := client.SignIn(context.Background(), internalReq(&identityv1.SignInRequest{
		Username: username, Password: password, ClientAddress: "192.0.2.7"}))
	if err != nil {
		t.Fatalf("sign in %s: %v", username, err)
	}
	return res.Msg.GetSessionToken(), res.Msg.GetUser().GetSsoLinked(), whoAmILinked(t, client, res.Msg.GetSessionToken())
}

func whoAmILinked(t *testing.T, client identityv1connect.SessionServiceClient, token string) bool {
	t.Helper()
	res, err := client.WhoAmI(context.Background(), userReq(token, &identityv1.WhoAmIRequest{}))
	if err != nil {
		t.Fatalf("WhoAmI: %v", err)
	}
	return res.Msg.GetUser().GetSsoLinked()
}

// ssoSession calls CreateOIDCSession, linking the session link when it is not empty, and returns what passwordSignIn does.
func ssoSession(t *testing.T, client identityv1connect.SessionServiceClient, who *identityv1.CreateOIDCSessionRequest, link string) (token string, answered, whoami bool) {
	t.Helper()
	who.LinkSessionToken = link
	res, err := client.CreateOIDCSession(context.Background(), internalReq(who))
	if err != nil {
		t.Fatalf("CreateOIDCSession: %v", err)
	}
	return res.Msg.GetSessionToken(), res.Msg.GetUser().GetSsoLinked(), whoAmILinked(t, client, res.Msg.GetSessionToken())
}

func wantLinked(t *testing.T, when string, want, answered, who bool) {
	t.Helper()
	if answered != want || who != want {
		t.Errorf("%s: sso_linked is %t in the sign-in's answer and %t in WhoAmI's, want %t", when, answered, who, want)
	}
}

func createLocal(t *testing.T, db *store.DB, username, password string) string {
	t.Helper()
	id, err := local.Create(context.Background(), db, username, password, "reader")
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// linkTo gives the user an identity from issuer, as admin link does.
func linkTo(t *testing.T, db *store.DB, userID, issuer, subject string) {
	t.Helper()
	tx, err := db.Writer().BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := identity.Link(context.Background(), tx, userID, issuer, subject); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

// Every answer that carries the signed-in person says whether the configured provider knows them (KIT-41): only an
// identity from that provider counts, never the directory's or a former provider's.
func TestSSOLinkedLocalOnly(t *testing.T) {
	e := newEnv(t, AuthModeLocal)
	_, answered, who := passwordSignIn(t, e.client, "ana", anaPassword)
	wantLinked(t, "a local user of a tenant without single sign-on", false, answered, who)
}

func TestSSOLinkedLocalAndOIDC(t *testing.T) {
	e := newOIDCEnv(t, AuthModeBoth, "")
	bob := createLocal(t, e.db, "bob", benPassword)
	token, answered, who := passwordSignIn(t, e.client, "bob", benPassword)
	wantLinked(t, "a local user before linking", false, answered, who)

	_, answered, who = ssoSession(t, e.client, person("sub-bob", "bob", "ref-editor"), token)
	wantLinked(t, "the session that linking starts", true, answered, who)
	_, answered, who = passwordSignIn(t, e.client, "bob", benPassword)
	wantLinked(t, "a linked user's password sign-in", true, answered, who)
	_, answered, who = ssoSession(t, e.client, person("sub-bob", "bob", "ref-editor"), "")
	wantLinked(t, "a linked user's single sign-on", true, answered, who)

	createLocal(t, e.db, "cat", benPassword)
	_, answered, who = passwordSignIn(t, e.client, "cat", benPassword)
	wantLinked(t, "another user beside a linked one", false, answered, who)

	if _, err := e.db.Writer().Exec(`DELETE FROM identities WHERE user_id = $1 AND issuer = $2`, bob, ssoIssuer); err != nil {
		t.Fatal(err)
	}
	linkTo(t, e.db, bob, "https://former.example.test", "sub-bob")
	_, answered, who = passwordSignIn(t, e.client, "bob", benPassword)
	wantLinked(t, "a user a former provider knows", false, answered, who)
}

func TestSSOLinkedOIDCOnly(t *testing.T) {
	e := newOIDCEnv(t, AuthModeOIDC, "")
	_, answered, who := ssoSession(t, e.client, person("sub-ana", "ana", "ref-reader"), "")
	wantLinked(t, "a person of a tenant with single sign-on only", true, answered, who)
}

func TestSSOLinkedWithSingleSignOnTurnedOff(t *testing.T) {
	e := newOIDCEnv(t, AuthModeLocal, "")
	linkTo(t, e.db, createLocal(t, e.db, "bob", benPassword), ssoIssuer, "sub-bob")
	_, answered, who := passwordSignIn(t, e.client, "bob", benPassword)
	wantLinked(t, "a linked user under AUTH_MODE local", false, answered, who)
}

func TestSSOLinkedLDAP(t *testing.T) {
	e := newLDAPEnv(t, AuthModeLocal, "", false)
	_, answered, who := passwordSignIn(t, e.client, "dan", e.person("dan", "ref", "ref-reader"))
	wantLinked(t, "a directory person of a tenant without single sign-on", false, answered, who)
}

func TestSSOLinkedLDAPAndOIDC(t *testing.T) {
	for _, withLocal := range []bool{false, true} {
		e := newLDAPEnv(t, AuthModeBoth, "", withLocal, WithOIDC(OIDC{Issuer: ssoIssuer, GroupPrefix: prefix}))
		if withLocal {
			createLocal(t, e.db, "bob", benPassword)
			_, answered, who := passwordSignIn(t, e.client, "bob", benPassword)
			wantLinked(t, "a local user beside the directory and the provider", false, answered, who)
		}
		password := e.person("dan", "ref", "ref-reader")
		token, answered, who := passwordSignIn(t, e.client, "dan", password)
		wantLinked(t, "a directory person before linking", false, answered, who)
		_, answered, who = ssoSession(t, e.client, person("sub-dan", "dan", "ref-reader"), token)
		wantLinked(t, "a directory person's session that linking starts", true, answered, who)
		_, answered, who = passwordSignIn(t, e.client, "dan", password)
		wantLinked(t, "a linked directory person's password sign-in", true, answered, who)
	}
}

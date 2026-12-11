package sessionsvc

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"

	identityv1 "github.com/davcs86/homelab-tenant-kit/go/gen/tenantkit/identity/v1"
	"github.com/davcs86/homelab-tenant-kit/go/identity/local"
	"github.com/davcs86/homelab-tenant-kit/go/internal/kittest"
	"github.com/davcs86/homelab-tenant-kit/go/rpc"
	"github.com/davcs86/homelab-tenant-kit/go/session"
)

// The keys of the hashed audit tests: made up, each at least MinAuditKey bytes.
const (
	auditKey      = "test-audit-key-0123456789abcdef-0123456789"
	otherAuditKey = "another-test-audit-key-0123456789abcdef-01"
)

// usernameHMAC is the lowercase hex HMAC-SHA256 under key of a username already folded and truncated.
func usernameHMAC(key, folded string) string {
	m := hmac.New(sha256.New, []byte(key))
	m.Write([]byte(folded))
	return hex.EncodeToString(m.Sum(nil))
}

// signInAudits returns the SignIn audit lines in logs, every attribute kept.
func signInAudits(t *testing.T, logs string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(logs), "\n") {
		var m map[string]any
		if json.Unmarshal([]byte(line), &m) == nil && m["msg"] == "audit" && m["action"] == "SignIn" {
			out = append(out, m)
		}
	}
	return out
}

// lastHashedAudit checks the last SignIn audit line of logs: outcome want, the keyed hash of the username and no
// username field.
func lastHashedAudit(t *testing.T, logs, want string) string {
	t.Helper()
	a := signInAudits(t, logs)
	if len(a) == 0 {
		t.Fatalf("no SignIn audit line for %s", want)
	}
	last := a[len(a)-1]
	mac, _ := last["username_hmac"].(string)
	if last["outcome"] != want || len(mac) != 64 || strings.ToLower(mac) != mac || last["actor_kind"] != "person" {
		t.Fatalf("audit %v: want outcome %s and a lowercase hex username_hmac", last, want)
	}
	if _, ok := last["username"]; ok {
		t.Fatalf("audit %v holds a username field", last)
	}
	return mac
}

// noUsername fails when any log line holds the username, in any case.
func noUsername(t *testing.T, logs string, usernames ...string) {
	t.Helper()
	for _, u := range usernames {
		if strings.Contains(strings.ToLower(logs), strings.ToLower(u)) {
			t.Fatalf("a log line holds the username %q:\n%s", u, logs)
		}
	}
}

// TestAuditLineHashesUsername: with an audit key (tenantkit.yaml audit: {usernames: hashed}, spec 2026-12-09 §6.7,
// OQ-10), every refused sign-in's audit line holds username_hmac, the lowercase hex HMAC-SHA256 of the folded username
// truncated to 64 bytes, and no line holds the username in any case. The same username gives the same value whatever
// its case; another key gives another.
func TestAuditLineHashesUsername(t *testing.T) {
	const person = "Zed.Auditee"
	want := usernameHMAC(auditKey, "zed.auditee")

	t.Run("local", func(t *testing.T) {
		e := newEnv(t, AuthModeLocal, WithAuditKey([]byte(auditKey)))
		_, err := e.signIn(person, anaPassword, "192.0.2.1")
		wantCode(t, err, connect.CodeUnauthenticated)
		if got := lastHashedAudit(t, e.logs.String(), "invalid_credentials"); got != want {
			t.Fatalf("invalid_credentials: username_hmac %s, want %s", got, want)
		}
		// A disabled user's refusal names the username the source found.
		if _, err := e.db.Writer().Exec(`UPDATE users SET disabled = $1`, true); err != nil {
			t.Fatal(err)
		}
		_, err = e.signIn("ANA", anaPassword, "192.0.2.9")
		wantCode(t, err, connect.CodeUnauthenticated)
		if got := lastHashedAudit(t, e.logs.String(), "invalid_credentials"); got != usernameHMAC(auditKey, "ana") {
			t.Fatalf("a disabled user: username_hmac %s, want the hash of ana", got)
		}
		for range maxFailures {
			_, _ = e.signIn(strings.ToUpper(person), anaPassword, "192.0.2.1")
		}
		_, err = e.signIn(person, anaPassword, "192.0.2.1")
		wantCode(t, err, connect.CodeResourceExhausted)
		if got := lastHashedAudit(t, e.logs.String(), "too_many"); got != want {
			t.Fatalf("too_many: username_hmac %s, want %s", got, want)
		}
		noUsername(t, e.logs.String(), person)
	})

	t.Run("closed", func(t *testing.T) {
		e := newEnv(t, AuthModeLocal, WithAuditKey([]byte(auditKey)))
		if _, err := e.db.Writer().Exec(`DELETE FROM users`); err != nil {
			t.Fatal(err)
		}
		_, err := e.signIn(person, anaPassword, "192.0.2.1")
		wantCode(t, err, connect.CodeFailedPrecondition)
		if got := lastHashedAudit(t, e.logs.String(), "closed"); got != want {
			t.Fatalf("closed: username_hmac %s, want %s", got, want)
		}
		noUsername(t, e.logs.String(), person)
	})

	t.Run("directory", func(t *testing.T) {
		e := newLDAPEnv(t, AuthModeLocal, "", false, WithAuditKey([]byte(auditKey)))
		pw := e.person("zed.auditee", "ref", "ref-editor")
		_, err := e.signIn("zed.auditee", pw+"x", "192.0.2.1")
		wantCode(t, err, connect.CodeUnauthenticated)
		if got := lastHashedAudit(t, e.logs.String(), "invalid_credentials"); got != want {
			t.Fatalf("invalid_credentials: username_hmac %s, want %s", got, want)
		}
		e.setGroups("zed.auditee", pw, "ref-editor")
		_, err = e.signIn("zed.auditee", pw, "192.0.2.2")
		wantCode(t, err, connect.CodeUnauthenticated)
		if got := lastHashedAudit(t, e.logs.String(), "not_in_tenant"); got != want {
			t.Fatalf("not_in_tenant: username_hmac %s, want %s", got, want)
		}
		e.svc.floor = time.Second
		ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
		_, err = e.svc.SignIn(ctx, internalReq(&identityv1.SignInRequest{Username: "zed.auditee", Password: pw + "x", ClientAddress: "192.0.2.3"}))
		cancel()
		wantCode(t, err, connect.CodeUnavailable)
		if got := lastHashedAudit(t, e.logs.String(), "canceled"); got != want {
			t.Fatalf("canceled: username_hmac %s, want %s", got, want)
		}
		e.svc.floor = 0
		e.dir.Stop()
		_, err = e.signIn("zed.auditee", pw, "192.0.2.4")
		wantCode(t, err, connect.CodeUnavailable)
		if got := lastHashedAudit(t, e.logs.String(), "unavailable"); got != want {
			t.Fatalf("unavailable: username_hmac %s, want %s", got, want)
		}
		noUsername(t, e.logs.String(), person)
	})

	t.Run("another key", func(t *testing.T) {
		e := newEnv(t, AuthModeLocal, WithAuditKey([]byte(otherAuditKey)))
		_, err := e.signIn(person, anaPassword, "192.0.2.1")
		wantCode(t, err, connect.CodeUnauthenticated)
		got := lastHashedAudit(t, e.logs.String(), "invalid_credentials")
		if got == want || got != usernameHMAC(otherAuditKey, "zed.auditee") {
			t.Fatalf("username_hmac %s under another key, want the hash under that key", got)
		}
	})

	t.Run("truncated", func(t *testing.T) {
		e := newEnv(t, AuthModeLocal, WithAuditKey([]byte(auditKey)))
		// 65 bytes before the suffix: the 64th byte cuts the last É in two, so it is dropped.
		long := "A" + strings.Repeat("É", maxAuditedUsername/2)
		_, err := e.signIn(long+"-first", anaPassword, "192.0.2.1")
		wantCode(t, err, connect.CodeUnauthenticated)
		first := lastHashedAudit(t, e.logs.String(), "invalid_credentials")
		_, err = e.signIn(long+"-second", anaPassword, "192.0.2.2")
		wantCode(t, err, connect.CodeUnauthenticated)
		second := lastHashedAudit(t, e.logs.String(), "invalid_credentials")
		if want := usernameHMAC(auditKey, "a"+strings.Repeat("é", maxAuditedUsername/2-1)); first != second || first != want {
			t.Fatalf("username_hmac %s and %s: want %s, the hash of the first %d folded bytes", first, second, want, maxAuditedUsername)
		}
		noUsername(t, e.logs.String(), strings.Repeat("É", 8))
	})
}

// TestAuditKeyIsRefusedWhenShort: the audit key is a secret of at least MinAuditKey bytes; a shorter one, never named,
// is refused when the service is built.
func TestAuditKeyIsRefusedWhenShort(t *testing.T) {
	const short = "short-audit-key-0123456789"
	db, roles := kittest.Open(t)
	internal, err := rpc.InternalTokenAuthenticator(internalToken)
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := session.NewManager(db, internal, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	_, err = New(db, local.NewSource(db), sessions, roles, AuthModeLocal, slog.New(slog.DiscardHandler), WithAuditKey([]byte(short)))
	if err == nil || !strings.Contains(err.Error(), "at least 32 bytes") || strings.Contains(err.Error(), short) {
		t.Fatalf("err %v: want a refusal of a short key that does not echo it", err)
	}
	if MinAuditKey != 32 {
		t.Fatalf("MinAuditKey %d, want 32 (OQ-10)", MinAuditKey)
	}
}

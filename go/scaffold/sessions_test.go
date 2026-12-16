package scaffold

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// TestSessionsConfig: sessions (spec 2026-12-09 §6.8 :466-468, Phase 6 Task A2) defaults to 12 hours, not sliding,
// touched at most hourly; a role's entry takes the top level's value for each field it leaves out; every lifetime is
// positive whole seconds, and a sliding policy's touch interval is shorter than its lifetime.
func TestSessionsConfig(t *testing.T) {
	cfg, err := ParseConfig([]byte(directoryBase))
	if err != nil {
		t.Fatal(err)
	}
	if def, roles := cfg.SessionPolicies(); def != (SessionLifetime{TTL: 12 * time.Hour, TouchInterval: time.Hour}) || len(roles) != 0 || cfg.SessionsSet() {
		t.Fatalf("no sessions: %+v, %+v, set %v", def, roles, cfg.SessionsSet())
	}
	cfg, err = ParseConfig([]byte(directoryBase + "sessions: {ttl: 2h, touch_interval: 30m, roles: {member: {ttl: 720h, sliding: true}, admin: {}}}\n"))
	if err != nil {
		t.Fatal(err)
	}
	def, roles := cfg.SessionPolicies()
	if def != (SessionLifetime{TTL: 2 * time.Hour, TouchInterval: 30 * time.Minute}) || !cfg.SessionsSet() ||
		roles["member"] != (SessionLifetime{TTL: 720 * time.Hour, Sliding: true, TouchInterval: 30 * time.Minute}) || roles["admin"] != def {
		t.Fatalf("sessions: %+v, %+v", def, roles)
	}
	for _, bad := range []struct{ yaml, want string }{
		{"sessions: {ttl: -1h}", "sessions.ttl -1h0m0s must be positive"},
		{"sessions: {ttl: 1h30m500ms}", "sessions.ttl 1h30m0.5s must be whole seconds"},
		{"sessions: {sliding: true, touch_interval: 12h}", "sessions.touch_interval 12h0m0s must be shorter than sessions.ttl 12h0m0s"},
		{"sessions: {touch_interval: -1m}", "sessions.touch_interval -1m0s must be positive"},
		{"sessions: {roles: {member: {sliding: true, ttl: 1h}}}", "sessions.roles.member.touch_interval 1h0m0s must be shorter than sessions.roles.member.ttl 1h0m0s"},
		{"sessions: {roles: {member: {ttl: -2h}}}", "sessions.roles.member.ttl -2h0m0s must be positive"},
		{"sessions: {roles: {member: {colour: red}}}", "field colour not found"},
	} {
		_, err := ParseConfig([]byte(directoryBase + bad.yaml + "\n"))
		if err == nil || !strings.Contains(err.Error(), bad.want) {
			t.Errorf("%s: err %v, want %q", bad.yaml, err, bad.want)
		}
	}
}

// TestSessionsRenderedOnlyWhenSet: without sessions, or with an empty one, main.go is v1.3.5's (12 hours, fixed). With
// it, the manager gets the policies, and the touch's failures are logged.
func TestSessionsRenderedOnlyWhenSet(t *testing.T) {
	before := rendered(t, directoryBase)
	if !slices.Equal(digestsOf(before), digestsOf(rendered(t, directoryBase+"sessions: {}\n"))) {
		t.Error("an empty sessions renders differently from none")
	}
	main := string(before["api/cmd/reports-api/main.go"])
	for _, want := range []string{"\tsessionTTL        = 12 * time.Hour\n", "session.NewManager(db, internal, sessionTTL)\n"} {
		if !strings.Contains(main, want) {
			t.Errorf("without sessions, main.go lacks %q", want)
		}
	}
	if strings.Contains(main, "WithPolicies") || strings.Contains(main, "sessionPolicy") {
		t.Error("main.go names a session policy without sessions")
	}
	files := rendered(t, directoryBase+"sessions: {ttl: 90m, touch_interval: 15m, roles: {member: {ttl: 720h, sliding: true, touch_interval: 1h}, admin: {ttl: 12h}}}\n")
	main = string(files["api/cmd/reports-api/main.go"])
	for _, want := range []string{
		"\tsessionTTL        = 90 * time.Minute\n",
		"var sessionPolicy = session.Policy{TTL: sessionTTL, TouchInterval: 15 * time.Minute}\n",
		`var sessionRolePolicies = map[string]session.Policy{"admin": {TTL: 12 * time.Hour, TouchInterval: 15 * time.Minute}, "member": {TTL: 720 * time.Hour, Sliding: true, TouchInterval: 1 * time.Hour}}` + "\n",
		"session.NewManager(db, internal, sessionTTL, session.WithPolicies(sessionPolicy, sessionRolePolicies), session.WithLogger(log))\n",
	} {
		if !strings.Contains(main, want) {
			t.Errorf("with sessions, main.go lacks %q", want)
		}
	}
	for path, b := range files {
		if path != "api/cmd/reports-api/main.go" && path != ConfigFile && path != SumFile && !slices.Equal(b, before[path]) {
			t.Errorf("sessions changes %s", path)
		}
	}
}

// TestCheckRefusesASessionRoleNotInRoles: a role sessions.roles names must be one roles.yaml defines.
func TestCheckRefusesASessionRoleNotInRoles(t *testing.T) {
	dir := newRepo(t, directoryBase+"sessions: {roles: {member: {ttl: 720h, sliding: true}, guest: {ttl: 1h}}}\n")
	problems, err := Check(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := ConfigFile + `: sessions.roles names "guest", which ` + RolesFile + " does not define"
	if !slices.Equal(problems, []string{want}) {
		t.Fatalf("problems %q, want only %q", problems, want)
	}
}

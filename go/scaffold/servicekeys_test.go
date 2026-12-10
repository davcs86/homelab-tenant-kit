package scaffold

import (
	"regexp"
	"strings"
	"testing"
)

// TestServiceKeysReachOnlyTenantCode: in every covering configuration, serve reads SERVICE_KEYS (spec 2026-12-09
// §6.7, OQ-8) before any tenant code runs and hands the keys and the kit's authorizer to tasks.List and
// listeners.List alone; the Connect chain's authenticators stay the internal token's and the sessions'.
func TestServiceKeysReachOnlyTenantCode(t *testing.T) {
	chains := regexp.MustCompile(`rpc\.NewHandler\(methods, (\[\]rpc\.Authenticator\{[^}]*\}|[^,]+),`)
	for name, b := range coveringSet(t) {
		cfg, err := ParseConfig(b)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		main := string(rendered(t, string(b))["api/cmd/"+cfg.Name+"-api/main.go"])
		parse := strings.Index(main, "serviceKeys, err := rpc.ParseServiceKeys(s.ServiceKeys, roles)")
		deps := strings.Index(main, "deps := app.Deps{DB: db, Log: log, Getenv: getenv, ServiceKeys: serviceKeys, Authorizer: acl.NewAuthorizer(db, roles)}")
		tasks := strings.Index(main, "tasks.List(svc, deps)")
		listeners := strings.Index(main, "listeners.List(svc, deps)")
		switch {
		case parse < 0 || deps < 0 || tasks < 0 || listeners < 0:
			t.Errorf("%s: main.go does not read SERVICE_KEYS and hand it to tasks.List and listeners.List", name)
		case !(parse < deps && deps < tasks && tasks < listeners):
			t.Errorf("%s: main.go reads SERVICE_KEYS after tenant code runs", name)
		}
		if n := strings.Count(main, "serviceKeys"); n != 2 {
			t.Errorf("%s: serviceKeys is used %d times in main.go, want its parse and app.Deps only", name, n)
		}
		for _, m := range chains.FindAllStringSubmatch(main, -1) {
			if m[1] != "[]rpc.Authenticator{internal, sessions}" && m[1] != "guard.Authenticators" {
				t.Errorf("%s: a Connect chain authenticates with %s", name, m[1])
			}
		}
		if !strings.Contains(main, "rpc.NewHandler(methods, []rpc.Authenticator{internal, sessions},") {
			t.Errorf("%s: the API's Connect chain is not [internal, sessions]", name)
		}
	}
}

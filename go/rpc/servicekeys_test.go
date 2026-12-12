package rpc

import (
	"bytes"
	"crypto/subtle"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/davcs86/homelab-tenant-kit/go/acl"
	"github.com/davcs86/homelab-tenant-kit/go/principal"
)

// secret is a key no refusal may hold, in whole or in part.
const secret = "S3CRET-service-key-0123456789abcdef"

func classRoles(t *testing.T, yaml string) acl.RoleSet {
	t.Helper()
	rs, err := acl.LoadRoles(fstest.MapFS{"roles.yaml": {Data: []byte(yaml)}}, "roles.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return rs
}

const withClasses = "roles: {admin: [message:enqueue, message:submit]}\n" +
	"service_classes: {app: [message:enqueue], smtp: [message:submit]}\n"

// TestParseServiceKeys: SERVICE_KEYS (spec 2026-12-09 §6.7; OQ-8, OQ-9) is required when roles.yaml declares
// service_classes and refused when it does not; each malformed entry is refused naming the service, never its key.
func TestParseServiceKeys(t *testing.T) {
	classes := classRoles(t, withClasses)
	none := classRoles(t, "roles: {admin: [message:enqueue]}\n")
	entry := func(name, body string) string { return `{"` + name + `": ` + body + `}` }
	good := `{"key": "` + secret + `", "class": "app"}`
	for _, c := range []struct {
		name  string
		roles acl.RoleSet
		raw   string
		want  string
	}{
		{"set without classes", none, entry("relay", good), "roles.yaml declares no service_classes"},
		{"unset with classes", classes, "", "required: roles.yaml declares service_classes"},
		{"empty object", classes, "{}", "names no service"},
		{"not an object", classes, "[]", "a JSON object"},
		{"not JSON", classes, `{"relay": {"key": "` + secret + `", "class": app}}`, "a JSON object"},
		{"trailing data", classes, entry("relay", good) + ` {"x": 1}`, "a JSON object"},
		{"bad name", classes, entry("Relay One", good), `service "Relay One": the name must match ^[a-z][a-z0-9_.-]{0,63}$`},
		{"internal", classes, entry("internal", good), `service "internal": the name is the kit's own caller`},
		{"twice", classes, `{"relay": ` + good + `, "relay": ` + good + `}`, `service "relay" is listed twice`},
		{"unknown class", classes, entry("relay", `{"key": "`+secret+`", "class": "nope"}`), `service "relay": unknown class "nope"`},
		{"short key", classes, entry("relay", `{"key": "`+secret[:31]+`", "class": "app"}`), `service "relay": the key must be at least 32 characters`},
		{"unknown field", classes, entry("relay", `{"key": "`+secret+`", "class": "app", "secret": "`+secret+`"}`), `service "relay": unknown field "secret"; use key and class`},
		{"field twice", classes, entry("relay", `{"key": "`+secret+`", "key": "`+secret+`", "class": "app"}`), `service "relay": field "key" is listed twice`},
		{"no key", classes, entry("relay", `{"class": "app"}`), `service "relay": key is missing`},
		{"no class", classes, entry("relay", `{"key": "`+secret+`"}`), `service "relay": class is missing`},
		{"key not a string", classes, entry("relay", `{"key": 12345678901234567890123456789012345, "class": "app"}`), `service "relay": key must be a string`},
		{"entry not an object", classes, entry("relay", `"`+secret+`"`), `service "relay": the entry must be {"key": ..., "class": ...}`},
	} {
		keys, err := ParseServiceKeys(c.raw, c.roles)
		if err == nil || keys != nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, %v; want a refusal containing %q", c.name, keys, err, c.want)
			continue
		}
		if strings.Contains(err.Error(), "S3CRET") || strings.Contains(err.Error(), secret[8:24]) {
			t.Errorf("%s: the refusal holds the key: %v", c.name, err)
		}
	}
	if keys, err := ParseServiceKeys("", none); keys != nil || err != nil {
		t.Errorf("unset without classes: got %v, %v; want no keys and no error", keys, err)
	}
	keys, err := ParseServiceKeys(`{"relay": `+good+`, "mailer": {"class": "smtp", "key": "`+strings.Repeat("m", 32)+`"}}`, classes)
	if err != nil || keys == nil || len(keys.keys) != 2 {
		t.Fatalf("two services: got %v, %v", keys, err)
	}
}

// TestServiceKeysAuthenticate: the right key gives the service and its class; a wrong key and an unknown name give
// nothing, both after one SHA-256 and one comparison, an unknown name's against a fixed dummy digest.
func TestServiceKeysAuthenticate(t *testing.T) {
	keys, err := ParseServiceKeys(`{"relay": {"key": "`+secret+`", "class": "app"}, "mailer": {"key": "`+
		strings.Repeat("m", 32)+`", "class": "smtp"}}`, classRoles(t, withClasses))
	if err != nil {
		t.Fatal(err)
	}
	var calls int
	var against []byte
	keys.compare = func(a, b []byte) int {
		calls++
		against = bytes.Clone(b)
		return subtle.ConstantTimeCompare(a, b)
	}
	for _, c := range []struct {
		name, key string
		want      principal.Principal
		ok, dummy bool
	}{
		{"relay", secret, principal.Principal{Kind: principal.Service, Service: "relay", ServiceClass: "app"}, true, false},
		{"mailer", strings.Repeat("m", 32), principal.Principal{Kind: principal.Service, Service: "mailer", ServiceClass: "smtp"}, true, false},
		{"relay", secret + "x", principal.Principal{}, false, false},
		{"relay", strings.Repeat("m", 32), principal.Principal{}, false, false},
		{"relay", "", principal.Principal{}, false, false},
		{"stranger", secret, principal.Principal{}, false, true},
		{"internal", secret, principal.Principal{}, false, true},
		{"", "", principal.Principal{}, false, true},
	} {
		calls, against = 0, nil
		p, ok := keys.Authenticate(c.name, c.key)
		if ok != c.ok || p.Kind != c.want.Kind || p.Service != c.want.Service || p.ServiceClass != c.want.ServiceClass {
			t.Errorf("Authenticate(%q, …) = %+v, %v; want %+v, %v", c.name, p, ok, c.want, c.ok)
		}
		if calls != 1 {
			t.Errorf("Authenticate(%q, …) compared %d times, want once", c.name, calls)
		}
		if isDummy := bytes.Equal(against, dummyDigest[:]); isDummy != c.dummy {
			t.Errorf("Authenticate(%q, …) compared against the dummy digest: %v, want %v", c.name, isDummy, c.dummy)
		}
	}
	var none *ServiceKeys
	if p, ok := none.Authenticate("relay", secret); ok || p.Kind != principal.Anonymous {
		t.Errorf("no keys: got %+v, %v", p, ok)
	}
}

// TestServiceKeysClasses: Classes names each keyed service with its class, so a tenant can hold its own list of callers
// to SERVICE_KEYS at start; it holds no key, and a nil *ServiceKeys has none.
func TestServiceKeysClasses(t *testing.T) {
	keys, err := ParseServiceKeys(`{"xstockstrat": {"key": "`+secret+`", "class": "app"}, `+
		`"authelia": {"key": "`+secret+`-2", "class": "smtp"}}`, classRoles(t, withClasses))
	if err != nil {
		t.Fatal(err)
	}
	got := keys.Classes()
	want := map[string]string{"xstockstrat": "app", "authelia": "smtp"}
	if len(got) != len(want) || got["xstockstrat"] != "app" || got["authelia"] != "smtp" {
		t.Fatalf("Classes() = %v, want %v", got, want)
	}
	got["xstockstrat"] = "smtp"
	if keys.Classes()["xstockstrat"] != "app" {
		t.Error("Classes() shares its map with the keys: a caller's write changed a class")
	}
	if c := (*ServiceKeys)(nil).Classes(); len(c) != 0 {
		t.Errorf("nil ServiceKeys: Classes() = %v, want none", c)
	}
}

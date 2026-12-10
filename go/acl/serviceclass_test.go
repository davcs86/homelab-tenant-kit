package acl_test

import (
	"context"
	"strings"
	"testing"

	"github.com/davcs86/homelab-tenant-kit/go/acl"
	"github.com/davcs86/homelab-tenant-kit/go/principal"
)

// classRoles declares two service classes (spec 2026-12-09 §6.7) beside a services entry by name.
const classRoles = "roles: {admin: [message:enqueue, message:submit]}\n" +
	"services: {billing: [message:submit]}\n" +
	"service_classes: {app: [message:enqueue], smtp: [message:submit]}\n"

// TestRolesRefuseServiceClassNameInternal: service_classes are checked as the other sections are, and internal, the
// kit's own caller, is no class's name.
func TestRolesRefuseServiceClassNameInternal(t *testing.T) {
	for name, c := range map[string]struct{ yaml, want string }{
		"internal":        {"roles: {a: [x:read]}\nservice_classes: {internal: [x:read]}\n", `service_classes: "internal" is the kit's own caller`},
		"bad class name":  {"roles: {a: [x:read]}\nservice_classes: {\"A B\": [x:read]}\n", `service_classes: name "A B" must match`},
		"bad permission":  {"roles: {a: [x:read]}\nservice_classes: {app: [nope]}\n", `service_classes.app: permission "nope" must match`},
		"duplicate perm":  {"roles: {a: [x:read]}\nservice_classes: {app: [x:read, x:read]}\n", `service_classes.app: permission "x:read" is listed twice`},
		"not a map":       {"roles: {a: [x:read]}\nservice_classes: [app]\n", "cannot unmarshal"},
		"unknown section": {"roles: {a: [x:read]}\nservice_class: {app: [x:read]}\n", "service_class"},
	} {
		if _, err := load(c.yaml); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want an error containing %q", name, err, c.want)
		}
	}
	rs, err := load(classRoles)
	if err != nil {
		t.Fatal(err)
	}
	if !rs.HasServiceClasses() || !rs.HasServiceClass("app") || !rs.HasServiceClass("smtp") || rs.HasServiceClass("billing") {
		t.Error("service_classes not read")
	}
	plain, err := load("roles: {a: [x:read]}\nservices: {billing: [x:read]}\n")
	if err != nil {
		t.Fatal(err)
	}
	if plain.HasServiceClasses() || plain.HasServiceClass("billing") {
		t.Error("a roles.yaml without service_classes declares one")
	}
}

// TestAuthorizerByClass: a service principal with a class holds its class's permissions and nothing by its name; one
// without a class keeps services by name (spec 2026-12-09 §6.7 :426-427).
func TestAuthorizerByClass(t *testing.T) {
	rs, err := load(classRoles)
	if err != nil {
		t.Fatal(err)
	}
	for class, want := range map[string]map[string]bool{
		"app":  {"message:enqueue": true, "message:submit": false},
		"smtp": {"message:enqueue": false, "message:submit": true},
		"nope": {"message:enqueue": false, "message:submit": false},
	} {
		for perm, w := range want {
			if got := rs.ClassAllows(class, perm); got != w {
				t.Errorf("ClassAllows(%s, %s) = %v, want %v", class, perm, got, w)
			}
		}
	}
	authz := acl.NewAuthorizer(nil, rs)
	ctx := context.Background()
	check := func(p principal.Principal, perm string, want bool) {
		t.Helper()
		if got, err := authz.Allow(ctx, p, perm, "", ""); err != nil || got != want {
			t.Errorf("%+v Allow %s = %v, %v; want %v", p, perm, got, err, want)
		}
		if all, ids, err := authz.Visible(ctx, p, perm, "message"); err != nil || all != want || ids != nil {
			t.Errorf("%+v Visible %s = %v, %v, %v; want %v", p, perm, all, ids, err, want)
		}
	}
	app := principal.Principal{Kind: principal.Service, Service: "relay", ServiceClass: "app"}
	check(app, "message:enqueue", true)
	check(app, "message:submit", false)
	smtp := principal.Principal{Kind: principal.Service, Service: "mailer", ServiceClass: "smtp"}
	check(smtp, "message:enqueue", false)
	check(smtp, "message:submit", true)
	// A class decides alone: billing's entry under services does not reach a keyed billing of class app.
	check(principal.Principal{Kind: principal.Service, Service: "billing", ServiceClass: "app"}, "message:submit", false)
	// Without a class, services by name, as before v1.3.
	check(principal.Principal{Kind: principal.Service, Service: "billing"}, "message:submit", true)
	check(principal.Principal{Kind: principal.Service, Service: "billing"}, "message:enqueue", false)
	// Anonymous holds nothing, whatever it carries.
	check(principal.Principal{ServiceClass: "app"}, "message:enqueue", false)
}

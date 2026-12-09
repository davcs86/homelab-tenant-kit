package scaffold

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ownContract replaces the sample's contract, service, store, migration and roles with a tenant's own, sharing no
// name with the sample.
var ownContract = map[string]string{
	"proto/reports/v1/reports.proto": `syntax = "proto3";

package reports.v1;

import "tenantkit/auth/v1/options.proto";

option go_package = "github.com/example/reports/gen/reports/v1;reportsv1";

service ReportsService {
  rpc CountReports(CountReportsRequest) returns (CountReportsResponse) {
    option (tenantkit.auth.v1.access) = {permission: "report:read"};
    option (tenantkit.auth.v1.mcp_tool) = {description: "Count the reports."};
  }
}

message CountReportsRequest {}

message CountReportsResponse {
  int64 count = 1;
}
`,
	"api/internal/service/service.go": `// Package service implements ReportsService.
package service

import (
	"context"
	"log/slog"

	"connectrpc.com/connect"
	kitstore "` + KitModule + `/store"

	reportsv1 "github.com/example/reports/gen/reports/v1"
	"github.com/example/reports/gen/reports/v1/reportsv1connect"
)

type Service struct {
	db  *kitstore.DB
	log *slog.Logger
}

var _ reportsv1connect.ReportsServiceHandler = (*Service)(nil)

func New(db *kitstore.DB, log *slog.Logger) *Service { return &Service{db: db, log: log} }

func (s *Service) CountReports(context.Context, *connect.Request[reportsv1.CountReportsRequest]) (*connect.Response[reportsv1.CountReportsResponse], error) {
	return connect.NewResponse(&reportsv1.CountReportsResponse{}), nil
}
`,
	"api/internal/store/migrations/0001_reports.sql": "CREATE TABLE reports (\n\tid TEXT PRIMARY KEY\n) STRICT;\n",
	"api/acl/roles.yaml": `roles:
  admin: [report:read, tenantkit_users:read, tenantkit_users:manage]
  member: [report:read]
scopes:
  reports.read: [report:read]
`,
}

// TestGeneratedTestsNeedNoSample: a local-identity tenant that replaced the sample with its own contract still vets
// and passes its generated tests, which call only the kit's methods and the tenant's.
func TestGeneratedTestsNeedNoSample(t *testing.T) {
	for name, config := range map[string]string{"api": baseConfig, "api-mcp": mcpConfig} {
		t.Run(name, func(t *testing.T) {
			dir := newRepo(t, config)
			for _, p := range []string{"api/internal/service/service_test.go", "api/internal/store/items.go", "api/internal/store/migrations/0001_items.sql"} {
				if err := os.Remove(filepath.Join(dir, filepath.FromSlash(p))); err != nil {
					t.Fatal(err)
				}
			}
			for p, body := range ownContract {
				if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(p)), []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if err := Gen(context.Background(), dir); err != nil {
				t.Fatal(err)
			}
			run(t, dir, "go", "vet", "./...")
			run(t, dir, "go", "test", "-count=1", "./...")
		})
	}
}

// ownRefusals make a tenant's tasks.List and listeners.List refuse start-up without a setting of their own, as
// webhooks-mcp's do without INGEST_BASE_URLS; kitFirstTest adds, with mcp, a refused MCP setting of the kit's.
var (
	ownRefusals = map[string]string{
		"api/internal/tasks/tasks.go": `// Package tasks refuses start-up without REPORTS_OWN_SETTING.
package tasks

import (
	"errors"

	"` + KitModule + `/app"
	"` + KitModule + `/health"

	"github.com/example/reports/api/internal/service"
)

func List(svc *service.Service, d app.Deps) ([]app.Task, []health.Check, error) {
	if d.Getenv("REPORTS_OWN_SETTING") == "" {
		return nil, nil, errors.New("config: REPORTS_OWN_SETTING is required")
	}
	return nil, nil, nil
}
`,
		"api/internal/listeners/listeners.go": `// Package listeners refuses start-up without REPORTS_OWN_SETTING.
package listeners

import (
	"errors"

	"` + KitModule + `/app"

	"github.com/example/reports/api/internal/service"
)

func List(svc *service.Service, d app.Deps) ([]app.Listener, error) {
	if d.Getenv("REPORTS_OWN_SETTING") == "" {
		return nil, errors.New("config: REPORTS_OWN_SETTING is required")
	}
	return nil, nil
}
`,
	}
	kitFirstTest = `package main

import (
	"context"
	"io"
	"strings"
	"testing"
)

func TestTheKitsMCPSettingIsCheckedFirst(t *testing.T) {
	data := t.TempDir()
	getenv := func(k string) string {
		return map[string]string{"DATA_DIR": data, "INTERNAL_API_TOKEN": testInternalToken, "MCP_OAUTH_ISSUER": "https://issuer.example.test"}[k]
	}
	err := run(context.Background(), []string{"serve"}, getenv, nil, io.Discard, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "MCP_OAUTH_ISSUER") {
		t.Fatalf("err %v: want the kit's refusal of MCP_OAUTH_ISSUER", err)
	}
}
`
)

// TestServeChecksTheKitsSettingsBeforeTenantCode: serve checks every setting of the kit's before it calls tasks.List
// or listeners.List, so a tenant that refuses a setting of its own there does not hide the kit's refusal: with a short
// INTERNAL_API_TOKEN and the tenant's setting unset, the kit-owned TestServeRefusesAShortInternalToken and
// TestNoImportWithoutImportFrom still see the token refused; with mcp, an MCP setting the kit refuses is named too.
func TestServeChecksTheKitsSettingsBeforeTenantCode(t *testing.T) {
	for name, config := range map[string]string{"api": baseConfig, "api-mcp": mcpConfig} {
		t.Run(name, func(t *testing.T) {
			dir := newRepo(t, config)
			files := maps.Clone(ownRefusals)
			tests := []string{"TestServeRefusesAShortInternalToken", "TestNoImportWithoutImportFrom"}
			if config == mcpConfig {
				files["api/cmd/reports-api/kitfirst_test.go"] = kitFirstTest
				tests = append(tests, "TestTheKitsMCPSettingIsCheckedFirst")
			}
			for p, body := range files {
				if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(p)), []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			out := run(t, dir, "go", "test", "-count=1", "-v", "-run", "^("+strings.Join(tests, "|")+")$", "./api/cmd/reports-api")
			for _, test := range tests {
				if !strings.Contains(out, "--- PASS: "+test+" ") {
					t.Errorf("%s did not pass:\n%s", test, out)
				}
			}
		})
	}
}

// realImporter replaces the tenant-owned stub with an importer written for one source: its Identify refuses any
// other, as the importer.Source contract asks, so the kit's synthetic legacy file is unknown to it.
var realImporter = `// Package legacy imports from the one database it was written for.
package legacy

import (
	"context"
	"database/sql"
	"errors"

	"` + KitModule + `/importer"
)

type source struct{}

func New() importer.Source { return source{} }

func (source) Identify(context.Context, *sql.DB) (importer.SourceID, error) {
	return importer.SourceID{}, errors.New("legacy: not the database this importer was written for")
}

func (source) PreFlight(context.Context, *sql.DB) ([]importer.Problem, error) { return nil, nil }

func (source) Import(context.Context, *sql.Tx, *sql.DB) error { return nil }

func (source) Check(context.Context, *sql.Tx, *sql.DB) (importer.Counts, []importer.Problem, error) {
	return importer.Counts{}, nil, nil
}
`

// TestGeneratedImportTestAcceptsARealImporter: the kit-owned import test passes with the stub, which refuses with
// no_importer, and still passes once the tenant replaces api/internal/legacy/import.go with a real importer, whose
// Identify refuses the test's synthetic file with source_unknown.
func TestGeneratedImportTestAcceptsARealImporter(t *testing.T) {
	const test = "TestImportFromAnUnknownSourceRefuses"
	for name, config := range map[string]string{"api": baseConfig, "api-mcp": mcpConfig} {
		t.Run(name, func(t *testing.T) {
			dir := newRepo(t, config)
			for _, which := range []string{"stub", "real"} {
				if which == "real" {
					if err := os.WriteFile(filepath.Join(dir, "api", "internal", "legacy", "import.go"), []byte(realImporter), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				out := run(t, dir, "go", "test", "-count=1", "-v", "-run", "^"+test+"$", "./api/cmd/reports-api")
				if !strings.Contains(out, "--- PASS: "+test+" ") {
					t.Errorf("%s importer: %s did not pass:\n%s", which, test, out)
				}
			}
		})
	}
}

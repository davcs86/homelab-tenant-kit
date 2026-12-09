package scaffold

import (
	"context"
	"os"
	"path/filepath"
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

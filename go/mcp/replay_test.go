package mcp

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"connectrpc.com/connect"

	refv1 "github.com/davcs86/homelab-tenant-kit/go/internal/refsvc/gen/ref/v1"
	"github.com/davcs86/homelab-tenant-kit/go/internal/refsvc/gen/ref/v1/refv1connect"
)

// TestReplayMethodAsTool: a replay method served as a tool runs its rpc.ReplayTx as a plain transaction on the MCP
// chain, writing once per call, and the chain refuses Idempotency-Key, which no MCP principal may use.
func TestReplayMethodAsTool(t *testing.T) {
	e := newEnv(t, envOptions{replayTool: true})
	editor := e.localUser(t, "editor-test", "editor")
	token, _ := e.pat(t, editor, "reports.write")
	title := func() string {
		var s string
		if err := e.db.Reader().QueryRowContext(context.Background(), `SELECT title FROM ref_reports WHERE id = 'r1'`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}

	r := e.rpc(t, token, "tools/call", map[string]any{"name": "update_report", "arguments": map[string]any{"reportId": "r1", "title": "via mcp"}})
	if r.status != 200 || r.isError || r.rpcError != "" {
		t.Fatalf("update_report: status %d, tool error %t, rpc error %q, text %q", r.status, r.isError, r.rpcError, r.text)
	}
	if n := e.svc.Calls(refv1connect.ReportServiceUpdateReportProcedure); n != 1 || title() != "via mcp" {
		t.Fatalf("after one tool call: runs %d, title %q", n, title())
	}

	srv := httptest.NewServer(e.connect)
	t.Cleanup(srv.Close)
	client := refv1connect.NewReportServiceClient(srv.Client(), srv.URL)
	req := connect.NewRequest(&refv1.UpdateReportRequest{ReportId: "r1", Title: "keyed"})
	req.Header().Set("Authorization", "Bearer "+token)
	req.Header().Set("Idempotency-Key", "k3y-0123456789abcdefghij")
	_, err := client.UpdateReport(context.Background(), req)
	if connect.CodeOf(err) != connect.CodeInvalidArgument || !strings.Contains(err.Error(), "idempotency_key_not_supported") {
		t.Fatalf("a keyed call on the MCP chain: %v, want idempotency_key_not_supported", err)
	}
	if n := e.svc.Calls(refv1connect.ReportServiceUpdateReportProcedure); n != 1 || title() != "via mcp" {
		t.Fatalf("the refused call ran: runs %d, title %q", n, title())
	}
}

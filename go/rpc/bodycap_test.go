package rpc_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	refv1 "github.com/davcs86/homelab-tenant-kit/go/internal/refsvc/gen/ref/v1"
	"github.com/davcs86/homelab-tenant-kit/go/internal/refsvc/gen/ref/v1/refv1connect"
	"github.com/davcs86/homelab-tenant-kit/go/rpc"
)

// TestRequestBodyCap (kit v1.4.2): every handler built with rpc.NewHandler reads at most rpc.MaxRequestBytes of a
// request. A message one byte over is refused with resource_exhausted before the chain or the handler runs, in
// the binary and the JSON encoding; a message at the cap is served.
func TestRequestBodyCap(t *testing.T) {
	if rpc.MaxRequestBytes != 1<<20 {
		t.Fatalf("MaxRequestBytes %d, want 1 MiB, the MCP listener's cap", rpc.MaxRequestBytes)
	}
	e := newEnv(t, refv1.Methods)
	// sized is an update whose binary encoding is exactly size bytes.
	sized := func(size int) *refv1.UpdateReportRequest {
		msg := &refv1.UpdateReportRequest{ReportId: "r1"}
		msg.Title = strings.Repeat("t", size-proto.Size(msg)-1-3) // the title's tag and its 3-byte length
		if got := proto.Size(msg); got != size {
			t.Fatalf("the message is %d bytes, want %d", got, size)
		}
		return msg
	}
	update := func(size int) error {
		_, err := e.client.UpdateReport(context.Background(),
			withHeaders(sized(size), "x-test-user", "u1", "x-test-roles", "editor"))
		return err
	}
	calls := func() int { return e.svc.Calls(refv1connect.ReportServiceUpdateReportProcedure) }

	err := update(rpc.MaxRequestBytes + 1)
	wantCode(t, err, connect.CodeResourceExhausted)
	if n := calls(); n != 0 {
		t.Fatalf("an oversized request reached the handler %d times", n)
	}
	if len(e.authz.allows) != 0 {
		t.Fatalf("an oversized request reached the authorizer: %v", e.authz.allows)
	}
	if err := update(rpc.MaxRequestBytes); err != nil {
		t.Fatalf("a request at the cap: %v", err)
	}
	if n := calls(); n != 1 {
		t.Fatalf("a request at the cap reached the handler %d times, want 1", n)
	}

	// JSON, as a browser or curl sends it: the body is the message.
	post := func(body string) (int, string) {
		req, err := http.NewRequest(http.MethodPost, e.url+refv1connect.ReportServiceUpdateReportProcedure, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("content-type", "application/json")
		req.Header.Set("x-test-user", "u1")
		req.Header.Set("x-test-roles", "editor")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		var answer struct{ Code string }
		_ = json.Unmarshal(b, &answer)
		return res.StatusCode, answer.Code
	}
	padded := func(size int) string {
		head, tail := `{"reportId":"r1","title":"`, `"}`
		return head + strings.Repeat("t", size-len(head)-len(tail)) + tail
	}
	if status, code := post(padded(rpc.MaxRequestBytes + 1)); code != "resource_exhausted" {
		t.Fatalf("JSON one byte over the cap: status %d, code %q, want resource_exhausted", status, code)
	}
	if n := calls(); n != 1 {
		t.Fatalf("an oversized JSON request reached the handler")
	}
	if status, code := post(padded(rpc.MaxRequestBytes)); status != http.StatusOK {
		t.Fatalf("JSON at the cap: status %d, code %q", status, code)
	}
	if n := calls(); n != 2 {
		t.Fatalf("a JSON request at the cap reached the handler %d times, want 2", n-1)
	}
}

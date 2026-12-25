package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"

	identityv1 "github.com/davcs86/homelab-tenant-kit/go/gen/tenantkit/identity/v1"
	"github.com/davcs86/homelab-tenant-kit/go/gen/tenantkit/identity/v1/identityv1connect"
	"github.com/davcs86/homelab-tenant-kit/go/health"
	"github.com/davcs86/homelab-tenant-kit/go/internal/kittest"
	refv1 "github.com/davcs86/homelab-tenant-kit/go/internal/refsvc/gen/ref/v1"
	"github.com/davcs86/homelab-tenant-kit/go/internal/refsvc/gen/ref/v1/refv1connect"
	"github.com/davcs86/homelab-tenant-kit/go/rpc"
)

const listProcedure = refv1connect.ReportServiceListReportsProcedure

// TestToolCallHitsTheSameMethodAsConnect: a tool call and a Connect call run the one service method,
// through the same chain rules, with the same answer.
func TestToolCallHitsTheSameMethodAsConnect(t *testing.T) {
	e := newEnv(t, envOptions{})
	id := e.localUser(t, "reader-one", "reader")
	token, _ := e.pat(t, id, "reports.read")

	tool := reportIDs(t, e.listReports(t, token))
	if n := e.svc.Calls(listProcedure); n != 1 {
		t.Fatalf("after the tool call the method ran %d times, want 1", n)
	}

	sess, _, err := e.sessions.Create(context.Background(), id, "local")
	if err != nil {
		t.Fatal(err)
	}
	req := connect.NewRequest(&refv1.ListReportsRequest{Limit: 10})
	req.Header().Set("Authorization", "Bearer "+internalToken)
	req.Header().Set(rpc.SessionHeader, sess)
	res, err := refv1connect.NewReportServiceClient(http.DefaultClient, e.internal.URL).ListReports(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if n := e.svc.Calls(listProcedure); n != 2 {
		t.Fatalf("after the Connect call the method ran %d times, want 2", n)
	}
	var viaConnect []string
	for _, r := range res.Msg.GetReports() {
		viaConnect = append(viaConnect, r.GetId())
	}
	if !slices.Equal(tool, viaConnect) || len(tool) != 3 {
		t.Fatalf("tool returned %v, Connect returned %v", tool, viaConnect)
	}
}

// TestToolCallDeniedByRole: a user without the permission is refused by the chain, as on Connect, and
// the method never runs.
func TestToolCallDeniedByRole(t *testing.T) {
	e := newEnv(t, envOptions{})
	token, _ := e.pat(t, e.localUser(t, "nobody-in-particular"), "reports.read")
	r := e.listReports(t, token)
	if r.status != http.StatusOK || !r.isError || r.text != "permission_denied: permission denied" {
		t.Fatalf("got status %d, tool error %t, text %q; want the chain's permission_denied", r.status, r.isError, r.text)
	}
	if n := e.svc.Calls(listProcedure); n != 0 {
		t.Fatalf("the method ran %d times", n)
	}
}

// TestScopeNarrowsRole: the admin role holds report:read, but a token limited to users.read does not.
func TestScopeNarrowsRole(t *testing.T) {
	e := newEnv(t, envOptions{})
	id := e.localUser(t, "admin-one", "admin")
	narrow, _ := e.pat(t, id, "users.read")
	if r := e.listReports(t, narrow); !r.isError || !strings.HasPrefix(r.text, "permission_denied") {
		t.Fatalf("a users.read token listed reports: %+v", r)
	}
	wide, _ := e.pat(t, id, "reports.read")
	reportIDs(t, e.listReports(t, wide))
	if n := e.svc.Calls(listProcedure); n != 1 {
		t.Fatalf("the method ran %d times, want 1", n)
	}
}

func TestToolsListServesTheGeneratedSchema(t *testing.T) {
	e := newEnv(t, envOptions{})
	token, _ := e.pat(t, e.localUser(t, "reader-two", "reader"), "reports.read")
	r := e.rpc(t, token, "tools/list", map[string]any{})
	var list struct {
		Tools []struct {
			Name        string         `json:"name"`
			Description string         `json:"description"`
			InputSchema map[string]any `json:"inputSchema"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(r.rawResult, &list); err != nil {
		t.Fatalf("tools/list: %v (%+v)", err, r)
	}
	// list_sample_events is refsvc's compat sample.
	if len(list.Tools) != 2 || list.Tools[0].Name != "list_reports" || list.Tools[0].Description == "" || list.Tools[1].Name != "list_sample_events" {
		t.Fatalf("tools %+v", list.Tools)
	}
	if req, _ := list.Tools[0].InputSchema["required"].([]any); !slices.Contains(req, any("limit")) {
		t.Fatalf("input schema %v does not require limit", list.Tools[0].InputSchema)
	}
}

func TestInvalidArgumentsAreTheValidatorsAnswer(t *testing.T) {
	e := newEnv(t, envOptions{})
	token, _ := e.pat(t, e.localUser(t, "reader-three", "reader"), "reports.read")
	r := e.rpc(t, token, "tools/call", map[string]any{"name": "list_reports", "arguments": map[string]any{"limit": 0}})
	if !r.isError || !strings.HasPrefix(r.text, "invalid_argument: ") {
		t.Fatalf("limit 0: %+v", r)
	}
	if n := e.svc.Calls(listProcedure); n != 0 {
		t.Fatalf("the method ran %d times", n)
	}
}

// TestAModelReadsTheValidatorsText: the chain names its refusal of an invalid request for apps, with the validator's
// text in the details; a model reads that text, where the input schema let the arguments through.
func TestAModelReadsTheValidatorsText(t *testing.T) {
	e := newEnv(t, envOptions{replayTool: true})
	token, _ := e.pat(t, e.localUser(t, "editor-one", "editor"), "reports.write")
	h := http.Header{"Authorization": {"Bearer " + token}}
	for args, want := range map[string]string{
		`{"title":"x"}`: "invalid_argument: validation error: report_id: value is required",
		`{}`:            "invalid_argument: validation errors:\n - report_id: value is required\n - title: must be at least 1 characters",
	} {
		_, err := ConnectDispatcher(e.connect).Dispatch(context.Background(), updateReportTool.Method, h, json.RawMessage(args))
		if err == nil || toolError(err) != want {
			t.Errorf("%s: %v, want %q", args, err, want)
		}
	}

	c := newEnv(t, envOptions{compat: true})
	token, _ = c.pat(t, c.localUser(t, "reader-five", "reader"), "reports.read")
	r := c.rpc(t, token, "tools/call", map[string]any{"name": "list_sample_events", "arguments": map[string]any{"id": ""}})
	if want := "Error executing tool list_sample_events: INVALID_ARGUMENT: validation error: id: value is required"; !r.isError || r.text != want {
		t.Errorf("compat: %q, want %q", r.text, want)
	}
}

// TestToolErrorsLeakNoInternals: a panic in the method is "internal error", as the chain answers Connect.
func TestToolErrorsLeakNoInternals(t *testing.T) {
	e := newEnv(t, envOptions{})
	token, _ := e.pat(t, e.localUser(t, "reader-four", "reader"), "reports.read")
	e.svc.PanicOn(listProcedure)
	if r := e.listReports(t, token); !r.isError || r.text != "internal: internal error" {
		t.Fatalf("got %+v", r)
	}
}

// TestInternalTokenRefusedOnMCPListener: the internal service token is no credential on the MCP listener.
func TestInternalTokenRefusedOnMCPListener(t *testing.T) {
	e := newEnv(t, envOptions{})
	r := e.listReports(t, internalToken)
	if r.status != http.StatusUnauthorized || !strings.Contains(r.header.Get("WWW-Authenticate"), `error="invalid_token"`) {
		t.Fatalf("status %d, challenge %q", r.status, r.header.Get("WWW-Authenticate"))
	}
	// Dispatched directly behind the MCP chain, it is refused too.
	_, err := ConnectDispatcher(e.connect).Dispatch(context.Background(), listProcedure,
		http.Header{"Authorization": {"Bearer " + internalToken}}, json.RawMessage(`{"limit":10}`))
	if connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("dispatch with the internal token: %v", err)
	}
	if n := e.svc.Calls(listProcedure); n != 0 {
		t.Fatalf("the method ran %d times", n)
	}
}

// TestBearerTokenIsNeverTheInternalCaller: an access token on the internal listener is refused.
func TestBearerTokenIsNeverTheInternalCaller(t *testing.T) {
	e := newEnv(t, envOptions{})
	token, _ := e.pat(t, e.localUser(t, "reader-five", "reader"), "reports.read")
	client := refv1connect.NewReportServiceClient(http.DefaultClient, e.internal.URL)
	for _, call := range []func() error{
		func() error {
			req := connect.NewRequest(&refv1.ListReportsRequest{Limit: 10})
			req.Header().Set("Authorization", "Bearer "+token)
			_, err := client.ListReports(context.Background(), req)
			return err
		},
		func() error {
			req := connect.NewRequest(&refv1.PurgeReportsRequest{OlderThanDays: 1})
			req.Header().Set("Authorization", "Bearer "+token)
			_, err := client.PurgeReports(context.Background(), req)
			return err
		},
	} {
		if err := call(); connect.CodeOf(err) != connect.CodeUnauthenticated {
			t.Fatalf("an access token on the internal listener: %v, want unauthenticated", err)
		}
	}
	if e.svc.Calls(listProcedure)+e.svc.Calls(refv1connect.ReportServicePurgeReportsProcedure) != 0 {
		t.Fatal("a method ran")
	}
}

// TestMCPCannotManageUsersOrMintTokens: behind the MCP listener only tool methods have a rule, so the
// kit's admin and token services refuse even an administrator's token carrying users.manage.
func TestMCPCannotManageUsersOrMintTokens(t *testing.T) {
	e := newEnv(t, envOptions{})
	token, _ := e.pat(t, e.localUser(t, "admin-two", "admin"), "users.manage", "reports.read")
	d := ConnectDispatcher(e.connect)
	h := http.Header{"Authorization": {"Bearer " + token}}
	for _, procedure := range []string{
		identityv1connect.AdminServiceCreateUserProcedure,
		identityv1connect.AdminServiceAssignRoleProcedure,
		identityv1connect.AdminServiceListUsersProcedure,
		identityv1connect.AccessTokenServiceCreateTokenProcedure,
		identityv1connect.AccessTokenServiceListTokensProcedure,
	} {
		_, err := d.Dispatch(context.Background(), procedure, h, json.RawMessage(`{}`))
		if connect.CodeOf(err) != connect.CodePermissionDenied {
			t.Errorf("%s behind the MCP chain: %v, want permission_denied", procedure, err)
		}
	}
	if _, err := Methods(identityv1.Methods, []Tool{{Name: "create_token", Method: identityv1connect.AccessTokenServiceCreateTokenProcedure}}); err == nil {
		t.Fatal("a kit service method was accepted as a tool")
	}
	var users int
	if err := e.db.Reader().QueryRow(`SELECT count(*) FROM users`).Scan(&users); err != nil || users != 1 {
		t.Fatalf("users %d, err %v", users, err)
	}
}

func TestMissingCredentials401(t *testing.T) {
	e := newEnv(t, envOptions{})
	r := e.listReports(t, "")
	if r.status != http.StatusUnauthorized || r.header.Get("WWW-Authenticate") != "Bearer" {
		t.Fatalf("status %d, challenge %q", r.status, r.header.Get("WWW-Authenticate"))
	}
}

func TestBodyOverTheCapRefused(t *testing.T) {
	e := newEnv(t, envOptions{})
	token, _ := e.pat(t, e.localUser(t, "reader-six", "reader"), "reports.read")
	body := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list_reports","arguments":{"limit":10,"titleContains":"` +
		strings.Repeat("x", MaxBodyBytes) + `"}}}`
	req, _ := http.NewRequest(http.MethodPost, e.mcp.URL+"/mcp", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("status %d, want 413", res.StatusCode)
	}
}

// TestHealthzNeedsNoCredential: the MCP listener's /healthz answers without a token, in health.Handler's bytes.
func TestHealthzNeedsNoCredential(t *testing.T) {
	e := newEnv(t, envOptions{oauth: true})
	res, err := http.Get(e.mcp.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK || string(body) != `{"status":"ok"}`+"\n" || res.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("status %d, type %q, body %q", res.StatusCode, res.Header.Get("Content-Type"), body)
	}
	if res.Header.Get("WWW-Authenticate") != "" {
		t.Fatal("/healthz sent a challenge")
	}

	failing := health.Check{Name: "store", Func: func(context.Context) error { return errors.New("down") }}
	srv := httptest.NewServer(Guard{Health: health.Handler(failing)}.Handler(http.NotFoundHandler()))
	t.Cleanup(srv.Close)
	res, err = http.Get(srv.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(res.Body)
	_ = res.Body.Close()
	if res.StatusCode != http.StatusServiceUnavailable || string(body) != `{"failed":["store"],"status":"failing"}`+"\n" {
		t.Fatalf("a failing store: status %d, body %q", res.StatusCode, body)
	}
}

// TestOnlyMCPMetadataAndHealthzAreServed: besides /mcp, only GET of the metadata and of /healthz is answered.
func TestOnlyMCPMetadataAndHealthzAreServed(t *testing.T) {
	e := newEnv(t, envOptions{oauth: true, acceptPATs: true})
	token, _ := e.pat(t, e.localUser(t, "reader-seven", "reader"), "reports.read")
	do := func(method, p string) int {
		req, _ := http.NewRequest(method, e.mcp.URL+p, bytes.NewReader([]byte(`{"limit":10}`)))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, res.Body)
		_ = res.Body.Close()
		return res.StatusCode
	}
	for _, p := range []string{"/healthz", "/.well-known/oauth-protected-resource/mcp"} {
		if s := do(http.MethodGet, p); s != http.StatusOK {
			t.Errorf("GET %s: status %d, want 200", p, s)
		}
		if s := do(http.MethodPost, p); s != http.StatusMethodNotAllowed {
			t.Errorf("POST %s: status %d, want 405", p, s)
		}
	}
	for _, p := range []string{listProcedure, "/", "/mcp/x", "/healthz/x", "/healthz/api", "/.well-known/oauth-protected-resource"} {
		for _, m := range []string{http.MethodGet, http.MethodPost} {
			if s := do(m, p); s != http.StatusNotFound {
				t.Errorf("%s %s: status %d, want 404", m, p, s)
			}
		}
	}
	if n := e.svc.Calls(listProcedure); n != 0 {
		t.Fatalf("the method ran %d times", n)
	}
}

// holder serves /hold until release is closed, telling entered of each request; any other path answers 200 at once.
func holder(entered chan<- struct{}, release <-chan struct{}) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/hold" {
			entered <- struct{}{}
			<-release
		}
		w.WriteHeader(http.StatusOK)
	})
}

// hold starts n requests to /hold and returns once all n are in flight; their results arrive on the channel.
func hold(t *testing.T, url string, n int, entered <-chan struct{}) <-chan int {
	t.Helper()
	done := make(chan int, n)
	for range n {
		go func() {
			res, err := http.Get(url + "/hold")
			if err != nil {
				done <- 0
				return
			}
			_, _ = io.Copy(io.Discard, res.Body)
			_ = res.Body.Close()
			done <- res.StatusCode
		}()
	}
	for range n {
		select {
		case <-entered:
		case <-time.After(10 * time.Second):
			t.Fatal("the held requests did not all arrive")
		}
	}
	return done
}

// TestConnectionCapAnswersPlainText503: with 2 requests in flight, a third, /healthz included, gets uvicorn
// limit_concurrency's 503; once one finishes, requests are served again.
func TestConnectionCapAnswersPlainText503(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	srv := httptest.NewServer(Cap(holder(entered, release), 2))
	t.Cleanup(srv.Close)
	done := hold(t, srv.URL, 2, entered)

	for _, p := range []string{"/healthz", "/.well-known/oauth-protected-resource/mcp", "/mcp"} {
		res, err := http.Get(srv.URL + p)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(res.Body)
		_ = res.Body.Close()
		if res.StatusCode != http.StatusServiceUnavailable || string(body) != "Service Unavailable" ||
			res.Header.Get("Content-Type") != "text/plain; charset=utf-8" || res.ContentLength != 19 || !res.Close {
			t.Fatalf("%s above the cap: status %d, type %q, length %d, close %t, body %q", p, res.StatusCode,
				res.Header.Get("Content-Type"), res.ContentLength, res.Close, body)
		}
	}

	close(release)
	for range 2 {
		if s := <-done; s != http.StatusOK {
			t.Fatalf("a held request got %d", s)
		}
	}
	res, err := http.Get(srv.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("below the cap again: status %d", res.StatusCode)
	}
}

// idle opens n connections to url that send nothing, as record.py holds them; the test's end closes them.
func idle(t *testing.T, url string, n int) []net.Conn {
	t.Helper()
	var conns []net.Conn
	for range n {
		c, err := net.Dial("tcp", strings.TrimPrefix(url, "http://"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = c.Close() })
		conns = append(conns, c)
	}
	return conns
}

// TestConnectionCapCountsOpenConnections: with ConnectionCap, the compat wire's, a request is refused as uvicorn's
// limit_concurrency refuses it, while the server holds limit open connections, the request's own included: with
// limit−1 idle connections it gets the 503, with limit−2 it is served, and a closed connection frees its place. Cap
// alone, the connect wire's, counts only requests in flight and serves it however many connections are idle.
func TestConnectionCapCountsOpenConnections(t *testing.T) {
	const limit = 4
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	get := func(url string) (int, *http.Response, string) {
		t.Helper()
		res, err := (&http.Client{Transport: &http.Transport{}}).Get(url + "/mcp")
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(res.Body)
		_ = res.Body.Close()
		return res.StatusCode, res, string(body)
	}
	for _, c := range []struct {
		compat     bool
		idle, want int
	}{
		{true, limit - 2, http.StatusOK},
		{true, limit - 1, http.StatusServiceUnavailable},
		{false, limit - 1, http.StatusOK},
		{false, 2 * limit, http.StatusOK},
	} {
		srv := httptest.NewUnstartedServer(Cap(ok, limit))
		if c.compat {
			ConnectionCap(srv.Config, limit)
		}
		srv.Start()
		t.Cleanup(srv.Close)
		conns := idle(t, srv.URL, c.idle)
		status, res, body := get(srv.URL)
		if status != c.want {
			t.Fatalf("compat %t, limit %d, %d idle connections: status %d, want %d", c.compat, limit, c.idle, status, c.want)
		}
		if status != http.StatusServiceUnavailable {
			continue
		}
		if body != "Service Unavailable" || res.Header.Get("Content-Type") != "text/plain; charset=utf-8" ||
			res.ContentLength != 19 || !res.Close {
			t.Fatalf("the 503: type %q, length %d, close %t, body %q", res.Header.Get("Content-Type"), res.ContentLength, res.Close, body)
		}
		_ = conns[0].Close()
		deadline := time.Now().Add(5 * time.Second)
		for status != http.StatusOK && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
			status, _, _ = get(srv.URL)
		}
		if status != http.StatusOK {
			t.Fatalf("after an idle connection closed: status %d", status)
		}
	}
	srv := &http.Server{Handler: ok}
	if ConnectionCap(srv, 0); srv.ConnState != nil {
		t.Fatal("limit 0 counts connections")
	}
}

// TestNoCapByDefault: max 0 is no cap.
func TestNoCapByDefault(t *testing.T) {
	const n = 64
	entered, release := make(chan struct{}), make(chan struct{})
	srv := httptest.NewServer(Cap(holder(entered, release), 0))
	t.Cleanup(srv.Close)
	done := hold(t, srv.URL, n, entered)
	res, err := http.Get(srv.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("with %d requests in flight and no cap: status %d", n, res.StatusCode)
	}
	close(release)
	for range n {
		if s := <-done; s != http.StatusOK {
			t.Fatalf("a held request got %d", s)
		}
	}
}

func TestLoadToolsAndMethods(t *testing.T) {
	tools, err := LoadTools(refv1.MCPTools)
	if err != nil || len(tools) != 2 || tools[0].Method != listProcedure || tools[1].Method != refv1connect.SampleServiceListSampleEventsProcedure {
		t.Fatalf("tools %+v, err %v", tools, err)
	}
	if _, err := LoadTools(refv1.MCPTools, refv1.MCPTools); err == nil || !strings.Contains(err.Error(), "list_reports") {
		t.Fatalf("a tool defined twice: %v", err)
	}
	if _, err := Methods(refv1.Methods, []Tool{{Name: "update_report", Method: refv1connect.ReportServiceUpdateReportProcedure}}); err == nil {
		t.Fatal("a method without the mcp_tool option was accepted")
	}
	m, err := Methods(refv1.Methods, tools)
	if err != nil || len(m) != 2 || m[listProcedure].Permission != refv1.PermReportRead {
		t.Fatalf("methods %v, err %v", m, err)
	}
}

// TestLoadToolsReadsCompatFields: a list generated under mcp_wire=compat loads with its output schema and field info.
func TestLoadToolsReadsCompatFields(t *testing.T) {
	list := `[{"name":"get","description":"Get.","method":"/x.v1.S/Get","input_schema":{"type":"object"},
		"output_schema":{"type":"object","title":"GetResponse"},
		"fields":[{"field":"x.v1.GetResponse.seq","presence":"ALWAYS","int64":true},
			{"field":"x.v1.GetResponse.payload","presence":"OMIT_UNSET","raw_json":true}]}]`
	tools, err := LoadTools([]byte(list))
	if err != nil {
		t.Fatal(err)
	}
	want := []FieldInfo{
		{Field: "x.v1.GetResponse.seq", Presence: "ALWAYS", Int64: true},
		{Field: "x.v1.GetResponse.payload", Presence: "OMIT_UNSET", RawJSON: true},
	}
	if string(tools[0].OutputSchema) != `{"type":"object","title":"GetResponse"}` || !slices.Equal(tools[0].Fields, want) {
		t.Fatalf("tool %+v", tools[0])
	}
}

func TestNewGuardFollowsTheIdentitySources(t *testing.T) {
	db, roles := kittest.OpenWith(t, kittest.AdminRolesYAML)
	sso := Settings{OAuthIssuer: "https://auth.example", OAuthResource: "https://ref.example/mcp"}
	kinds := func(g Guard) []string {
		var out []string
		for _, a := range g.Authenticators {
			switch a.(type) {
			case *OAuthVerifier:
				out = append(out, "oauth")
			case *PATVerifier:
				out = append(out, "pat")
			}
		}
		return out
	}
	for _, c := range []struct {
		sources []string
		s       Settings
		want    []string
	}{
		{[]string{"local"}, Settings{}, []string{"pat"}},
		{[]string{"sso"}, sso, []string{"oauth"}},
		{[]string{"local", "sso"}, sso, []string{"oauth"}},
		{[]string{"sso"}, Settings{OAuthIssuer: sso.OAuthIssuer, OAuthResource: sso.OAuthResource, AcceptAccessTokens: true}, []string{"oauth", "pat"}},
		// Plain http only on a loopback host, as the UI's relying party allows: a test's stub provider.
		{[]string{"sso"}, Settings{OAuthIssuer: "http://127.0.0.1:13001", OAuthResource: sso.OAuthResource}, []string{"oauth"}},
		{[]string{"sso"}, Settings{OAuthIssuer: "http://localhost:13001", OAuthResource: sso.OAuthResource}, []string{"oauth"}},
	} {
		g, err := NewGuard(c.sources, c.s, "", db, roles, tenant, nil)
		if err != nil {
			t.Fatalf("%v: %v", c.sources, err)
		}
		if got := kinds(g); !slices.Equal(got, c.want) || (g.OAuth != nil) != slices.Contains(c.want, "oauth") {
			t.Errorf("%v %+v: authenticators %v, want %v", c.sources, c.s, got, c.want)
		}
	}
	const secretish = "do-not-echo-this-value"
	for _, c := range []struct {
		sources []string
		s       Settings
		names   string
	}{
		{[]string{"sso"}, Settings{OAuthResource: sso.OAuthResource}, "MCP_OAUTH_ISSUER"},
		{[]string{"sso"}, Settings{OAuthIssuer: "http://" + secretish, OAuthResource: sso.OAuthResource}, "MCP_OAUTH_ISSUER"},
		{[]string{"sso"}, Settings{OAuthIssuer: "http://127.0.0.1.nip.io", OAuthResource: sso.OAuthResource}, "MCP_OAUTH_ISSUER"},
		{[]string{"sso"}, Settings{OAuthIssuer: sso.OAuthIssuer + "/", OAuthResource: sso.OAuthResource}, "MCP_OAUTH_ISSUER"},
		{[]string{"sso"}, Settings{OAuthIssuer: sso.OAuthIssuer}, "MCP_OAUTH_RESOURCE"},
		{[]string{"sso"}, Settings{OAuthIssuer: sso.OAuthIssuer, OAuthResource: "https://" + secretish + "/other"}, "MCP_OAUTH_RESOURCE"},
		{[]string{"local"}, Settings{OAuthIssuer: "https://" + secretish}, "MCP_OAUTH_ISSUER"},
		{[]string{"local"}, Settings{AcceptAccessTokens: true}, "MCP_ACCEPT_ACCESS_TOKENS"},
	} {
		_, err := NewGuard(c.sources, c.s, "", db, roles, tenant, nil)
		if err == nil || !strings.Contains(err.Error(), c.names) || strings.Contains(err.Error(), secretish) {
			t.Errorf("%v %+v: err %v, want one naming %s without the value", c.sources, c.s, err, c.names)
		}
	}
}

func TestDispatchForwardsOnlyTheCredential(t *testing.T) {
	var got http.Header
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Clone()
		_, _ = w.Write([]byte(`{}`))
	})
	in := http.Header{"Authorization": {"Bearer x"}, "Cookie": {"authelia_session=y"}, "X-Session-Token": {"z"}, "X-Trace-Id": {"t1"}}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err := ConnectDispatcher(h).Dispatch(ctx, listProcedure, in, nil); err != nil {
		t.Fatal(err)
	}
	if got.Get("Authorization") != "Bearer x" || got.Get("X-Trace-Id") != "t1" || got.Get("Cookie") != "" || got.Get(rpc.SessionHeader) != "" {
		t.Fatalf("forwarded %v", got)
	}
}

// spy records each dispatched call's arguments and answers {}.
type spy struct {
	mu    sync.Mutex
	calls []string
}

func (s *spy) Dispatch(_ context.Context, _ string, _ http.Header, request json.RawMessage) (json.RawMessage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, string(request))
	return json.RawMessage(`{}`), nil
}

func (s *spy) Calls() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.calls)
}

// int64Tool's schema is protoc-gen-tenantkit's for one int64 field n; bounded's maximum is 2^53, where float64 stops
// telling integers apart.
var (
	int64Tool = Tool{Name: "count", Method: "/x.v1.S/Count", InputSchema: json.RawMessage(
		`{"type":"object","additionalProperties":false,"properties":{"n":{"type":"integer","minimum":-9223372036854775808,"maximum":9223372036854775807}}}`)}
	boundedTool = Tool{Name: "bounded", Method: "/x.v1.S/Bounded", InputSchema: json.RawMessage(
		`{"type":"object","additionalProperties":false,"properties":{"n":{"type":"integer","maximum":9007199254740992}}}`)}
)

// spyServer serves tools (refsvc's when none) without a guard, dispatching to a spy.
func spyServer(t *testing.T, tools ...Tool) (string, *spy) {
	t.Helper()
	if len(tools) == 0 {
		var err error
		if tools, err = LoadTools(refv1.MCPTools); err != nil {
			t.Fatal(err)
		}
	}
	d := &spy{}
	h, err := NewServer(tools, d)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv.URL, d
}

// callTool calls tool name with the raw JSON arguments args (none when empty) and returns the result's isError and
// text, and the whole answer.
func callTool(t *testing.T, url, name, args string) (bool, string, []byte) {
	t.Helper()
	params := `{"name":` + strconv.Quote(name)
	if args != "" {
		params += `,"arguments":` + args
	}
	body := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":` + params + `}}`
	req, err := http.NewRequest(http.MethodPost, url+"/mcp", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	var msg struct {
		Result struct {
			IsError bool `json:"isError"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}
	if res.StatusCode != http.StatusOK || json.Unmarshal(raw, &msg) != nil || len(msg.Result.Content) != 1 {
		t.Fatalf("tools/call %s %s: status %d, %s", name, args, res.StatusCode, raw)
	}
	return msg.Result.IsError, msg.Result.Content[0].Text, raw
}

func TestUnknownArgumentRefusedBeforeDispatch(t *testing.T) {
	url, d := spyServer(t)
	for args, want := range map[string]string{
		`{"limit":10,"color":"red"}`:            `invalid_argument: unknown argument "color"`,
		`{"limit":10,"zeta":1,"alpha":[1,2]}`:   `invalid_argument: unknown argument "alpha"`,
		`{"limit":10,"title_contains":"camel"}`: `invalid_argument: unknown argument "title_contains"`,
	} {
		if isError, text, raw := callTool(t, url, "list_reports", args); !isError || text != want {
			t.Errorf("%s: isError %t, text %q, want %q\n%s", args, isError, text, want, raw)
		}
	}
	if calls := d.Calls(); len(calls) != 0 {
		t.Fatalf("dispatched %v", calls)
	}
}

func TestQuotedIntegerRefused(t *testing.T) {
	url, d := spyServer(t)
	if isError, text, _ := callTool(t, url, "list_reports", `{"limit":"10"}`); !isError || text != `invalid_argument: argument "limit": want integer, got string` {
		t.Errorf("quoted int32: isError %t, text %q", isError, text)
	}
	url64, d64 := spyServer(t, int64Tool)
	if isError, text, _ := callTool(t, url64, "count", `{"n":"5"}`); !isError || text != `invalid_argument: argument "n": want integer, got string` {
		t.Errorf("quoted int64: isError %t, text %q", isError, text)
	}
	if calls := append(d.Calls(), d64.Calls()...); len(calls) != 0 {
		t.Fatalf("dispatched %v", calls)
	}
}

func TestInt64BoundsHold(t *testing.T) {
	url, d := spyServer(t, int64Tool, boundedTool)
	for _, c := range []struct{ tool, args, refusal string }{
		{"count", `{"n":9223372036854775807}`, ""},
		{"count", `{"n":-9223372036854775808}`, ""},
		{"count", `{"n":9223372036854775808}`, `invalid_argument: argument "n": fails the input schema's maximum`},
		{"count", `{"n":-9223372036854775809}`, `invalid_argument: argument "n": fails the input schema's minimum`},
		{"count", `{"n":9007199254740993}`, ""},
		{"bounded", `{"n":9007199254740992}`, ""},
		// As float64 this is 2^53, inside the bound.
		{"bounded", `{"n":9007199254740993}`, `invalid_argument: argument "n": fails the input schema's maximum`},
	} {
		before := len(d.Calls())
		isError, text, raw := callTool(t, url, c.tool, c.args)
		calls := d.Calls()
		switch {
		case c.refusal != "" && (!isError || text != c.refusal || len(calls) != before):
			t.Errorf("%s %s: isError %t, text %q, want %q and no dispatch\n%s", c.tool, c.args, isError, text, c.refusal, raw)
		case c.refusal == "" && (isError || len(calls) != before+1 || calls[before] != c.args):
			t.Errorf("%s %s: isError %t, text %q, dispatched %v; want the arguments dispatched byte for byte", c.tool, c.args, isError, text, calls[before:])
		}
	}
}

func TestValidArgumentsDispatch(t *testing.T) {
	url, d := spyServer(t)
	args := `{"limit":10,"titleContains":"q"}`
	if isError, text, raw := callTool(t, url, "list_reports", args); isError || text != "{}" {
		t.Fatalf("isError %t, text %q\n%s", isError, text, raw)
	}
	url64, d64 := spyServer(t, int64Tool)
	for _, a := range []string{"", "{}"} {
		if isError, text, _ := callTool(t, url64, "count", a); isError {
			t.Fatalf("arguments %q: %q", a, text)
		}
	}
	if calls := d.Calls(); !slices.Equal(calls, []string{args}) {
		t.Fatalf("dispatched %v, want %v", calls, []string{args})
	}
	if calls := d64.Calls(); len(calls) != 2 {
		t.Fatalf("absent and empty arguments: dispatched %v", calls)
	}
}

func TestUncompilableSchemaRefusedAtStart(t *testing.T) {
	for _, schema := range []string{
		`{"type":"object","properties":{"n":{"type":"integr"}}}`,
		`{"type":"object","properties":{"n":{"type":"integer","minimum":"1"}}}`,
		`{"type":"object","properties":{"s":{"type":"string","pattern":"("}}}`,
	} {
		h, err := NewServer([]Tool{int64Tool, {Name: "broken", Method: "/x.v1.S/Broken", InputSchema: json.RawMessage(schema)}}, &spy{})
		if err == nil || h != nil || !strings.Contains(err.Error(), `tool "broken"`) {
			t.Errorf("%s: handler %v, error %v; want an error naming the tool", schema, h, err)
		}
	}
}

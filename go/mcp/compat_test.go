package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/encoding/protojson"

	compatRef "github.com/davcs86/homelab-tenant-kit/go/internal/refsvc/gen/compat/ref/v1"
	compatDict "github.com/davcs86/homelab-tenant-kit/go/internal/refsvc/gen/compat/refcompat/v1"
	refv1 "github.com/davcs86/homelab-tenant-kit/go/internal/refsvc/gen/ref/v1"
)

// golden is one exchange tools/mcp-golden/record.py recorded from MCP Python SDK 2.3.0.
type golden struct {
	Request struct {
		Method, Path, Auth, Body string
		Headers                  map[string]string
		HeldConnections          int `json:"held_connections"` // idle connections open while it is sent
	}
	Response struct {
		Status  int
		Headers map[string]string
		Body    string
	}
}

// goldenHeaders are the response headers record.py keeps.
var goldenHeaders = []string{"Content-Type", "WWW-Authenticate", "Connection", "Cache-Control", "Vary"}

// recordMaxConnections is record.py's MAX_CONNECTIONS, server.py's limit_concurrency.
const recordMaxConnections = 8

// goldenIssuer is server.py's issuer, which the metadata names; the test's stub issuer stands in for it.
const goldenIssuer = "https://issuer.ref.example"

// kitText replaces pydantic's text where spec §4.3.3 says validation failures read the kit's.
var kitText = map[string]string{
	"call_invalid_argument": `Error executing tool list_sample_events: INVALID_ARGUMENT: argument "after_seq": want integer, got string`,
}

// TestCompatReproducesGoldens: under compat, each recorded request gets the recorded status, headers and body.
func TestCompatReproducesGoldens(t *testing.T) {
	e := newEnv(t, envOptions{oauth: true, advertised: []string{"openid", "profile"}, compat: true})
	var down *env
	capped := httptest.NewUnstartedServer(Cap(e.mcp.Config.Handler, recordMaxConnections))
	ConnectionCap(capped.Config, recordMaxConnections)
	capped.Start()
	t.Cleanup(capped.Close)

	groups, err := os.ReadDir("testdata/compat")
	if err != nil || len(groups) != 6 {
		t.Fatalf("goldens: %v, %d groups; want 5 protocol versions and http", err, len(groups))
	}
	for _, g := range groups {
		cases, err := os.ReadDir(filepath.Join("testdata/compat", g.Name()))
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range cases {
			name := strings.TrimSuffix(c.Name(), ".json")
			t.Run(g.Name()+"/"+name, func(t *testing.T) {
				raw, err := os.ReadFile(filepath.Join("testdata/compat", g.Name(), c.Name()))
				if err != nil {
					t.Fatal(err)
				}
				var gold golden
				if err := json.Unmarshal(raw, &gold); err != nil {
					t.Fatal(err)
				}
				target, issuer := e.mcp.URL, e.issuer
				switch {
				case name == "connection_cap":
					target = capped.URL
					idle(t, capped.URL, gold.Request.HeldConnections)
				case gold.Request.Auth == "down":
					if down == nil {
						down = newEnv(t, envOptions{oauth: true, advertised: []string{"openid", "profile"}, compat: true})
						down.issuer.setDown(true)
					}
					target, issuer = down.mcp.URL, down.issuer
				}
				req, err := http.NewRequest(gold.Request.Method, target+gold.Request.Path, strings.NewReader(gold.Request.Body))
				if err != nil {
					t.Fatal(err)
				}
				for k, v := range gold.Request.Headers {
					req.Header.Set(k, v)
				}
				ok := "Bearer " + issuer.token("sub-golden", named("golden"))
				switch gold.Request.Auth {
				case "ok", "down":
					req.Header.Set("Authorization", ok)
				case "repeated":
					req.Header["Authorization"] = []string{ok, ok}
				case "noscope":
					req.Header.Set("Authorization", "Bearer "+issuer.token("sub-golden", func(_, c map[string]any) { c["scp"] = []string{tenant} }))
				case "basic":
					req.Header.Set("Authorization", "Basic c2FtcGxl")
				case "invalid":
					req.Header.Set("Authorization", "Bearer not-a-valid-token")
				case "lowercase":
					req.Header.Set("Authorization", "bearer "+issuer.token("sub-golden", named("golden")))
				case "none":
				default:
					t.Fatalf("unknown auth %q", gold.Request.Auth)
				}
				res, err := http.DefaultClient.Do(req)
				if err != nil {
					t.Fatal(err)
				}
				body, _ := io.ReadAll(res.Body)
				_ = res.Body.Close()

				want := strings.ReplaceAll(gold.Response.Body, goldenIssuer, issuer.URL())
				if kit, ok := kitText[name]; ok {
					st := pyStyle{repr: g.Name() == modernVersion, ascii: g.Name() == modernVersion}
					var msg struct {
						Result struct{ Content []struct{ Text string } }
					}
					if err := json.Unmarshal([]byte(want), &msg); err != nil || len(msg.Result.Content) != 1 {
						t.Fatalf("golden %s: %v", name, err)
					}
					want = strings.Replace(want, string(appendPy(nil, msg.Result.Content[0].Text, st, 0)), string(appendPy(nil, kit, st, 0)), 1)
				}
				if res.StatusCode != gold.Response.Status || string(body) != want {
					t.Errorf("status %d, want %d\n got: %s\nwant: %s", res.StatusCode, gold.Response.Status, body, want)
				}
				for _, h := range goldenHeaders {
					got := res.Header.Get(h)
					if h == "Connection" && res.Close {
						// net/http's client reads Connection: close into res.Close.
						got = "close"
					}
					if want := gold.Response.Headers[strings.ToLower(h)]; got != want {
						t.Errorf("%s %q, want %q", h, got, want)
					}
				}
			})
		}
	}
}

// TestCompatRefusesUnknownArgumentBeforeDispatch: compat's advertised schema is pydantic's, which allows unknown
// arguments; its validator still refuses them, and quoted integers, before any dispatch.
func TestCompatRefusesUnknownArgumentBeforeDispatch(t *testing.T) {
	tools, err := LoadTools(compatRef.MCPTools)
	if err != nil {
		t.Fatal(err)
	}
	d := &spy{}
	h, err := NewServer(tools, d, WithCompat(Compat{ServerName: "hooks-mcp"}))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	for args, want := range map[string]string{
		`{"id":"s1","color":"red"}`:   `Error executing tool list_sample_events: INVALID_ARGUMENT: unknown argument "color"`,
		`{"id":"s1","after_seq":"5"}`: `Error executing tool list_sample_events: INVALID_ARGUMENT: argument "after_seq": want integer, got string`,
	} {
		if isError, text, raw := callTool(t, srv.URL, "list_sample_events", args); !isError || text != want {
			t.Errorf("%s: isError %t, text %q, want %q\n%s", args, isError, text, want, raw)
		}
	}
	if calls := d.Calls(); len(calls) != 0 {
		t.Fatalf("dispatched %v", calls)
	}
}

// TestCompatRefusesOutOfRangeIntegers: compat advertises pydantic's schema, which bounds no integer, but validates
// against one that keeps each integer kind's bounds (OQ-4): an argument out of range is refused before dispatch in the
// kit's text, as connect's TestInt64BoundsHold words it, naming the argument and never its value, a Go type or
// protobuf's text, which varies across builds.
func TestCompatRefusesOutOfRangeIntegers(t *testing.T) {
	tools, err := LoadTools(compatRef.MCPTools, compatDict.MCPTools)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range tools {
		if strings.Contains(string(tool.InputSchema), "maximum") || strings.Contains(string(tool.InputSchema), "minimum") {
			t.Fatalf("%s: the advertised schema is no longer pydantic's: %s", tool.Name, tool.InputSchema)
		}
	}
	d := &spy{}
	h, err := NewServer(tools, d, WithCompat(Compat{ServerName: "hooks-mcp"}))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	const maxArg = `Error executing tool %s: INVALID_ARGUMENT: argument "%s": fails the input schema's maximum`
	const minArg = `Error executing tool %s: INVALID_ARGUMENT: argument "%s": fails the input schema's minimum`
	for _, c := range []struct{ tool, args, refusal string }{
		{"list_sample_events", `{"id":"s1","after_seq":9223372036854775807}`, ""},
		{"list_sample_events", `{"id":"s1","after_seq":-9223372036854775808}`, ""},
		{"list_sample_events", `{"id":"s1","after_seq":1180591620717411303424}`, fmt.Sprintf(maxArg, "list_sample_events", "after_seq")},
		{"list_sample_events", `{"id":"s1","after_seq":9223372036854775808}`, fmt.Sprintf(maxArg, "list_sample_events", "after_seq")},
		{"list_sample_events", `{"id":"s1","after_seq":-9223372036854775809}`, fmt.Sprintf(minArg, "list_sample_events", "after_seq")},
		{"page_sample_events", `{"id":"s1","page_size":2147483647}`, ""},
		{"page_sample_events", `{"id":"s1","page_size":2147483648}`, fmt.Sprintf(maxArg, "page_sample_events", "page_size")},
		{"page_sample_events", `{"id":"s1","page_size":-2147483649}`, fmt.Sprintf(minArg, "page_sample_events", "page_size")},
	} {
		before := len(d.Calls())
		isError, text, raw := callTool(t, srv.URL, c.tool, c.args)
		calls := d.Calls()
		switch {
		case c.refusal != "" && (!isError || text != c.refusal || len(calls) != before):
			t.Errorf("%s %s: isError %t, text %q, want %q and no dispatch\n%s", c.tool, c.args, isError, text, c.refusal, raw)
		case c.refusal == "" && (isError || len(calls) != before+1):
			t.Errorf("%s %s: isError %t, text %q; want it dispatched", c.tool, c.args, isError, text)
		}
	}

	// Through the chain to the service, as webhooks-mcp's list_events_huge_after_seq golden sends it.
	e := newEnv(t, envOptions{oauth: true, compat: true})
	r := e.rpc(t, e.issuer.token("sub-golden", named("golden")), "tools/call", map[string]any{
		"name": "list_sample_events", "arguments": json.RawMessage(`{"id":"s1","after_seq":1180591620717411303424}`),
	})
	if want := fmt.Sprintf(maxArg, "list_sample_events", "after_seq"); !r.isError || r.text != want {
		t.Errorf("through the chain: isError %t, text %q, want %q", r.isError, r.text, want)
	}
	for _, leak := range []string{"proto:", "unmarshal", "*", "ListSampleEventsRequest", "1180591620717411303424"} {
		if strings.Contains(r.text, leak) {
			t.Errorf("the refusal holds %q: %q", leak, r.text)
		}
	}
}

// TestCompatPyDefaultInSchemaAndFilled: a py_default is the schema's default, and an absent argument takes it before
// validation and dispatch; an explicit 0 is dispatched as 0.
func TestCompatPyDefaultInSchemaAndFilled(t *testing.T) {
	tools, err := LoadTools(compatDict.MCPTools)
	if err != nil || len(tools) != 1 {
		t.Fatalf("tools %+v, %v", tools, err)
	}
	var schema struct {
		Properties map[string]struct {
			Default json.RawMessage `json:"default"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(tools[0].InputSchema, &schema); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"after_seq": "0", "page_size": "2", "timeout_s": "25"} {
		if got := string(schema.Properties[name].Default); got != want {
			t.Errorf("%s: default %s, want %s", name, got, want)
		}
	}
	d := &spy{}
	h, err := NewServer(tools, d, WithCompat(Compat{ServerName: "hooks-mcp"}))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	for args, want := range map[string]map[string]any{
		`{"id":"s1"}`: {"id": "s1", "after_seq": 0.0, "page_size": 2.0, "timeout_s": 25.0},
		`{"id":"s1","page_size":0,"timeout_s":0}`:   {"id": "s1", "after_seq": 0.0, "page_size": 0.0, "timeout_s": 0.0},
		`{"id":"s1","after_seq":7,"timeout_s":1.5}`: {"id": "s1", "after_seq": 7.0, "page_size": 2.0, "timeout_s": 1.5},
	} {
		before := len(d.Calls())
		if isError, text, raw := callTool(t, srv.URL, "page_sample_events", args); isError {
			t.Fatalf("%s: %s\n%s", args, text, raw)
		}
		calls := d.Calls()
		var got map[string]any
		if len(calls) != before+1 || json.Unmarshal([]byte(calls[before]), &got) != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: dispatched %v, want %v", args, calls[before:], want)
		}
	}
	// A wrong type is refused, not replaced by the default.
	if isError, text, _ := callTool(t, srv.URL, "page_sample_events", `{"id":"s1","page_size":null}`); !isError ||
		text != `Error executing tool page_sample_events: INVALID_ARGUMENT: argument "page_size": want integer, got null` {
		t.Errorf("null page_size: isError %t, text %q", isError, text)
	}
}

// TestCompatMetadataBytesAndHeaders: under compat the protected-resource metadata is pydantic's, keys in the model's
// order, with the SDK's Cache-Control and Vary; the connect wire's sets neither.
func TestCompatMetadataBytesAndHeaders(t *testing.T) {
	compat := newEnv(t, envOptions{oauth: true, advertised: []string{"openid", "profile"}, compat: true})
	connect := newEnv(t, envOptions{oauth: true, advertised: []string{"openid", "profile"}})
	for _, c := range []struct {
		e                 *env
		body, cache, vary string
	}{
		{compat, `{"resource":"https://ref.example/mcp","authorization_servers":["` + compat.issuer.URL() + `"],` +
			`"scopes_supported":["ref","groups","reports.read","reports.write","users.manage","users.read","openid","profile"],` +
			`"bearer_methods_supported":["header"]}`, "public, max-age=3600", "Origin"},
		{connect, `{"authorization_servers":["` + connect.issuer.URL() + `"],"bearer_methods_supported":["header"],` +
			`"resource":"https://ref.example/mcp",` +
			`"scopes_supported":["ref","groups","reports.read","reports.write","users.manage","users.read","openid","profile"]}`, "", ""},
	} {
		res, err := http.Get(c.e.mcp.URL + "/.well-known/oauth-protected-resource/mcp")
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(res.Body)
		_ = res.Body.Close()
		if res.StatusCode != http.StatusOK || string(body) != c.body {
			t.Errorf("status %d\n got: %s\nwant: %s", res.StatusCode, body, c.body)
		}
		for h, want := range map[string]string{"Content-Type": "application/json", "Cache-Control": c.cache, "Vary": c.vary} {
			if got := res.Header.Get(h); got != want {
				t.Errorf("%s %q, want %q", h, got, want)
			}
		}
	}
}

// TestCompatLowercaseBearerRefused: under compat only "Bearer " carries a credential: a valid token after any other
// casing is refused as no credential is, before the issuer is asked; the connect wire still serves it.
func TestCompatLowercaseBearerRefused(t *testing.T) {
	e := newEnv(t, envOptions{oauth: true, compat: true})
	token := e.issuer.token("sub-golden", named("golden"))
	post := func(e *env, auth string) (int, string, string) {
		req, err := http.NewRequest(http.MethodPost, e.mcp.URL+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("Authorization", auth)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(res.Body)
		_ = res.Body.Close()
		return res.StatusCode, res.Header.Get("WWW-Authenticate"), string(body)
	}
	if status, _, body := post(e, "Bearer "+token); status != http.StatusOK {
		t.Fatalf("Bearer: status %d, %s", status, body)
	}
	down := newEnv(t, envOptions{oauth: true, compat: true})
	down.issuer.setDown(true)
	if status, _, body := post(down, "Bearer "+down.issuer.token("sub-golden", named("golden"))); status != http.StatusServiceUnavailable {
		t.Fatalf("Bearer, issuer down: status %d, %s", status, body)
	}
	for _, c := range []struct {
		e     *env
		token string
	}{{e, token}, {down, down.issuer.token("sub-golden", named("golden"))}} {
		for _, scheme := range []string{"bearer ", "BEARER ", "bEaReR "} {
			status, challenge, body := post(c.e, scheme+c.token)
			if status != http.StatusUnauthorized || challenge != "Bearer "+metadataChallenge || body != `{"error":"unauthorized"}` {
				t.Errorf("%q: status %d, challenge %q, body %s", scheme, status, challenge, body)
			}
		}
	}
	connect := newEnv(t, envOptions{oauth: true})
	if status, _, body := post(connect, "bearer "+connect.issuer.token("sub-golden", named("golden"))); status != http.StatusOK {
		t.Errorf("connect, bearer: status %d, %s", status, body)
	}
}

// TestConnectWireUnchanged: without WithCompat the MCP wire is v1.0.0's, byte for byte.
func TestConnectWireUnchanged(t *testing.T) {
	url, _ := spyServer(t)
	for body, want := range map[string]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`: `{"jsonrpc":"2.0","id":1,"result":{"capabilities":{"logging":{},"tools":{"listChanged":true}},"protocolVersion":"2025-11-25","serverInfo":{"name":"tenantkit","version":""}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`:                                                                                         `{"jsonrpc":"2.0","id":2,"result":{"ttlMs":0,"cacheScope":"public","tools":[{"description":"List the reports the caller may see, newest first.","inputSchema":{"additionalProperties":false,"properties":{"limit":{"description":"Maximum number of reports to return.","maximum":100,"minimum":1,"type":"integer"},"titleContains":{"description":"Only reports whose title contains this text.","type":"string"}},"required":["limit"],"type":"object"},"name":"list_reports"},{"description":"List a sample's events after a sequence number.","inputSchema":{"additionalProperties":false,"properties":{"afterSeq":{"description":"Only events whose sequence number is greater.","maximum":9223372036854775807,"minimum":-9223372036854775808,"type":"integer"},"id":{"description":"The sample's id.","minLength":1,"type":"string"}},"required":["id"],"type":"object"},"name":"list_sample_events"}]}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"list_reports","arguments":{"limit":1}}}`:                                            `{"jsonrpc":"2.0","id":3,"result":{"content":[{"type":"text","text":"{}"}]}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"list_reports","arguments":{"limit":"1"}}}`:                                          `{"jsonrpc":"2.0","id":4,"result":{"content":[{"type":"text","text":"invalid_argument: argument \"limit\": want integer, got string"}],"isError":true}}`,
	} {
		req, err := http.NewRequest(http.MethodPost, url+"/mcp", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("Mcp-Protocol-Version", "2025-11-25")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(res.Body)
		_ = res.Body.Close()
		if res.StatusCode != http.StatusOK || string(raw) != want {
			t.Errorf("%s: status %d\n got: %s\nwant: %s", body, res.StatusCode, raw, want)
		}
	}
	e := newEnv(t, envOptions{oauth: true})
	if r := e.rpc(t, "", "tools/list", nil); r.text != `{"error":"unauthorized"}`+"\n" {
		t.Errorf("connect refusal body %q", r.text)
	}
}

// TestPyFloatFormatting: Python's float repr (json.dumps) and pydantic's JSON number form.
func TestPyFloatFormatting(t *testing.T) {
	for _, c := range []struct {
		f              float64
		repr, pydantic string
	}{
		{0, "0.0", "0.0"},
		{math.Copysign(0, -1), "-0.0", "-0.0"},
		{1, "1.0", "1.0"},
		{100, "100.0", "100.0"},
		{-1.5, "-1.5", "-1.5"},
		{0.1, "0.1", "0.1"},
		{0.30000000000000004, "0.30000000000000004", "0.30000000000000004"},
		{123456.789, "123456.789", "123456.789"},
		{1e-4, "0.0001", "0.0001"},
		{2.5e-5, "2.5e-05", "0.000025"},
		{1e-5, "1e-05", "0.00001"},
		{1e-6, "1e-06", "1e-6"},
		{1e-7, "1e-07", "1e-7"},
		{1e15, "1000000000000000.0", "1000000000000000.0"},
		{1.5e15, "1500000000000000.0", "1500000000000000.0"},
		{1e16, "1e+16", "1e+16"},
		{1.5e16, "1.5e+16", "1.5e+16"},
		{1e21, "1e+21", "1e+21"},
		{1e22, "1e+22", "1e+22"},
		{1e100, "1e+100", "1e+100"},
		{5e-324, "5e-324", "5e-324"},
		{math.MaxFloat64, "1.7976931348623157e+308", "1.7976931348623157e+308"},
		{math.Inf(1), "Infinity", "null"},
		{math.Inf(-1), "-Infinity", "null"},
		{math.NaN(), "NaN", "null"},
	} {
		if got := pyFloat(c.f, true); got != c.repr {
			t.Errorf("repr(%v) = %s, want %s", c.f, got, c.repr)
		}
		if got := pyFloat(c.f, false); got != c.pydantic {
			t.Errorf("pydantic(%v) = %s, want %s", c.f, got, c.pydantic)
		}
	}
}

// TestRawJSONPerProtocol: a raw_json field is re-serialized as Python reads and writes it: pydantic's JSON for the
// handshake versions, json.dumps with ASCII escaping for 2026-07-28; the text item is pydantic's, indented.
func TestRawJSONPerProtocol(t *testing.T) {
	stored := `{"v": 1e-7, "s": "é", "n": 12345678901234567890, "d": {"k": 1, "k": 2}, "z": -0}`
	out, err := protojson.Marshal(&refv1.ListSampleEventsResponse{Events: []*refv1.SampleEvent{{Seq: 1, Payload: stored}}})
	if err != nil {
		t.Fatal(err)
	}
	tools, err := LoadTools(compatRef.MCPTools)
	if err != nil {
		t.Fatal(err)
	}
	h, err := NewServer(tools, fixed(out), WithCompat(Compat{ServerName: "hooks-mcp"}))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	text := `{\n  \"events\": [\n    {\n      \"seq\": 1,\n      \"payload\": {\n        \"v\": 1e-7,\n        \"s\": \"%s\",\n        \"n\": 12345678901234567890,\n        \"d\": {\n          \"k\": 2\n        },\n        \"z\": 0\n      },\n      \"source_ip\": null\n    }\n  ],\n  \"next_after_seq\": 0,\n  \"truncated\": false\n}`
	for version, want := range map[string]string{
		"2025-11-25": `{"content":[{"text":"` + strings.Replace(text, "%s", "é", 1) + `","type":"text"}],"isError":false,` +
			`"structuredContent":{"events":[{"seq":1,"payload":{"v":1e-7,"s":"é","n":12345678901234567890,"d":{"k":2},"z":0},"source_ip":null}],"next_after_seq":0,"truncated":false}}`,
		modernVersion: `{"content":[{"text":"` + strings.Replace(text, "%s", `\u00e9`, 1) + `","type":"text"}],"isError":false,"resultType":"complete",` +
			`"structuredContent":{"events":[{"seq":1,"payload":{"v":1e-07,"s":"\u00e9","n":12345678901234567890,"d":{"k":2},"z":0},"source_ip":null}],"next_after_seq":0,"truncated":false},` +
			`"_meta":{"io.modelcontextprotocol/serverInfo":{"name":"hooks-mcp","version":""}}}`,
	} {
		params := `{"name":"list_sample_events","arguments":{"id":"s1"}`
		hdr := http.Header{"Content-Type": {"application/json"}, "Accept": {"application/json, text/event-stream"}, "Mcp-Protocol-Version": {version}}
		if version == modernVersion {
			params += `,"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}`
			hdr.Set("Mcp-Method", "tools/call")
			hdr.Set("Mcp-Name", "list_sample_events")
		}
		req, err := http.NewRequest(http.MethodPost, srv.URL+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":`+params+`}}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header = hdr
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(res.Body)
		_ = res.Body.Close()
		if want := `{"jsonrpc":"2.0","id":1,"result":` + want + `}`; string(raw) != want {
			t.Errorf("%s:\n got: %s\nwant: %s", version, raw, want)
		}
	}
}

// fixed is a Dispatcher answering every call with out.
type fixed json.RawMessage

func (f fixed) Dispatch(context.Context, string, http.Header, json.RawMessage) (json.RawMessage, error) {
	return json.RawMessage(f), nil
}

// failing is a Dispatcher answering every call with err.
type failing struct{ err error }

func (f failing) Dispatch(context.Context, string, http.Header, json.RawMessage) (json.RawMessage, error) {
	return nil, f.err
}

// TestCompatEmptyMessageKeepsTheSeparator: a deliberate error with an empty message reads "<UPPER_CODE>: " under
// compat, as a Python tool's f"{CODE}: {msg}" does (golden call_empty_message); the connect wire still writes the
// code alone.
func TestCompatEmptyMessageKeepsTheSeparator(t *testing.T) {
	tools, err := LoadTools(compatRef.MCPTools)
	if err != nil {
		t.Fatal(err)
	}
	d := failing{connect.NewError(connect.CodeNotFound, errors.New(""))}
	for _, c := range []struct {
		opts []ServerOption
		want string
	}{
		{[]ServerOption{WithCompat(Compat{ServerName: "hooks-mcp"})}, "Error executing tool list_sample_events: NOT_FOUND: "},
		{nil, "not_found"},
	} {
		h, err := NewServer(tools, d, c.opts...)
		if err != nil {
			t.Fatal(err)
		}
		srv := httptest.NewServer(h)
		t.Cleanup(srv.Close)
		if isError, text, raw := callTool(t, srv.URL, "list_sample_events", `{"id":"s1"}`); !isError || text != c.want {
			t.Errorf("isError %t, text %q, want %q\n%s", isError, text, c.want, raw)
		}
	}
}

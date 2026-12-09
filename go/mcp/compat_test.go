package mcp

import (
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"

	compatRef "github.com/davcs86/homelab-tenant-kit/go/internal/refsvc/gen/compat/ref/v1"
	refv1 "github.com/davcs86/homelab-tenant-kit/go/internal/refsvc/gen/ref/v1"
)

// golden is one exchange tools/mcp-golden/record.py recorded from MCP Python SDK 2.3.0.
type golden struct {
	Request struct {
		Method, Path, Auth, Body string
		Headers                  map[string]string
	}
	Response struct {
		Status  int
		Headers map[string]string
		Body    string
	}
}

// goldenHeaders are the response headers record.py keeps.
var goldenHeaders = []string{"Content-Type", "WWW-Authenticate", "Connection"}

// kitText replaces pydantic's text where spec §4.3.3 says validation failures read the kit's.
var kitText = map[string]string{
	"call_invalid_argument": `Error executing tool list_sample_events: INVALID_ARGUMENT: argument "after_seq": want integer, got string`,
}

// TestCompatReproducesGoldens: under compat, each recorded request gets the recorded status, headers and body.
func TestCompatReproducesGoldens(t *testing.T) {
	e := newEnv(t, envOptions{oauth: true, advertised: []string{"openid", "profile"}, compat: true})
	var down *env
	entered, release := make(chan struct{}), make(chan struct{})
	capped := httptest.NewServer(Cap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/hold" {
			holder(entered, release).ServeHTTP(w, r)
			return
		}
		e.mcp.Config.Handler.ServeHTTP(w, r)
	}), 1))
	t.Cleanup(capped.Close)
	t.Cleanup(func() { close(release) })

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
					hold(t, capped.URL, 1, entered)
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

				want := gold.Response.Body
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

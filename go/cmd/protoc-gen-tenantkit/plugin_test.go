package main

import (
	"encoding/json"
	"errors"
	"go/format"
	"math"
	"reflect"
	"strings"
	"testing"

	"buf.build/gen/go/bufbuild/protovalidate/protocolbuffers/go/buf/validate"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/known/timestamppb"
	"google.golang.org/protobuf/types/pluginpb"

	authv1 "github.com/davcs86/homelab-tenant-kit/go/gen/tenantkit/auth/v1"
)

const testFileName = "test/v1/test.proto"

func TestMethodWithoutAccessFails(t *testing.T) {
	m := method("NoAccess", "Empty", nil)
	_, err := run(t, testFile(m))
	if err == nil {
		t.Fatal("generation succeeded for a method without an access option")
	}
	if !strings.Contains(err.Error(), "test.v1.TestService.NoAccess") {
		t.Fatalf("error does not name the method: %v", err)
	}
}

func TestInvalidAccessFails(t *testing.T) {
	public := &authv1.Access{Rule: &authv1.Access_Public{Public: true}}
	service := &authv1.Access{Rule: &authv1.Access_Service{Service: true}}
	authenticated := &authv1.Access{Rule: &authv1.Access_Authenticated{Authenticated: true}}
	const bad = "test.v1.TestService.Bad"
	cases := map[string]struct {
		access *authv1.Access
		input  string
		tool   bool
		names  string // what the error must name
		want   string
	}{
		"empty rule":            {&authv1.Access{}, "Empty", false, bad, "exactly one of"},
		"public false":          {&authv1.Access{Rule: &authv1.Access_Public{Public: false}}, "Empty", false, bad, "public must be true"},
		"service false":         {&authv1.Access{Rule: &authv1.Access_Service{Service: false}}, "Empty", false, bad, "service must be true"},
		"authenticated false":   {&authv1.Access{Rule: &authv1.Access_Authenticated{Authenticated: false}}, "Empty", false, bad, "authenticated must be true"},
		"bad permission":        {perm("Report.Read"), "Empty", false, bad, `"<resource>:<action>"`},
		"empty permission":      {perm(""), "Empty", false, bad, `"<resource>:<action>"`},
		"resource on public":    {public, "ResourceRequest", false, bad, "needs a permission"},
		"two resource fields":   {perm("report:read"), "TwoResourcesRequest", false, bad, "more than one resource field"},
		"resource without type": {perm("report:read"), "UntypedResourceRequest", false, bad, "resource type"},
		"resource in nested message": {
			perm("report:read"), "NestedResourceRequest", false, "test.v1.Holder.report_id", "not a top-level field",
		},
		"resource on repeated field": {perm("report:read"), "RepeatedResourceRequest", false, bad, "singular string or integer"},
		"resource on message field":  {perm("report:read"), "MessageResourceRequest", false, bad, "singular string or integer"},
		"resource on bytes field":    {perm("report:read"), "BytesResourceRequest", false, bad, "singular string or integer"},
		"list type on public":        {&authv1.Access{Rule: public.Rule, ResourceType: "report"}, "Empty", false, bad, "resource_type needs a permission"},
		"list type on service":       {&authv1.Access{Rule: service.Rule, ResourceType: "report"}, "Empty", false, bad, "resource_type needs a permission"},
		"list type on authenticated": {&authv1.Access{Rule: authenticated.Rule, ResourceType: "report"}, "Empty", false, bad, "resource_type needs a permission"},
		"resource on authenticated":  {authenticated, "ResourceRequest", false, bad, "needs a permission"},
		"list type and field":        {listOf("report:read", "report"), "ResourceRequest", false, bad, "resource_type and a resource field"},
		"mcp tool on public":         {public, "Empty", true, bad, "MCP tool needs a permission"},
		"mcp tool on service":        {service, "Empty", true, bad, "MCP tool needs a permission"},
		"mcp tool on authenticated":  {authenticated, "Empty", true, bad, "MCP tool needs a permission"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			m := method("Bad", tc.input, tc.access)
			if tc.tool {
				m.Options = withTool(m.Options, "A tool.")
			}
			_, err := run(t, testFile(m))
			if err == nil {
				t.Fatal("generation succeeded")
			}
			if !strings.Contains(err.Error(), tc.names) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error %q does not name %s or say %q", err, tc.names, tc.want)
			}
		})
	}
}

// The compilers refuse two rules; a request that carries them anyway must not keep only the last.
func TestTwoAccessRulesFail(t *testing.T) {
	var rules []byte
	rules = protowire.AppendTag(rules, 2, protowire.VarintType) // public
	rules = protowire.AppendVarint(rules, 1)
	rules = protowire.AppendTag(rules, 5, protowire.VarintType) // authenticated
	rules = protowire.AppendVarint(rules, 1)
	var raw []byte
	raw = protowire.AppendTag(raw, protowire.Number(authv1.E_Access.TypeDescriptor().Number()), protowire.BytesType)
	raw = protowire.AppendBytes(raw, rules)
	m := method("Bad", "Empty", nil)
	m.Options = &descriptorpb.MethodOptions{}
	m.Options.ProtoReflect().SetUnknown(raw)
	_, err := run(t, testFile(m))
	if err == nil {
		t.Fatal("generation succeeded with two access rules")
	}
	if !strings.Contains(err.Error(), "test.v1.TestService.Bad") || !strings.Contains(err.Error(), "more than one") {
		t.Fatalf("error %q does not name the method or say more than one", err)
	}
}

func TestPermissionConstantsGenerated(t *testing.T) {
	files, err := run(t, testFile(
		method("Read", "Empty", perm("report:read")),
		method("Write", "Empty", perm("report_item:write")),
		method("Status", "Empty", &authv1.Access{Rule: &authv1.Access_Public{Public: true}}),
		method("Purge", "Empty", &authv1.Access{Rule: &authv1.Access_Service{Service: true}}),
		method("Me", "Empty", &authv1.Access{Rule: &authv1.Access_Authenticated{Authenticated: true}}),
	))
	if err != nil {
		t.Fatal(err)
	}
	goSrc := files["test/v1/permissions.gen.go"]
	assertGofmt(t, goSrc)
	for _, want := range []string{
		"package testv1",
		`PermReportRead      = "report:read"`,
		`PermReportItemWrite = "report_item:write"`,
		`var Methods = map[string]rpc.MethodAccess{`,
		`"/test.v1.TestService/Read":   {Permission: PermReportRead},`,
		`"/test.v1.TestService/Write":  {Permission: PermReportItemWrite},`,
		`"/test.v1.TestService/Status": {Public: true},`,
		`"/test.v1.TestService/Purge":  {Service: true},`,
		`"/test.v1.TestService/Me":     {Authenticated: true},`,
		`_ "embed"`,
		"//go:embed mcp_tools.gen.json\nvar MCPTools []byte",
	} {
		if !strings.Contains(goSrc, want) {
			t.Errorf("permissions.gen.go lacks %q:\n%s", want, goSrc)
		}
	}
	ts := files["test/v1/permissions.gen.ts"]
	for _, want := range []string{
		`export const PermReportRead = "report:read";`,
		`export const PermReportItemWrite = "report_item:write";`,
	} {
		if !strings.Contains(ts, want) {
			t.Errorf("permissions.gen.ts lacks %q:\n%s", want, ts)
		}
	}
}

func withReplay(m *descriptorpb.MethodDescriptorProto) *descriptorpb.MethodDescriptorProto {
	proto.SetExtension(m.Options, authv1.E_Replay, &authv1.Replay{})
	return m
}

func TestReplayRecorded(t *testing.T) {
	files, err := run(t, testFile(
		withReplay(method("Write", "Empty", perm("report:write"))),
		method("Read", "Empty", perm("report:read")),
		withReplay(method("Alpha", "Empty", &authv1.Access{Rule: &authv1.Access_Authenticated{Authenticated: true}})),
	))
	if err != nil {
		t.Fatal(err)
	}
	goSrc := files["test/v1/permissions.gen.go"]
	assertGofmt(t, goSrc)
	for _, want := range []string{
		`"/test.v1.TestService/Write": {Permission: PermReportWrite, Replay: true},`,
		`"/test.v1.TestService/Read":  {Permission: PermReportRead},`,
		`"/test.v1.TestService/Alpha": {Authenticated: true, Replay: true},`,
	} {
		if !strings.Contains(goSrc, want) {
			t.Errorf("permissions.gen.go lacks %q:\n%s", want, goSrc)
		}
	}
	ts := files["test/v1/permissions.gen.ts"]
	want := `export const replayProcedures: readonly string[] = ["/test.v1.TestService/Alpha", "/test.v1.TestService/Write"];`
	if !strings.Contains(ts, want) {
		t.Errorf("permissions.gen.ts lacks %q:\n%s", want, ts)
	}
	plain, err := run(t, testFile(method("Read", "Empty", perm("report:read"))))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(plain["test/v1/permissions.gen.ts"], "export const replayProcedures: readonly string[] = [];") {
		t.Errorf("a package with no replay method lacks an empty replayProcedures:\n%s", plain["test/v1/permissions.gen.ts"])
	}
}

func TestReplayRefusedOnStreaming(t *testing.T) {
	m := withReplay(method("Watch", "Empty", perm("report:read")))
	m.ServerStreaming = proto.Bool(true)
	_, err := run(t, testFile(m))
	if err == nil || !strings.Contains(err.Error(), "test.v1.TestService.Watch") || !strings.Contains(err.Error(), "replay") {
		t.Fatalf("a streaming replay method: err = %v", err)
	}
}

func TestReplayRefusedOnPublicAndService(t *testing.T) {
	for name, access := range map[string]*authv1.Access{
		"Open":  {Rule: &authv1.Access_Public{Public: true}},
		"Inner": {Rule: &authv1.Access_Service{Service: true}},
	} {
		_, err := run(t, testFile(withReplay(method(name, "Empty", access))))
		if err == nil || !strings.Contains(err.Error(), "test.v1.TestService."+name) || !strings.Contains(err.Error(), "replay") {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func withOwnIdempotencyKey(m *descriptorpb.MethodDescriptorProto) *descriptorpb.MethodDescriptorProto {
	proto.SetExtension(m.Options, authv1.E_OwnIdempotencyKey, &authv1.OwnIdempotencyKey{})
	return m
}

func TestOwnIdempotencyKeyRecorded(t *testing.T) {
	stream := withOwnIdempotencyKey(method("Watch", "Empty", perm("report:read")))
	stream.ServerStreaming = proto.Bool(true)
	files, err := run(t, testFile(
		withOwnIdempotencyKey(method("Probe", "Empty", perm("report:write"))),
		withOwnIdempotencyKey(method("Open", "Empty", &authv1.Access{Rule: &authv1.Access_Public{Public: true}})),
		stream,
		withReplay(method("Write", "Empty", perm("report:write"))),
	))
	if err != nil {
		t.Fatal(err)
	}
	goSrc := files["test/v1/permissions.gen.go"]
	assertGofmt(t, goSrc)
	for _, want := range []string{
		`"/test.v1.TestService/Probe": {Permission: PermReportWrite, OwnIdempotencyKey: true},`,
		`"/test.v1.TestService/Open":  {Public: true, OwnIdempotencyKey: true},`,
		`"/test.v1.TestService/Watch": {Permission: PermReportRead, OwnIdempotencyKey: true},`,
		`"/test.v1.TestService/Write": {Permission: PermReportWrite, Replay: true},`,
	} {
		if !strings.Contains(goSrc, want) {
			t.Errorf("permissions.gen.go lacks %q:\n%s", want, goSrc)
		}
	}
	// The outbox never sends a method that keeps its own key.
	ts := files["test/v1/permissions.gen.ts"]
	want := `export const replayProcedures: readonly string[] = ["/test.v1.TestService/Write"];`
	if !strings.Contains(ts, want) {
		t.Errorf("permissions.gen.ts lacks %q:\n%s", want, ts)
	}
}

func TestOwnIdempotencyKeyRefusedBesideReplay(t *testing.T) {
	_, err := run(t, testFile(withOwnIdempotencyKey(withReplay(method("Both", "Empty", perm("report:write"))))))
	if err == nil || !strings.Contains(err.Error(), "test.v1.TestService.Both") ||
		!strings.Contains(err.Error(), "own_idempotency_key and replay") {
		t.Fatalf("a method marked replay and own_idempotency_key: err = %v", err)
	}
}

func TestEmitTSWritesOnlyTypeScript(t *testing.T) {
	files, err := runWith(t, "paths=source_relative,emit=ts", testFile(method("Read", "Empty", perm("report:read"))))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || !strings.Contains(files["test/v1/permissions.gen.ts"], `export const PermReportRead = "report:read";`) {
		t.Fatalf("emit=ts wrote %v", files)
	}
	if _, err := runWith(t, "paths=source_relative,emit=go", testFile(method("Read", "Empty", perm("report:read")))); err == nil {
		t.Fatal("an unknown emit value was accepted")
	}
}

func TestMCPToolSchemaFromMessage(t *testing.T) {
	m := method("CreateThing", "SampleRequest", perm("thing:write"))
	m.Options = withTool(m.Options, "Create a thing.")
	tool := onlyTool(t, m)
	if tool.Name != "create_thing" || tool.Description != "Create a thing." || tool.Method != "/test.v1.TestService/CreateThing" {
		t.Fatalf("unexpected tool header: %+v", tool)
	}
	want := map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"required":             []any{"name", "when"},
		"properties": map[string]any{
			"name":  map[string]any{"type": "string", "minLength": float64(1)},
			"count": map[string]any{"type": "integer", "minimum": float64(math.MinInt64), "maximum": float64(math.MaxInt64)},
			"size":  map[string]any{"type": "integer", "minimum": float64(0), "maximum": float64(math.MaxUint32)},
			"ratio": map[string]any{"type": "number"},
			"on":    map[string]any{"type": "boolean"},
			"data":  map[string]any{"type": "string", "contentEncoding": "base64"},
			"tags":  map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
			"kind":  map[string]any{"type": "string", "enum": []any{"KIND_UNSPECIFIED", "KIND_A"}},
			"when":  map[string]any{"type": "string", "format": "date-time"},
			"labels": map[string]any{
				"type": "object", "additionalProperties": map[string]any{"type": "string"},
			},
			"innerItem": map[string]any{
				"type":                 "object",
				"additionalProperties": false,
				"properties":           map[string]any{"id": map[string]any{"type": "string"}},
			},
		},
	}
	if !reflect.DeepEqual(tool.InputSchema, want) {
		got, _ := json.MarshalIndent(tool.InputSchema, "", "  ")
		t.Fatalf("input_schema mismatch, got:\n%s", got)
	}
}

// TestCompatSchemaUsesProtoNamesWithTitleAndDefault: under mcp_wire=compat the input schema is the one pydantic writes
// for the Python tool's arguments (the goldens in go/mcp/testdata/compat): proto field names in field order, titles,
// types only, a default (the proto zero value, null with presence) when not required, and messages under $defs.
func TestCompatSchemaUsesProtoNamesWithTitleAndDefault(t *testing.T) {
	got := compatTool(t).InputSchema
	n := func(v float64) any { return v }
	want := map[string]any{
		"type":     "object",
		"title":    "get_compatArguments",
		"required": []any{"name", "when"},
		"properties": map[string]any{
			"name":       map[string]any{"type": "string", "title": "Name"},
			"count":      map[string]any{"type": "integer", "title": "Count", "default": n(0)},
			"size":       map[string]any{"type": "integer", "title": "Size", "default": n(0)},
			"ratio":      map[string]any{"type": "number", "title": "Ratio", "default": n(0)},
			"on":         map[string]any{"type": "boolean", "title": "On", "default": false},
			"data":       map[string]any{"type": "string", "contentEncoding": "base64", "title": "Data", "default": ""},
			"tags":       map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "title": "Tags", "default": []any{}},
			"kind":       map[string]any{"type": "string", "enum": []any{"KIND_UNSPECIFIED", "KIND_A"}, "title": "Kind", "default": "KIND_UNSPECIFIED"},
			"when":       map[string]any{"type": "string", "format": "date-time", "title": "When"},
			"labels":     map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}, "title": "Labels", "default": map[string]any{}},
			"inner_item": map[string]any{"anyOf": []any{map[string]any{"$ref": "#/$defs/Inner"}, map[string]any{"type": "null"}}, "default": nil},
		},
		"$defs": map[string]any{"Inner": map[string]any{
			"type": "object", "title": "Inner", "properties": map[string]any{"id": map[string]any{"type": "string", "title": "Id", "default": ""}},
		}},
	}
	if !reflect.DeepEqual(got, want) {
		b, _ := json.MarshalIndent(got, "", "  ")
		t.Fatalf("compat input_schema mismatch, got:\n%s", b)
	}
	files, err := runWith(t, "paths=source_relative,mcp_wire=compat", testFile(compatMethod()))
	if err != nil {
		t.Fatal(err)
	}
	raw := files["test/v1/mcp_tools.gen.json"]
	last := -1
	for _, name := range []string{`"name": {`, `"count": {`, `"size": {`, `"ratio": {`, `"on": {`, `"data": {`, `"tags": {`, `"kind": {`, `"when": {`, `"labels": {`, `"inner_item": {`} {
		i := strings.Index(raw, name)
		if i <= last {
			t.Fatalf("property %s is not in field order:\n%s", name, raw)
		}
		last = i
	}
	if !strings.Contains(raw, `"default": 0.0,`) {
		t.Fatalf("a float's default is not Python's 0.0:\n%s", raw)
	}
	// Python's str.title(): a letter after a non-letter starts a word.
	for in, want := range map[string]string{"after_seq": "After Seq", "v2x_id": "V2X Id", "source_ip": "Source Ip", "x": "X"} {
		if got := pyTitle(in); got != want {
			t.Errorf("pyTitle(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestCompatOutputSchemaAndFieldInfo: under mcp_wire=compat each tool states its output schema, pydantic's for the
// TypedDict a Python tool returns: it requires the fields always emitted, lets NULL_UNSET ones be null and leaves a
// raw_json one untyped. Each result field's presence, raw_json and int64 are listed.
func TestCompatOutputSchemaAndFieldInfo(t *testing.T) {
	tool := compatTool(t)
	want := map[string]any{
		"type":     "object",
		"title":    "CompatResponse",
		"required": []any{"count", "items", "source_ip"},
		"properties": map[string]any{
			"count":     map[string]any{"type": "integer", "title": "Count"},
			"items":     map[string]any{"type": "array", "items": map[string]any{"$ref": "#/$defs/Inner"}, "title": "Items"},
			"payload":   map[string]any{"title": "Payload"},
			"source_ip": map[string]any{"anyOf": []any{map[string]any{"type": "string"}, map[string]any{"type": "null"}}, "title": "Source Ip"},
		},
		"$defs": map[string]any{"Inner": map[string]any{
			"type": "object", "title": "Inner", "required": []any{"id"},
			"properties": map[string]any{"id": map[string]any{"type": "string", "title": "Id"}},
		}},
	}
	if !reflect.DeepEqual(tool.OutputSchema, want) {
		b, _ := json.MarshalIndent(tool.OutputSchema, "", "  ")
		t.Fatalf("output_schema mismatch, got:\n%s", b)
	}
	wantFields := []genField{
		{Field: "test.v1.CompatResponse.count", Presence: "ALWAYS", Int64: true},
		{Field: "test.v1.CompatResponse.items", Presence: "ALWAYS"},
		{Field: "test.v1.CompatResponse.payload", Presence: "OMIT_UNSET", RawJSON: true},
		{Field: "test.v1.CompatResponse.source_ip", Presence: "NULL_UNSET"},
		{Field: "test.v1.Inner.id", Presence: "ALWAYS"},
	}
	if !reflect.DeepEqual(tool.Fields, wantFields) {
		t.Fatalf("fields %+v, want %+v", tool.Fields, wantFields)
	}
}

// TestCompatPyFunctionTitles: py_function names the input schema's title, as the Python function's name does;
// without it the title is the tool's name. A typed result keeps its message's title.
func TestCompatPyFunctionTitles(t *testing.T) {
	m := compatMethod()
	proto.SetExtension(m.Options, authv1.E_McpTool, &authv1.McpTool{Description: "Get a compat thing.", PyFunction: "_get_compat"})
	tool := onlyCompatTool(t, m)
	if got := tool.InputSchema["title"]; got != "_get_compatArguments" {
		t.Errorf("input title %v, want _get_compatArguments", got)
	}
	if got := tool.OutputSchema["title"]; got != "CompatResponse" {
		t.Errorf("output title %v, want CompatResponse", got)
	}
	if got := compatTool(t).InputSchema["title"]; got != "get_compatArguments" {
		t.Errorf("input title without py_function %v, want get_compatArguments", got)
	}
}

// TestCompatUntypedResultSchema: untyped_result states the result as a Python dict[str, Any], titled after
// py_function (else the tool's name); its fields are still listed, since the result is written from the message.
func TestCompatUntypedResultSchema(t *testing.T) {
	for fn, title := range map[string]string{"_get_compat": "_get_compatDictOutput", "": "get_compatDictOutput"} {
		m := compatMethod()
		proto.SetExtension(m.Options, authv1.E_McpTool, &authv1.McpTool{Description: "Get a compat thing.", PyFunction: fn, UntypedResult: true})
		tool := onlyCompatTool(t, m)
		want := map[string]any{"additionalProperties": true, "title": title, "type": "object"}
		if !reflect.DeepEqual(tool.OutputSchema, want) {
			t.Errorf("py_function %q: output_schema %v, want %v", fn, tool.OutputSchema, want)
		}
		if !reflect.DeepEqual(tool.Fields, compatTool(t).Fields) {
			t.Errorf("py_function %q: fields %+v, want the typed result's", fn, tool.Fields)
		}
	}
}

// TestCompatPyDefaultInSchema: a py_default is the argument's default, as the JSON literal it holds, so an integer
// literal on a float field stays an integer, as pydantic writes a Python default of 25.
func TestCompatPyDefaultInSchema(t *testing.T) {
	m := method("GetDefaults", "DefaultsRequest", perm("thing:read"))
	m.Options = withTool(m.Options, "Get with defaults.")
	f := testFile(m)
	for field, lit := range map[string]string{"size": "20", "ratio": "25", "on": "true", "label": `"x"`, "kind": `"KIND_A"`, "big": "9223372036854775807"} {
		setPyDefault(f, "DefaultsRequest", field, lit)
	}
	files, err := runWith(t, "paths=source_relative,mcp_wire=compat", f)
	if err != nil {
		t.Fatal(err)
	}
	raw := files["test/v1/mcp_tools.gen.json"]
	for _, want := range []string{`"default": 20,`, `"default": 25,`, `"default": true,`, `"default": "x",`, `"default": "KIND_A",`, `"default": 9223372036854775807,`} {
		if !strings.Contains(raw, want) {
			t.Errorf("mcp_tools.gen.json lacks %s:\n%s", want, raw)
		}
	}
}

// TestPyDefaultRefusedOutsideCompat: py_default is refused on the connect wire, on a field that is not an MCP tool's
// request field, on a field that takes no default, and with a literal that is not JSON of the field's type.
func TestPyDefaultRefusedOutsideCompat(t *testing.T) {
	tool := method("GetDefaults", "DefaultsRequest", perm("thing:read"))
	tool.Options = withTool(tool.Options, "Get with defaults.")
	notTool := method("PutDefaults", "DefaultsRequest", perm("thing:write"))
	for _, c := range []struct {
		name, param         string
		m                   *descriptorpb.MethodDescriptorProto
		msg, field, literal string
		want                string
	}{
		{"connect wire", "paths=source_relative", tool, "DefaultsRequest", "size", "20", "mcp_wire=compat only"},
		{"not a tool's request", "", notTool, "DefaultsRequest", "size", "20", "MCP tool's request"},
		{"response field", "", compatMethod(), "CompatResponse", "count", "1", "MCP tool's request"},
		{"nested message field", "", compatMethod(), "Inner", "id", `"x"`, "MCP tool's request"},
		{"required field", "", compatMethod(), "SampleRequest", "name", `"x"`, "required"},
		{"repeated field", "", compatMethod(), "SampleRequest", "tags", "[]", "bool, string, number or enum"},
		{"bytes field", "", compatMethod(), "SampleRequest", "data", `""`, "bool, string, number or enum"},
		{"message field", "", compatMethod(), "SampleRequest", "inner_item", "null", "bool, string, number or enum"},
		{"not JSON", "", tool, "DefaultsRequest", "label", "x", "JSON literal"},
		{"empty", "", tool, "DefaultsRequest", "size", "", "JSON literal"},
		{"two values", "", tool, "DefaultsRequest", "size", "1 2", "JSON literal"},
		{"string on integer", "", tool, "DefaultsRequest", "size", `"20"`, "integer"},
		{"fraction on integer", "", tool, "DefaultsRequest", "size", "2.5", "integer"},
		{"exponent on integer", "", tool, "DefaultsRequest", "size", "2e1", "integer"},
		{"beyond int32", "", tool, "DefaultsRequest", "size", "2147483648", "integer"},
		{"beyond int64", "", tool, "DefaultsRequest", "big", "9223372036854775808", "integer"},
		{"string on float", "", tool, "DefaultsRequest", "ratio", `"25"`, "number"},
		{"number on bool", "", tool, "DefaultsRequest", "on", "1", "true or false"},
		{"number on string", "", tool, "DefaultsRequest", "label", "1", "string"},
		{"null on string", "", tool, "DefaultsRequest", "label", "null", "string"},
		{"unknown enum value", "", tool, "DefaultsRequest", "kind", `"KIND_B"`, "value of test.v1.Kind"},
	} {
		t.Run(c.name, func(t *testing.T) {
			param := c.param
			if param == "" {
				param = "paths=source_relative,mcp_wire=compat"
			}
			f := testFile(c.m)
			setPyDefault(f, c.msg, c.field, c.literal)
			_, err := runWith(t, param, f)
			if names := "test.v1." + c.msg + "." + c.field; err == nil || !strings.Contains(err.Error(), names) || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want an error naming %s and saying %q", err, names, c.want)
			}
		})
	}
}

// setPyDefault sets py_default on field of the top-level message msg in f.
func setPyDefault(f *descriptorpb.FileDescriptorProto, msg, field, literal string) {
	for _, m := range f.MessageType {
		for _, fld := range m.Field {
			if m.GetName() == msg && fld.GetName() == field {
				if fld.Options == nil {
					fld.Options = &descriptorpb.FieldOptions{}
				}
				proto.SetExtension(fld.Options, authv1.E_PyDefault, literal)
				return
			}
		}
	}
	panic("setPyDefault: no field " + msg + "." + field)
}

// onlyCompatTool generates a file holding m under mcp_wire=compat and returns its one MCP tool.
func onlyCompatTool(t *testing.T, m *descriptorpb.MethodDescriptorProto) genTool {
	t.Helper()
	files, err := runWith(t, "paths=source_relative,mcp_wire=compat", testFile(m))
	if err != nil {
		t.Fatal(err)
	}
	var tools []genTool
	if err := json.Unmarshal([]byte(files["test/v1/mcp_tools.gen.json"]), &tools); err != nil || len(tools) != 1 {
		t.Fatalf("tools %+v, err %v", tools, err)
	}
	return tools[0]
}

// TestConnectOutputUnchanged: without mcp_wire=compat the presence, raw_json, py_function and untyped_result options
// change no generated byte, and a tool is written as v1.0.0 wrote it.
func TestConnectOutputUnchanged(t *testing.T) {
	withPy := compatMethod()
	proto.SetExtension(withPy.Options, authv1.E_McpTool, &authv1.McpTool{Description: "Get a compat thing.", PyFunction: "_get_compat", UntypedResult: true})
	with, err := run(t, testFile(withPy))
	if err != nil {
		t.Fatal(err)
	}
	plain := testFile(compatMethod())
	for _, m := range plain.MessageType {
		for _, f := range m.Field {
			if f.Options != nil {
				proto.ClearExtension(f.Options, authv1.E_Presence)
				proto.ClearExtension(f.Options, authv1.E_RawJson)
			}
		}
	}
	without, err := run(t, plain)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(with, without) {
		t.Fatal("the presence and raw_json options changed the connect output")
	}
	m := method("GetInner", "Inner", perm("thing:read"))
	m.Options = withTool(m.Options, "Get the inner thing.")
	files, err := run(t, testFile(m))
	if err != nil {
		t.Fatal(err)
	}
	const v100 = `[
  {
    "name": "get_inner",
    "description": "Get the inner thing.",
    "method": "/test.v1.TestService/GetInner",
    "input_schema": {
      "additionalProperties": false,
      "properties": {
        "id": {
          "type": "string"
        }
      },
      "type": "object"
    }
  }
]
`
	if got := files["test/v1/mcp_tools.gen.json"]; got != v100 {
		t.Fatalf("mcp_tools.gen.json is not v1.0.0's:\n%s", got)
	}
}

// TestPresenceOptionOnlyOnResponseFields: presence and raw_json are read only on fields an MCP tool's result
// reaches; raw_json holds stored JSON text, so only a string field may carry it.
func TestPresenceOptionOnlyOnResponseFields(t *testing.T) {
	notTool := method("GetCompat", "Empty", perm("thing:read"))
	notTool.OutputType = proto.String(".test.v1.CompatResponse")
	onRequest := method("Put", "PresenceRequest", perm("thing:write"))
	onRequest.Options = withTool(onRequest.Options, "Put.")
	rawRequest := method("Put", "RawRequest", perm("thing:write"))
	rawRequest.Options = withTool(rawRequest.Options, "Put.")
	badRaw := method("Get", "Empty", perm("thing:read"))
	badRaw.OutputType = proto.String(".test.v1.BadRawResponse")
	badRaw.Options = withTool(badRaw.Options, "Get.")
	for _, c := range []struct {
		m     *descriptorpb.MethodDescriptorProto
		names string
		want  string
	}{
		{notTool, "test.v1.CompatResponse.count", "not in an MCP tool's response"},
		{onRequest, "test.v1.PresenceRequest.note", "not in an MCP tool's response"},
		{rawRequest, "test.v1.RawRequest.doc", "not in an MCP tool's response"},
		{badRaw, "test.v1.BadRawResponse.n", "raw_json field must be a string field"},
	} {
		for _, param := range []string{"paths=source_relative", "paths=source_relative,mcp_wire=compat"} {
			_, err := runWith(t, param, testFile(c.m))
			if err == nil || !strings.Contains(err.Error(), c.names) || !strings.Contains(err.Error(), c.want) {
				t.Errorf("%s (%s): got %v, want an error naming %s and saying %q", c.names, param, err, c.names, c.want)
			}
		}
	}
	if _, err := runWith(t, "paths=source_relative,mcp_wire=connect", testFile(compatMethod())); err == nil {
		t.Error("mcp_wire=connect was accepted; only mcp_wire=compat is a parameter")
	}
}

func compatMethod() *descriptorpb.MethodDescriptorProto {
	m := method("GetCompat", "SampleRequest", perm("thing:read"))
	m.OutputType = proto.String(".test.v1.CompatResponse")
	m.Options = withTool(m.Options, "Get a compat thing.")
	return m
}

// compatTool generates compatMethod under mcp_wire=compat and returns its tool.
func compatTool(t *testing.T) genTool {
	t.Helper()
	files, err := runWith(t, "paths=source_relative,mcp_wire=compat", testFile(compatMethod()))
	if err != nil {
		t.Fatal(err)
	}
	var tools []genTool
	dec := json.NewDecoder(strings.NewReader(files["test/v1/mcp_tools.gen.json"]))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&tools); err != nil || len(tools) != 1 {
		t.Fatalf("tools %+v, err %v", tools, err)
	}
	return tools[0]
}

type genField struct {
	Field    string `json:"field"`
	Presence string `json:"presence"`
	RawJSON  bool   `json:"raw_json,omitempty"`
	Int64    bool   `json:"int64,omitempty"`
}

type genTool struct {
	Name         string         `json:"name"`
	Description  string         `json:"description"`
	Method       string         `json:"method"`
	InputSchema  map[string]any `json:"input_schema"`
	OutputSchema map[string]any `json:"output_schema"`
	Fields       []genField     `json:"fields"`
}

// onlyTool generates a file holding m and returns its one MCP tool.
func onlyTool(t *testing.T, m *descriptorpb.MethodDescriptorProto) genTool {
	t.Helper()
	files, err := run(t, testFile(m))
	if err != nil {
		t.Fatal(err)
	}
	var tools []genTool
	if err := json.Unmarshal([]byte(files["test/v1/mcp_tools.gen.json"]), &tools); err != nil {
		t.Fatal(err)
	}
	if len(tools) != 1 {
		t.Fatalf("got %d tools, want 1", len(tools))
	}
	return tools[0]
}

// TestMCPToolSchemaCarriesValidateRules: the input schema states the bounds, sizes, choices and oneof
// exclusivity that protovalidate and protojson enforce, and requires a field whose zero value they refuse.
func TestMCPToolSchemaCarriesValidateRules(t *testing.T) {
	m := method("Find", "BoundedRequest", perm("thing:read"))
	m.Options = withTool(m.Options, "Find things.")
	got := onlyTool(t, m).InputSchema
	n := func(v float64) any { return v }
	int32s := func(extra map[string]any) map[string]any {
		s := map[string]any{"type": "integer", "minimum": n(math.MinInt32), "maximum": n(math.MaxInt32)}
		for k, v := range extra {
			s[k] = v
		}
		return s
	}
	want := map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"required":             []any{"limit", "title", "email", "ratio", "tags", "kind", "flag", "amount", "code"},
		"properties": map[string]any{
			"limit":   int32s(map[string]any{"minimum": n(1), "maximum": n(100)}),
			"title":   map[string]any{"type": "string", "minLength": n(1), "maxLength": n(200)},
			"note":    map[string]any{"type": "string", "maxLength": n(10), "enum": []any{"", "a", "b"}},
			"email":   map[string]any{"type": "string", "format": "email"},
			"ratio":   map[string]any{"type": "number", "exclusiveMinimum": n(0), "exclusiveMaximum": n(1)},
			"outside": int32s(map[string]any{"anyOf": []any{map[string]any{"exclusiveMinimum": n(10)}, map[string]any{"exclusiveMaximum": n(5)}}}),
			"tags": map[string]any{
				"type": "array", "minItems": n(1), "maxItems": n(5), "uniqueItems": true,
				"items": map[string]any{"type": "string", "minLength": n(1)},
			},
			"kind":    map[string]any{"type": "string", "enum": []any{"KIND_A"}},
			"flag":    map[string]any{"type": "boolean", "const": true},
			"amount":  int32s(map[string]any{"not": map[string]any{"const": n(0)}}),
			"lenient": int32s(nil),
			"opt":     int32s(map[string]any{"minimum": n(5)}),
			"code":    map[string]any{"type": "string", "not": map[string]any{"enum": []any{""}}},
			"a":       map[string]any{"type": "string"},
			"b":       int32s(nil),
		},
		"allOf": []any{
			map[string]any{"not": map[string]any{"anyOf": []any{map[string]any{"required": []any{"a", "b"}}}}},
			map[string]any{"anyOf": []any{map[string]any{"required": []any{"a"}}, map[string]any{"required": []any{"b"}}}},
		},
	}
	if !reflect.DeepEqual(got, want) {
		b, _ := json.MarshalIndent(got, "", "  ")
		t.Fatalf("input_schema mismatch, got:\n%s", b)
	}
}

func TestMCPToolMustBeUnaryWithDescription(t *testing.T) {
	stream := method("Watch", "Empty", perm("report:read"))
	stream.Options = withTool(stream.Options, "Watch reports.")
	stream.ServerStreaming = proto.Bool(true)
	blank := method("Bad", "Empty", perm("report:read"))
	blank.Options = withTool(blank.Options, "  ")
	for want, m := range map[string]*descriptorpb.MethodDescriptorProto{"unary": stream, "description": blank} {
		_, err := run(t, testFile(m))
		if err == nil || !strings.Contains(err.Error(), "test.v1.TestService."+m.GetName()) || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got error %v", m.GetName(), err)
		}
	}
}

func TestResourceFieldRecorded(t *testing.T) {
	files, err := run(t, testFile(method("Read", "ResourceRequest", perm("report:read"))))
	if err != nil {
		t.Fatal(err)
	}
	want := `"/test.v1.TestService/Read": {Permission: PermReportRead, ResourceType: "report", ResourceField: "report_id"},`
	if !strings.Contains(files["test/v1/permissions.gen.go"], want) {
		t.Fatalf("permissions.gen.go lacks %q:\n%s", want, files["test/v1/permissions.gen.go"])
	}
}

func TestListResourceTypeRecorded(t *testing.T) {
	files, err := run(t, testFile(method("List", "Empty", listOf("report:read", "report"))))
	if err != nil {
		t.Fatal(err)
	}
	want := `"/test.v1.TestService/List": {Permission: PermReportRead, ResourceType: "report"},`
	if !strings.Contains(files["test/v1/permissions.gen.go"], want) {
		t.Fatalf("permissions.gen.go lacks %q:\n%s", want, files["test/v1/permissions.gen.go"])
	}
}

// run feeds one file plus its imports to the plugin, serialized as protoc sends them, and returns the
// generated files by name.
func run(t *testing.T, f *descriptorpb.FileDescriptorProto) (map[string]string, error) {
	t.Helper()
	return runWith(t, "paths=source_relative", f)
}

func runWith(t *testing.T, param string, f *descriptorpb.FileDescriptorProto) (map[string]string, error) {
	t.Helper()
	req := &pluginpb.CodeGeneratorRequest{FileToGenerate: []string{f.GetName()}, Parameter: proto.String(param)}
	seen := map[string]bool{}
	var add func(fd protoreflect.FileDescriptor)
	add = func(fd protoreflect.FileDescriptor) {
		if seen[fd.Path()] {
			return
		}
		seen[fd.Path()] = true
		for i := range fd.Imports().Len() {
			add(fd.Imports().Get(i).FileDescriptor)
		}
		req.ProtoFile = append(req.ProtoFile, protodesc.ToFileDescriptorProto(fd))
	}
	add(authv1.File_tenantkit_auth_v1_options_proto)
	add(validate.File_buf_validate_validate_proto)
	add(timestamppb.File_google_protobuf_timestamp_proto)
	req.ProtoFile = append(req.ProtoFile, f)
	in, err := proto.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	resp := respond(in)
	if resp.Error != nil {
		return nil, errors.New(resp.GetError())
	}
	out := map[string]string{}
	for _, file := range resp.File {
		out[file.GetName()] = file.GetContent()
	}
	return out, nil
}

func testFile(methods ...*descriptorpb.MethodDescriptorProto) *descriptorpb.FileDescriptorProto {
	str := descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()
	int32t := descriptorpb.FieldDescriptorProto_TYPE_INT32.Enum()
	resourceOpt := func(typ string) *descriptorpb.FieldOptions {
		o := &descriptorpb.FieldOptions{}
		proto.SetExtension(o, authv1.E_Resource, &authv1.Resource{Type: typ})
		return o
	}
	required := &descriptorpb.FieldOptions{}
	proto.SetExtension(required, validate.E_Field, &validate.FieldRules{Required: proto.Bool(true)})
	f := &descriptorpb.FileDescriptorProto{
		Name:       proto.String(testFileName),
		Package:    proto.String("test.v1"),
		Syntax:     proto.String("proto3"),
		Dependency: []string{"tenantkit/auth/v1/options.proto", "buf/validate/validate.proto", "google/protobuf/timestamp.proto"},
		Options:    &descriptorpb.FileOptions{GoPackage: proto.String("example.com/gen/test/v1;testv1")},
		EnumType: []*descriptorpb.EnumDescriptorProto{{
			Name: proto.String("Kind"),
			Value: []*descriptorpb.EnumValueDescriptorProto{
				{Name: proto.String("KIND_UNSPECIFIED"), Number: proto.Int32(0)},
				{Name: proto.String("KIND_A"), Number: proto.Int32(1)},
			},
		}},
		MessageType: []*descriptorpb.DescriptorProto{
			{Name: proto.String("Empty")},
			{Name: proto.String("Inner"), Field: []*descriptorpb.FieldDescriptorProto{field("id", 1, str, "")}},
			{Name: proto.String("ResourceRequest"), Field: []*descriptorpb.FieldDescriptorProto{
				withOpts(field("report_id", 1, str, ""), resourceOpt("report")),
			}},
			{Name: proto.String("TwoResourcesRequest"), Field: []*descriptorpb.FieldDescriptorProto{
				withOpts(field("a_id", 1, str, ""), resourceOpt("a")),
				withOpts(field("b_id", 2, str, ""), resourceOpt("b")),
			}},
			{Name: proto.String("UntypedResourceRequest"), Field: []*descriptorpb.FieldDescriptorProto{
				withOpts(field("a_id", 1, str, ""), resourceOpt("")),
			}},
			{Name: proto.String("Holder"), Field: []*descriptorpb.FieldDescriptorProto{
				withOpts(field("report_id", 1, str, ""), resourceOpt("report")),
			}},
			{Name: proto.String("NestedResourceRequest"), Field: []*descriptorpb.FieldDescriptorProto{
				field("holder", 1, descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), ".test.v1.Holder"),
			}},
			{Name: proto.String("RepeatedResourceRequest"), Field: []*descriptorpb.FieldDescriptorProto{
				withOpts(repeated(field("report_ids", 1, str, "")), resourceOpt("report")),
			}},
			{Name: proto.String("MessageResourceRequest"), Field: []*descriptorpb.FieldDescriptorProto{
				withOpts(field("inner", 1, descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), ".test.v1.Inner"), resourceOpt("report")),
			}},
			{Name: proto.String("BytesResourceRequest"), Field: []*descriptorpb.FieldDescriptorProto{
				withOpts(field("report_id", 1, descriptorpb.FieldDescriptorProto_TYPE_BYTES.Enum(), ""), resourceOpt("report")),
			}},
			{
				Name: proto.String("BoundedRequest"),
				Field: []*descriptorpb.FieldDescriptorProto{
					withOpts(field("limit", 1, int32t, ""), rules(&validate.FieldRules{Type: &validate.FieldRules_Int32{Int32: &validate.Int32Rules{
						GreaterThan: &validate.Int32Rules_Gte{Gte: 1}, LessThan: &validate.Int32Rules_Lte{Lte: 100}}}})),
					withOpts(field("title", 2, str, ""), rules(&validate.FieldRules{Type: &validate.FieldRules_String_{String_: &validate.StringRules{
						MinLen: proto.Uint64(1), MaxLen: proto.Uint64(200)}}})),
					withOpts(field("note", 3, str, ""), rules(&validate.FieldRules{Type: &validate.FieldRules_String_{String_: &validate.StringRules{
						MaxLen: proto.Uint64(10), In: []string{"", "a", "b"}}}})),
					withOpts(field("email", 4, str, ""), rules(&validate.FieldRules{Type: &validate.FieldRules_String_{String_: &validate.StringRules{
						WellKnown: &validate.StringRules_Email{Email: true}}}})),
					withOpts(field("ratio", 5, descriptorpb.FieldDescriptorProto_TYPE_DOUBLE.Enum(), ""), rules(&validate.FieldRules{Type: &validate.FieldRules_Double{Double: &validate.DoubleRules{
						GreaterThan: &validate.DoubleRules_Gt{Gt: 0}, LessThan: &validate.DoubleRules_Lt{Lt: 1}}}})),
					withOpts(field("outside", 6, int32t, ""), rules(&validate.FieldRules{Type: &validate.FieldRules_Int32{Int32: &validate.Int32Rules{
						GreaterThan: &validate.Int32Rules_Gt{Gt: 10}, LessThan: &validate.Int32Rules_Lt{Lt: 5}}}})),
					withOpts(repeated(field("tags", 7, str, "")), rules(&validate.FieldRules{Type: &validate.FieldRules_Repeated{Repeated: &validate.RepeatedRules{
						MinItems: proto.Uint64(1), MaxItems: proto.Uint64(5), Unique: proto.Bool(true),
						Items: &validate.FieldRules{Type: &validate.FieldRules_String_{String_: &validate.StringRules{MinLen: proto.Uint64(1)}}}}}})),
					withOpts(field("kind", 8, descriptorpb.FieldDescriptorProto_TYPE_ENUM.Enum(), ".test.v1.Kind"), rules(&validate.FieldRules{Type: &validate.FieldRules_Enum{Enum: &validate.EnumRules{In: []int32{1}}}})),
					withOpts(field("flag", 9, descriptorpb.FieldDescriptorProto_TYPE_BOOL.Enum(), ""), rules(&validate.FieldRules{Required: proto.Bool(true)})),
					withOpts(field("amount", 10, int32t, ""), rules(&validate.FieldRules{Required: proto.Bool(true)})),
					withOpts(field("lenient", 11, int32t, ""), rules(&validate.FieldRules{Ignore: validate.Ignore_IGNORE_IF_ZERO_VALUE.Enum(),
						Type: &validate.FieldRules_Int32{Int32: &validate.Int32Rules{GreaterThan: &validate.Int32Rules_Gte{Gte: 5}}}})),
					optional(withOpts(field("opt", 12, int32t, ""), rules(&validate.FieldRules{Type: &validate.FieldRules_Int32{Int32: &validate.Int32Rules{
						GreaterThan: &validate.Int32Rules_Gte{Gte: 5}}}})), 1),
					withOpts(field("code", 15, str, ""), rules(&validate.FieldRules{Type: &validate.FieldRules_String_{String_: &validate.StringRules{
						NotIn: []string{""}}}})),
					inOneof(field("a", 13, str, ""), 0),
					inOneof(field("b", 14, int32t, ""), 0),
				},
				OneofDecl: []*descriptorpb.OneofDescriptorProto{
					{Name: proto.String("choice"), Options: oneofRequired()},
					{Name: proto.String("_opt")},
				},
			},
			{Name: proto.String("CompatResponse"), Field: []*descriptorpb.FieldDescriptorProto{
				withOpts(field("count", 1, descriptorpb.FieldDescriptorProto_TYPE_INT64.Enum(), ""), fieldOpts(authv1.Presence_PRESENCE_ALWAYS, false)),
				repeated(field("items", 2, descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), ".test.v1.Inner")),
				withOpts(field("payload", 3, str, ""), fieldOpts(authv1.Presence_PRESENCE_OMIT_UNSET, true)),
				withOpts(field("source_ip", 4, str, ""), fieldOpts(authv1.Presence_PRESENCE_NULL_UNSET, false)),
			}},
			{Name: proto.String("PresenceRequest"), Field: []*descriptorpb.FieldDescriptorProto{
				withOpts(field("note", 1, str, ""), fieldOpts(authv1.Presence_PRESENCE_ALWAYS, false)),
			}},
			{Name: proto.String("RawRequest"), Field: []*descriptorpb.FieldDescriptorProto{
				withOpts(field("doc", 1, str, ""), fieldOpts(authv1.Presence_PRESENCE_UNSPECIFIED, true)),
			}},
			{Name: proto.String("BadRawResponse"), Field: []*descriptorpb.FieldDescriptorProto{
				withOpts(field("n", 1, int32t, ""), fieldOpts(authv1.Presence_PRESENCE_UNSPECIFIED, true)),
			}},
			{Name: proto.String("DefaultsRequest"), Field: []*descriptorpb.FieldDescriptorProto{
				field("size", 1, int32t, ""),
				field("ratio", 2, descriptorpb.FieldDescriptorProto_TYPE_DOUBLE.Enum(), ""),
				field("on", 3, descriptorpb.FieldDescriptorProto_TYPE_BOOL.Enum(), ""),
				field("label", 4, str, ""),
				field("kind", 5, descriptorpb.FieldDescriptorProto_TYPE_ENUM.Enum(), ".test.v1.Kind"),
				field("big", 6, descriptorpb.FieldDescriptorProto_TYPE_INT64.Enum(), ""),
			}},
			{
				Name: proto.String("SampleRequest"),
				Field: []*descriptorpb.FieldDescriptorProto{
					withOpts(field("name", 1, str, ""), required),
					field("count", 2, descriptorpb.FieldDescriptorProto_TYPE_INT64.Enum(), ""),
					field("size", 3, descriptorpb.FieldDescriptorProto_TYPE_UINT32.Enum(), ""),
					field("ratio", 4, descriptorpb.FieldDescriptorProto_TYPE_DOUBLE.Enum(), ""),
					field("on", 5, descriptorpb.FieldDescriptorProto_TYPE_BOOL.Enum(), ""),
					field("data", 6, descriptorpb.FieldDescriptorProto_TYPE_BYTES.Enum(), ""),
					repeated(field("tags", 7, str, "")),
					field("kind", 8, descriptorpb.FieldDescriptorProto_TYPE_ENUM.Enum(), ".test.v1.Kind"),
					withOpts(field("when", 9, descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), ".google.protobuf.Timestamp"), required),
					repeated(field("labels", 10, descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), ".test.v1.SampleRequest.LabelsEntry")),
					field("inner_item", 11, descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), ".test.v1.Inner"),
				},
				NestedType: []*descriptorpb.DescriptorProto{{
					Name:    proto.String("LabelsEntry"),
					Options: &descriptorpb.MessageOptions{MapEntry: proto.Bool(true)},
					Field:   []*descriptorpb.FieldDescriptorProto{field("key", 1, str, ""), field("value", 2, str, "")},
				}},
			},
		},
		Service: []*descriptorpb.ServiceDescriptorProto{{Name: proto.String("TestService"), Method: methods}},
	}
	keepReachable(f)
	return f
}

// keepReachable drops the fixture messages no method reaches, as the plugin rejects resource options on them.
func keepReachable(f *descriptorpb.FileDescriptorProto) {
	byName := map[string]*descriptorpb.DescriptorProto{}
	for _, m := range f.MessageType {
		byName[".test.v1."+m.GetName()] = m
	}
	keep := map[string]bool{}
	var visit func(name string)
	visit = func(name string) {
		m, ok := byName[name]
		if !ok || keep[name] {
			return
		}
		keep[name] = true
		for _, fld := range m.Field {
			visit(fld.GetTypeName())
		}
	}
	for _, m := range f.Service[0].Method {
		visit(m.GetInputType())
		visit(m.GetOutputType())
	}
	var msgs []*descriptorpb.DescriptorProto
	for _, m := range f.MessageType {
		if keep[".test.v1."+m.GetName()] {
			msgs = append(msgs, m)
		}
	}
	f.MessageType = msgs
}

func method(name, input string, access *authv1.Access) *descriptorpb.MethodDescriptorProto {
	m := &descriptorpb.MethodDescriptorProto{
		Name:       proto.String(name),
		InputType:  proto.String(".test.v1." + input),
		OutputType: proto.String(".test.v1.Empty"),
	}
	if access != nil {
		m.Options = &descriptorpb.MethodOptions{}
		proto.SetExtension(m.Options, authv1.E_Access, access)
	}
	return m
}

func withTool(o *descriptorpb.MethodOptions, description string) *descriptorpb.MethodOptions {
	if o == nil {
		o = &descriptorpb.MethodOptions{}
	}
	proto.SetExtension(o, authv1.E_McpTool, &authv1.McpTool{Description: description})
	return o
}

func perm(p string) *authv1.Access {
	return &authv1.Access{Rule: &authv1.Access_Permission{Permission: p}}
}

func listOf(p, resourceType string) *authv1.Access {
	return &authv1.Access{Rule: &authv1.Access_Permission{Permission: p}, ResourceType: resourceType}
}

func field(name string, num int32, typ *descriptorpb.FieldDescriptorProto_Type, typeName string) *descriptorpb.FieldDescriptorProto {
	f := &descriptorpb.FieldDescriptorProto{
		Name:     proto.String(name),
		JsonName: proto.String(jsonName(name)),
		Number:   proto.Int32(num),
		Type:     typ,
		Label:    descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
	}
	if typeName != "" {
		f.TypeName = proto.String(typeName)
	}
	return f
}

func jsonName(s string) string {
	parts := strings.Split(s, "_")
	for i := 1; i < len(parts); i++ {
		parts[i] = strings.ToUpper(parts[i][:1]) + parts[i][1:]
	}
	return strings.Join(parts, "")
}

// fieldOpts sets the presence option unless unspecified, and raw_json when raw.
func fieldOpts(p authv1.Presence, raw bool) *descriptorpb.FieldOptions {
	o := &descriptorpb.FieldOptions{}
	if p != authv1.Presence_PRESENCE_UNSPECIFIED {
		proto.SetExtension(o, authv1.E_Presence, p)
	}
	if raw {
		proto.SetExtension(o, authv1.E_RawJson, true)
	}
	return o
}

func rules(r *validate.FieldRules) *descriptorpb.FieldOptions {
	o := &descriptorpb.FieldOptions{}
	proto.SetExtension(o, validate.E_Field, r)
	return o
}

func oneofRequired() *descriptorpb.OneofOptions {
	o := &descriptorpb.OneofOptions{}
	proto.SetExtension(o, validate.E_Oneof, &validate.OneofRules{Required: proto.Bool(true)})
	return o
}

func inOneof(f *descriptorpb.FieldDescriptorProto, index int32) *descriptorpb.FieldDescriptorProto {
	f.OneofIndex = proto.Int32(index)
	return f
}

// optional makes f a proto3 optional field, whose synthetic oneof is at index.
func optional(f *descriptorpb.FieldDescriptorProto, index int32) *descriptorpb.FieldDescriptorProto {
	f.Proto3Optional = proto.Bool(true)
	return inOneof(f, index)
}

func repeated(f *descriptorpb.FieldDescriptorProto) *descriptorpb.FieldDescriptorProto {
	f.Label = descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum()
	return f
}

func withOpts(f *descriptorpb.FieldDescriptorProto, o *descriptorpb.FieldOptions) *descriptorpb.FieldDescriptorProto {
	f.Options = o
	return f
}

func assertGofmt(t *testing.T, src string) {
	t.Helper()
	formatted, err := format.Source([]byte(src))
	if err != nil {
		t.Fatalf("generated Go does not parse: %v\n%s", err, src)
	}
	if string(formatted) != src {
		t.Fatalf("generated Go is not gofmt-clean:\n%s", src)
	}
}

package mcp

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"

	"connectrpc.com/connect"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
)

// Compat is the compatibility wire (tenantkit.yaml mcp.wire: compat): MCP Python SDK 2.3.0's, as webhooks-mcp serves
// it and testdata/compat records it.
type Compat struct {
	// ServerName is serverInfo's name; its version is empty.
	ServerName string
}

// ServerOption configures NewServer.
type ServerOption func(*serverOptions)

type serverOptions struct{ compat *Compat }

// WithCompat serves the compat wire instead of the go-sdk's.
func WithCompat(c Compat) ServerOption { return func(o *serverOptions) { o.compat = &c } }

// The protocol versions the SDK negotiates: through initialize, and 2026-07-28 per request.
var handshakeVersions = []string{"2024-11-05", "2025-03-26", "2025-06-18", "2025-11-25"}

const modernVersion = "2026-07-28"

type compatTool struct {
	Tool
	schema        *jsonschema.Schema
	input, output *pyObject
	result        protoreflect.MessageType
	fields        map[string]FieldInfo
	// defaults are the input schema's top-level defaults, which an absent argument takes.
	defaults map[string]json.RawMessage
}

type compatServer struct {
	name     string
	tools    []compatTool
	dispatch Dispatcher
}

func newCompatServer(tools []Tool, dispatch Dispatcher, c Compat) (http.Handler, error) {
	strict := slices.Clone(tools)
	for i, t := range strict {
		in, err := inputType(t.Method)
		if err == nil {
			strict[i].InputSchema, err = validationSchema(t.InputSchema, in)
		}
		if err != nil {
			return nil, fmt.Errorf("mcp: tool %q: input schema: %w", t.Name, err)
		}
	}
	schemas, err := compileSchemas(strict)
	if err != nil {
		return nil, err
	}
	s := &compatServer{name: c.ServerName, dispatch: dispatch}
	for i, t := range tools {
		ct := compatTool{Tool: t, schema: schemas[i], fields: map[string]FieldInfo{}}
		if ct.input, err = schemaObject(t.InputSchema); err == nil && len(t.OutputSchema) > 0 {
			ct.output, err = schemaObject(t.OutputSchema)
		}
		if err == nil {
			ct.result, err = resultType(t.Method)
		}
		if err == nil {
			ct.defaults, err = schemaDefaults(t.InputSchema)
		}
		if err != nil {
			return nil, fmt.Errorf("mcp: tool %q: %w", t.Name, err)
		}
		for _, f := range t.Fields {
			ct.fields[f.Field] = f
		}
		s.tools = append(s.tools, ct)
	}
	mux := http.NewServeMux()
	mux.Handle(resourcePath, s)
	return mux, nil
}

// validationSchema is the schema compat validates a tool's arguments against; tools/list still advertises pydantic's.
// It closes every object schema with properties: pydantic's schema advertises none closed, but the kit refuses
// unknown arguments in both wires. And it bounds each integer of in, the tool's request, to its kind's range, as the
// connect schema does: an integer protojson cannot hold is refused in the kit's text (OQ-4), not the dispatcher's.
func validationSchema(raw json.RawMessage, in protoreflect.MessageDescriptor) (json.RawMessage, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var s map[string]any
	if err := dec.Decode(&s); err != nil {
		return nil, err
	}
	var closeAll func(s map[string]any)
	closeAll = func(s map[string]any) {
		if props, ok := s["properties"].(map[string]any); ok {
			if _, set := s["additionalProperties"]; !set {
				s["additionalProperties"] = false
			}
			for _, p := range props {
				if m, ok := p.(map[string]any); ok {
					closeAll(m)
				}
			}
		}
		for _, k := range []string{"items", "additionalProperties"} {
			if m, ok := s[k].(map[string]any); ok {
				closeAll(m)
			}
		}
		if alts, ok := s["anyOf"].([]any); ok {
			for _, a := range alts {
				if m, ok := a.(map[string]any); ok {
					closeAll(m)
				}
			}
		}
		if defs, ok := s["$defs"].(map[string]any); ok {
			for _, d := range defs {
				if m, ok := d.(map[string]any); ok {
					closeAll(m)
				}
			}
		}
	}
	closeAll(s)
	defs, _ := s["$defs"].(map[string]any)
	boundMessage(s, in, defs, map[protoreflect.FullName]bool{in.FullName(): true})
	return json.Marshal(s)
}

// intBounds are the values protojson accepts for each integer kind, as protoc-gen-tenantkit's connect schema bounds
// them.
var intBounds = map[protoreflect.Kind][2]json.Number{
	protoreflect.Int32Kind: {"-2147483648", "2147483647"}, protoreflect.Sint32Kind: {"-2147483648", "2147483647"},
	protoreflect.Sfixed32Kind: {"-2147483648", "2147483647"},
	protoreflect.Uint32Kind:   {"0", "4294967295"}, protoreflect.Fixed32Kind: {"0", "4294967295"},
	protoreflect.Int64Kind: {"-9223372036854775808", "9223372036854775807"}, protoreflect.Sint64Kind: {"-9223372036854775808", "9223372036854775807"},
	protoreflect.Sfixed64Kind: {"-9223372036854775808", "9223372036854775807"},
	protoreflect.Uint64Kind:   {"0", "18446744073709551615"}, protoreflect.Fixed64Kind: {"0", "18446744073709551615"},
}

// boundMessage bounds the integers of s, pydantic's schema of md, whose properties are md's fields by proto name; a
// message field is a $ref into defs, each bounded once.
func boundMessage(s map[string]any, md protoreflect.MessageDescriptor, defs map[string]any, seen map[protoreflect.FullName]bool) {
	props, _ := s["properties"].(map[string]any)
	for name, p := range props {
		ps, ok := p.(map[string]any)
		fd := md.Fields().ByName(protoreflect.Name(name))
		if !ok || fd == nil {
			continue
		}
		boundField(ps, fd, defs, seen)
	}
}

// boundField bounds s, the schema of field fd: nullable as anyOf, a list's items, a map's values or one value.
func boundField(s map[string]any, fd protoreflect.FieldDescriptor, defs map[string]any, seen map[protoreflect.FullName]bool) {
	if alts, ok := s["anyOf"].([]any); ok {
		for _, a := range alts {
			if m, ok := a.(map[string]any); ok {
				boundField(m, fd, defs, seen)
			}
		}
		return
	}
	v := fd
	switch {
	case fd.IsList():
		s, _ = s["items"].(map[string]any)
	case fd.IsMap():
		s, _ = s["additionalProperties"].(map[string]any)
		v = fd.MapValue()
	}
	if s == nil {
		return
	}
	if r, ok := intBounds[v.Kind()]; ok && s["type"] == "integer" {
		s["minimum"], s["maximum"] = r[0], r[1]
		return
	}
	ref, _ := s["$ref"].(string)
	def, ok := defs[strings.TrimPrefix(ref, "#/$defs/")].(map[string]any)
	if v.Kind() == protoreflect.MessageKind && ok && !seen[v.Message().FullName()] {
		seen[v.Message().FullName()] = true
		boundMessage(def, v.Message(), defs, seen)
	}
}

// schemaDefaults are the defaults of a schema's properties, by name.
func schemaDefaults(raw json.RawMessage) (map[string]json.RawMessage, error) {
	var s struct {
		Properties map[string]map[string]json.RawMessage `json:"properties"`
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, err
	}
	defaults := map[string]json.RawMessage{}
	for name, p := range s.Properties {
		if d, ok := p["default"]; ok {
			defaults[name] = d
		}
	}
	return defaults, nil
}

// withDefaults gives each argument args lacks its default, as a Python tool's signature does; args that are not an
// object are left for validation to refuse.
func withDefaults(args json.RawMessage, defaults map[string]json.RawMessage) json.RawMessage {
	if t := bytes.TrimSpace(args); len(t) == 0 || bytes.Equal(t, []byte("null")) {
		args = json.RawMessage("{}")
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(args, &obj) != nil || obj == nil {
		return args
	}
	filled := false
	for name, d := range defaults {
		if _, ok := obj[name]; !ok {
			obj[name], filled = d, true
		}
	}
	if !filled {
		return args
	}
	out, err := json.Marshal(obj)
	if err != nil {
		return args
	}
	return out
}

func schemaObject(raw json.RawMessage) (*pyObject, error) {
	v, err := parsePy(raw)
	o, ok := v.(*pyObject)
	if err == nil && !ok {
		err = fmt.Errorf("a schema must be a JSON object")
	}
	return o, err
}

// resultType finds the output message of procedure /<service>/<method> in the linked descriptors.
func resultType(procedure string) (protoreflect.MessageType, error) {
	m, err := method(procedure)
	if err != nil {
		return nil, err
	}
	return protoregistry.GlobalTypes.FindMessageByName(m.Output().FullName())
}

// inputType finds the input message of procedure in the linked descriptors.
func inputType(procedure string) (protoreflect.MessageDescriptor, error) {
	m, err := method(procedure)
	if err != nil {
		return nil, err
	}
	return m.Input(), nil
}

func method(procedure string) (protoreflect.MethodDescriptor, error) {
	svc, name, _ := strings.Cut(strings.TrimPrefix(procedure, "/"), "/")
	d, err := protoregistry.GlobalFiles.FindDescriptorByName(protoreflect.FullName(svc))
	sd, ok := d.(protoreflect.ServiceDescriptor)
	if err != nil || !ok || sd.Methods().ByName(protoreflect.Name(name)) == nil {
		return nil, fmt.Errorf("method %s is not linked in", procedure)
	}
	return sd.Methods().ByName(protoreflect.Name(name)), nil
}

// rpcError is a JSON-RPC error; data, when set, is the SDK's.
type rpcError struct {
	code    int
	message string
	data    any
}

func (s *compatServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxBodyBytes))
	if err != nil {
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		return
	}
	modern := r.Header.Get("Mcp-Protocol-Version") == modernVersion
	st := pyStyle{repr: modern, ascii: modern}
	v, err := parsePy(body)
	msg, isObject := v.(*pyObject)
	if err != nil || !isObject {
		code, text := -32600, "Invalid Request"
		if err != nil {
			code, text = -32700, "Parse error"
		}
		s.write(w, st, http.StatusBadRequest, pyObj("jsonrpc", "2.0", "id", nil, "error", pyObj("code", pyInt(strconv.Itoa(code)), "message", text)))
		return
	}
	id, hasID := msg.vals["id"]
	if !hasID {
		// A notification: accepted and dropped, as the SDK does.
		if !modern {
			w.Header().Set("Content-Type", "application/json")
		}
		w.WriteHeader(http.StatusAccepted)
		return
	}
	switch id.(type) {
	case pyInt, string:
	default:
		s.write(w, st, http.StatusBadRequest, pyObj("jsonrpc", "2.0", "id", nil, "error", pyObj("code", pyInt("-32600"), "message", "Invalid Request")))
		return
	}
	method, _ := msg.vals["method"].(string)
	result, rerr := s.call(r, body, modern, method)
	if rerr != nil {
		status := http.StatusOK
		if modern {
			status = http.StatusNotFound
		}
		s.write(w, st, status, pyObj("jsonrpc", "2.0", "id", id, "error", pyObj("code", pyInt(strconv.Itoa(rerr.code)), "message", rerr.message, "data", rerr.data)))
		return
	}
	s.write(w, st, http.StatusOK, pyObj("jsonrpc", "2.0", "id", id, "result", result))
}

func (s *compatServer) write(w http.ResponseWriter, st pyStyle, status int, msg *pyObject) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(appendPy(nil, msg, st, 0))
}

// call answers method; its result's keys are sorted, as the SDK's models declare them, and 2026-07-28 adds that
// protocol's fields and serverInfo _meta last.
func (s *compatServer) call(r *http.Request, body []byte, modern bool, method string) (*pyObject, *rpcError) {
	var res map[string]any
	listed := modern
	switch {
	case method == "initialize" && !modern:
		var req struct {
			Params struct {
				ProtocolVersion string `json:"protocolVersion"`
			} `json:"params"`
		}
		_ = json.Unmarshal(body, &req)
		version := req.Params.ProtocolVersion
		if !slices.Contains(handshakeVersions, version) {
			version = handshakeVersions[len(handshakeVersions)-1]
		}
		res = map[string]any{"capabilities": capabilities(false), "protocolVersion": version, "serverInfo": s.serverInfo()}
	case method == "ping" && !modern:
		res = map[string]any{}
	case method == "server/discover" && modern:
		res = map[string]any{"capabilities": capabilities(true), "supportedVersions": []any{modernVersion}}
	case method == "tools/list":
		tools := []any{}
		for _, t := range s.tools {
			tools = append(tools, s.listed(t, modern))
		}
		res = map[string]any{"tools": tools}
	case method == "prompts/list":
		res = map[string]any{"prompts": []any{}}
	case method == "resources/list":
		res = map[string]any{"resources": []any{}}
	case method == "resources/templates/list":
		res = map[string]any{"resourceTemplates": []any{}}
	case method == "tools/call":
		res, listed = s.callTool(r, body), false
	default:
		return nil, &rpcError{code: -32601, message: "Method not found", data: method}
	}
	if modern {
		res["resultType"] = "complete"
		if listed {
			res["cacheScope"], res["ttlMs"] = "private", pyInt("0")
		}
	}
	o := sorted(res)
	if modern {
		o.set("_meta", pyObj("io.modelcontextprotocol/serverInfo", s.serverInfo()))
	}
	return o, nil
}

func sorted(m map[string]any) *pyObject {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	o := pyObj()
	for _, k := range keys {
		o.set(k, m[k])
	}
	return o
}

func (s *compatServer) serverInfo() *pyObject { return pyObj("name", s.name, "version", "") }

// capabilities are MCPServer's: initialize reports nothing changes, server/discover the opposite.
func capabilities(changes bool) *pyObject {
	return pyObj("prompts", pyObj("listChanged", changes), "resources", pyObj("listChanged", changes, "subscribe", changes),
		"tools", pyObj("listChanged", changes))
}

// listed is a tool as tools/list writes it; each era's wire model puts its declared schema keys first.
func (s *compatServer) listed(t compatTool, modern bool) *pyObject {
	in, out := []string{"$schema", "properties", "required", "type"}, []string{"$schema", "properties", "required", "type"}
	if modern {
		in, out = []string{"$schema", "type"}, []string{"$schema"}
	}
	o := pyObj("description", t.Description, "inputSchema", first(t.input, in), "name", t.Name)
	if t.output != nil {
		o.set("outputSchema", first(t.output, out))
	}
	return o
}

func first(o *pyObject, keys []string) *pyObject {
	out := pyObj()
	for _, k := range keys {
		if v, ok := o.vals[k]; ok {
			out.set(k, v)
		}
	}
	for _, k := range o.keys {
		out.set(k, o.vals[k])
	}
	return out
}

func toolText(text string, isError bool) map[string]any {
	return map[string]any{"content": []any{pyObj("text", text, "type", "text")}, "isError": isError}
}

// callTool runs a tool as MCPServer does: arguments refused or a failure become an error result, whose text names
// the tool and, for a deliberate error, its code and message.
func (s *compatServer) callTool(r *http.Request, body []byte) map[string]any {
	var req struct {
		Params struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		} `json:"params"`
	}
	_ = json.Unmarshal(body, &req)
	name := req.Params.Name
	i := slices.IndexFunc(s.tools, func(t compatTool) bool { return t.Name == name })
	if i < 0 {
		return toolText("Unknown tool: "+name, true)
	}
	t := s.tools[i]
	args := withDefaults(req.Params.Arguments, t.defaults)
	err := checkArguments(t.schema, args)
	var out json.RawMessage
	if err == nil {
		out, err = s.dispatch.Dispatch(r.Context(), t.Method, r.Header, args)
	}
	var result any
	if err == nil {
		msg := t.result.New().Interface()
		if err = protojson.Unmarshal(out, msg); err == nil {
			result, err = t.render(msg.ProtoReflect())
		}
	}
	if err != nil {
		return toolText(compatError(name, err), true)
	}
	res := toolText(string(appendPy(nil, result, pyStyle{indent: 2}, 0)), false)
	res["structuredContent"] = result
	return res
}

func compatError(name string, err error) string {
	text := "Error executing tool " + name
	switch code := connect.CodeOf(err); code {
	case connect.CodeInternal, connect.CodeUnknown, connect.CodeDataLoss:
		return text
	default:
		// As a Python tool's f"{CODE}: {msg}": the separator stays when the message is empty.
		text += ": " + strings.ToUpper(code.String()) + ": "
		if ce := new(connect.Error); errors.As(err, &ce) {
			text += ce.Message()
		}
		return text
	}
}

// render writes m as a Python tool returns it: proto field names in field order, each unset field as its presence
// says, 64-bit integers exact and raw_json fields as the JSON they hold.
func (t compatTool) render(m protoreflect.Message) (*pyObject, error) {
	o := pyObj()
	fds := m.Descriptor().Fields()
	for i := range fds.Len() {
		fd := fds.Get(i)
		info := t.fields[string(fd.FullName())]
		if !m.Has(fd) && info.Presence == "OMIT_UNSET" {
			continue
		}
		if !m.Has(fd) && info.Presence == "NULL_UNSET" {
			o.set(string(fd.Name()), nil)
			continue
		}
		v, err := t.renderField(fd, m.Get(fd), info)
		if err != nil {
			return nil, err
		}
		o.set(string(fd.Name()), v)
	}
	return o, nil
}

func (t compatTool) renderField(fd protoreflect.FieldDescriptor, v protoreflect.Value, info FieldInfo) (any, error) {
	switch {
	case fd.IsList():
		out := []any{}
		for i := range v.List().Len() {
			e, err := t.renderValue(fd, v.List().Get(i), info)
			if err != nil {
				return nil, err
			}
			out = append(out, e)
		}
		return out, nil
	case fd.IsMap():
		vals := map[string]any{}
		var err error
		v.Map().Range(func(k protoreflect.MapKey, mv protoreflect.Value) bool {
			vals[k.String()], err = t.renderValue(fd.MapValue(), mv, info)
			return err == nil
		})
		return sorted(vals), err
	}
	return t.renderValue(fd, v, info)
}

func (t compatTool) renderValue(fd protoreflect.FieldDescriptor, v protoreflect.Value, info FieldInfo) (any, error) {
	switch fd.Kind() {
	case protoreflect.BoolKind:
		return v.Bool(), nil
	case protoreflect.StringKind:
		if !info.RawJSON {
			return v.String(), nil
		}
		if v.String() == "" {
			// Nothing stored: Python's None.
			return nil, nil
		}
		return parsePy([]byte(v.String()))
	case protoreflect.BytesKind:
		return base64.StdEncoding.EncodeToString(v.Bytes()), nil
	case protoreflect.EnumKind:
		if ev := fd.Enum().Values().ByNumber(v.Enum()); ev != nil {
			return string(ev.Name()), nil
		}
		return pyInt(strconv.Itoa(int(v.Enum()))), nil
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind,
		protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind:
		return pyInt(strconv.FormatInt(v.Int(), 10)), nil
	case protoreflect.Uint32Kind, protoreflect.Fixed32Kind, protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		return pyInt(strconv.FormatUint(v.Uint(), 10)), nil
	case protoreflect.FloatKind:
		// The float32's shortest decimal, as Python reads it from protojson.
		f, _ := strconv.ParseFloat(strconv.FormatFloat(v.Float(), 'g', -1, 32), 64)
		return f, nil
	case protoreflect.DoubleKind:
		return v.Float(), nil
	}
	if fd.Message().FullName().Parent() == "google.protobuf" {
		b, err := protojson.Marshal(v.Message().Interface())
		if err != nil {
			return nil, err
		}
		return parsePy(b)
	}
	return t.render(v.Message())
}

// routeRefusal answers a request no route takes (ServeMux's 404, or its 405 with Allow) as Starlette's router does
// (starlette/routing.py): the status phrase in plain text, with no trailing newline and no nosniff header.
type routeRefusal struct {
	http.ResponseWriter
	wrote bool
}

func (w *routeRefusal) WriteHeader(code int) {
	if w.wrote {
		return
	}
	w.wrote = true
	text := http.StatusText(code)
	h := w.ResponseWriter.Header()
	h.Del("X-Content-Type-Options")
	h.Set("Content-Type", "text/plain; charset=utf-8")
	h.Set("Content-Length", strconv.Itoa(len(text)))
	w.ResponseWriter.WriteHeader(code)
	_, _ = io.WriteString(w.ResponseWriter, text)
}

// Write drops ServeMux's own text: WriteHeader wrote Starlette's.
func (w *routeRefusal) Write(p []byte) (int, error) {
	if !w.wrote {
		w.WriteHeader(http.StatusNotFound)
	}
	return len(p), nil
}

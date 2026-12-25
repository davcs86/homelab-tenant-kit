// Package mcp serves the RPCs marked mcp_tool as MCP tools over Streamable HTTP. A tool has no handler:
// its call must go through the interceptor chain to the service method.
package mcp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/proto"

	"github.com/davcs86/homelab-tenant-kit/go/rpc"
)

// Tool is one entry of a generated mcp_tools.gen.json. OutputSchema and Fields are generated under mcp_wire=compat only.
type Tool struct {
	Name         string          `json:"name"`
	Description  string          `json:"description"`
	Method       string          `json:"method"`
	InputSchema  json.RawMessage `json:"input_schema"`
	OutputSchema json.RawMessage `json:"output_schema,omitempty"`
	Fields       []FieldInfo     `json:"fields,omitempty"`
}

// FieldInfo is how the compat wire writes one field a tool's result reaches, named by its proto full name.
type FieldInfo struct {
	Field string `json:"field"`
	// Presence is ALWAYS, OMIT_UNSET or NULL_UNSET (tenantkit.auth.v1.presence; unset is ALWAYS).
	Presence string `json:"presence"`
	RawJSON  bool   `json:"raw_json,omitempty"`
	// Int64 is set for a 64-bit integer field, or a map of them, which protojson writes as strings.
	Int64 bool `json:"int64,omitempty"`
}

// LoadTools reads generated tool lists, one per protobuf package, and refuses a name used twice.
func LoadTools(lists ...[]byte) ([]Tool, error) {
	var all []Tool
	for _, b := range lists {
		var tools []Tool
		dec := json.NewDecoder(bytes.NewReader(b))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&tools); err != nil {
			return nil, fmt.Errorf("mcp: tool list: %w", err)
		}
		for _, t := range tools {
			if t.Name == "" || t.Method == "" || len(t.InputSchema) == 0 {
				return nil, fmt.Errorf("mcp: tool list: an entry lacks a name, method or input schema")
			}
			if slices.ContainsFunc(all, func(o Tool) bool { return o.Name == t.Name }) {
				return nil, fmt.Errorf("mcp: tool %q is defined twice", t.Name)
			}
			all = append(all, t)
		}
	}
	return all, nil
}

// Methods returns the rules of the tools' methods only, so the MCP chain refuses every other procedure.
// A tool whose method is not marked mcp_tool or needs no permission is an error.
func Methods(all map[string]rpc.MethodAccess, tools []Tool) (map[string]rpc.MethodAccess, error) {
	out := map[string]rpc.MethodAccess{}
	for _, t := range tools {
		rule, ok := all[t.Method]
		switch {
		case !ok:
			return nil, fmt.Errorf("mcp: tool %q names %s, which has no access rule", t.Name, t.Method)
		case !rule.MCPTool || rule.Permission == "":
			return nil, fmt.Errorf("mcp: tool %q names %s, which is not an MCP tool with a permission", t.Name, t.Method)
		}
		out[t.Method] = rule
	}
	return out, nil
}

// Dispatcher calls procedure with a protojson request through the interceptor chain and returns the
// protojson response. h carries the caller's credential; an error is a *connect.Error.
type Dispatcher interface {
	Dispatch(ctx context.Context, procedure string, h http.Header, request json.RawMessage) (json.RawMessage, error)
}

// forwarded are the request headers a tool call carries into its Connect call.
var forwarded = []string{"Authorization", "X-Trace-Id"}

// ConnectDispatcher dispatches in process to h, a handler serving Connect procedures behind the chain
// that rpc.NewHandler built for the MCP listener.
func ConnectDispatcher(h http.Handler) Dispatcher { return connectDispatcher{h} }

type connectDispatcher struct{ h http.Handler }

func (d connectDispatcher) Dispatch(ctx context.Context, procedure string, h http.Header, request json.RawMessage) (json.RawMessage, error) {
	if len(bytes.TrimSpace(request)) == 0 || bytes.Equal(bytes.TrimSpace(request), []byte("null")) {
		request = json.RawMessage("{}")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, procedure, bytes.NewReader(request))
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, errors.New("internal error"))
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	for _, k := range forwarded {
		for _, v := range h.Values(k) {
			req.Header.Add(k, v)
		}
	}
	rec := &recorder{header: http.Header{}, code: http.StatusOK}
	d.h.ServeHTTP(rec, req)
	if rec.overflow {
		return nil, connect.NewError(connect.CodeResourceExhausted, errors.New("the result is too large"))
	}
	if rec.code == http.StatusOK {
		return json.RawMessage(rec.body.Bytes()), nil
	}
	var wire struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		Details []struct {
			Type  string `json:"type"`
			Value string `json:"value"`
		} `json:"details"`
	}
	var code connect.Code
	if json.Unmarshal(rec.body.Bytes(), &wire) != nil || code.UnmarshalText([]byte(wire.Code)) != nil {
		return nil, connect.NewError(connect.CodeInternal, errors.New("internal error"))
	}
	if code == connect.CodeInvalidArgument && wire.Message == code.String() {
		for _, d := range wire.Details {
			br := &errdetails.BadRequest{}
			if raw, err := base64.RawStdEncoding.DecodeString(d.Value); err == nil && d.Type == string(br.ProtoReflect().Descriptor().FullName()) && proto.Unmarshal(raw, br) == nil {
				wire.Message = validatorText(br.GetFieldViolations())
			}
		}
	}
	return nil, connect.NewError(code, errors.New(wire.Message))
}

// validatorText is the validator's own message of the chain's refusal of an invalid request, for the model to read.
func validatorText(broken []*errdetails.BadRequest_FieldViolation) string {
	lines := make([]string, len(broken))
	for i, v := range broken {
		lines[i] = v.GetDescription()
		if v.GetField() != "" {
			lines[i] = v.GetField() + ": " + lines[i]
		}
	}
	if len(lines) == 1 {
		return "validation error: " + lines[0]
	}
	return "validation errors:\n - " + strings.Join(lines, "\n - ")
}

// recorder is the in-process response of a dispatched call.
type recorder struct {
	header   http.Header
	code     int
	body     bytes.Buffer
	wrote    bool
	overflow bool
}

func (r *recorder) Header() http.Header { return r.header }

func (r *recorder) WriteHeader(code int) {
	if !r.wrote {
		r.code, r.wrote = code, true
	}
}

func (r *recorder) Write(b []byte) (int, error) {
	r.WriteHeader(http.StatusOK)
	if r.overflow || r.body.Len()+len(b) > maxResponseBytes {
		r.overflow = true
		return 0, errors.New("mcp: the result is too large")
	}
	return r.body.Write(b)
}

// maxResponseBytes bounds one tool result held in memory.
const maxResponseBytes = 4 << 20

// toolError is the text of a failed call: the code and the chain's message, as a Connect client sees
// them, except that an internal failure says only that.
func toolError(err error) string {
	code := connect.CodeOf(err)
	switch code {
	case connect.CodeInternal, connect.CodeUnknown, connect.CodeDataLoss:
		return "internal: internal error"
	}
	var ce *connect.Error
	if errors.As(err, &ce) && ce.Message() != "" {
		return code.String() + ": " + ce.Message()
	}
	return code.String()
}

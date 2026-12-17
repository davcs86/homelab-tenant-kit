package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"slices"
	"strings"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/pluginpb"

	authv1 "github.com/davcs86/homelab-tenant-kit/go/gen/tenantkit/auth/v1"
	"github.com/davcs86/homelab-tenant-kit/go/rpc"
)

var resourceKinds = map[protoreflect.Kind]bool{
	protoreflect.StringKind: true,
	protoreflect.Int32Kind:  true, protoreflect.Sint32Kind: true, protoreflect.Sfixed32Kind: true,
	protoreflect.Int64Kind: true, protoreflect.Sint64Kind: true, protoreflect.Sfixed64Kind: true,
	protoreflect.Uint32Kind: true, protoreflect.Fixed32Kind: true,
	protoreflect.Uint64Kind: true, protoreflect.Fixed64Kind: true,
}

// checkResourcePlacement fails on a resource option the generator would not read:
// one on a field that is not a top-level field of some method's input.
func checkResourcePlacement(files []*protogen.File) error {
	inputs := map[protoreflect.FullName]bool{}
	for _, f := range files {
		for _, svc := range f.Services {
			for _, m := range svc.Methods {
				inputs[m.Input.Desc.FullName()] = true
			}
		}
	}
	var walk func(msgs []*protogen.Message) error
	walk = func(msgs []*protogen.Message) error {
		for _, msg := range msgs {
			for _, fld := range msg.Fields {
				if proto.HasExtension(fld.Desc.Options(), authv1.E_Resource) && !inputs[msg.Desc.FullName()] {
					return fmt.Errorf("%s: resource option on a field that is not a top-level field of a method input", fld.Desc.FullName())
				}
			}
			if err := walk(msg.Messages); err != nil {
				return err
			}
		}
		return nil
	}
	for _, f := range files {
		if !f.Generate {
			continue
		}
		if err := walk(f.Messages); err != nil {
			return err
		}
	}
	return nil
}

// checkResultOptions fails on a presence or raw_json option the generator would not read: one on a field no MCP
// tool's result reaches. A raw_json field holds stored JSON text, so it must be a string field.
func checkResultOptions(files []*protogen.File) error {
	results := map[protoreflect.FullName]bool{}
	var reach func(m *protogen.Message)
	reach = func(m *protogen.Message) {
		if results[m.Desc.FullName()] {
			return
		}
		results[m.Desc.FullName()] = true
		for _, f := range m.Fields {
			if f.Message != nil {
				reach(f.Message)
			}
		}
	}
	for _, f := range files {
		for _, svc := range f.Services {
			for _, m := range svc.Methods {
				if proto.HasExtension(m.Desc.Options(), authv1.E_McpTool) {
					reach(m.Output)
				}
			}
		}
	}
	var walk func(msgs []*protogen.Message) error
	walk = func(msgs []*protogen.Message) error {
		for _, msg := range msgs {
			for _, fld := range msg.Fields {
				opts := fld.Desc.Options()
				for _, ext := range []protoreflect.ExtensionType{authv1.E_Presence, authv1.E_RawJson} {
					if proto.HasExtension(opts, ext) && !results[msg.Desc.FullName()] {
						return fmt.Errorf("%s: option (%s) is on a field that is not in an MCP tool's response", fld.Desc.FullName(), ext.TypeDescriptor().FullName())
					}
				}
				if proto.GetExtension(opts, authv1.E_RawJson).(bool) && fld.Desc.Kind() != protoreflect.StringKind {
					return fmt.Errorf("%s: a raw_json field must be a string field, which holds the stored JSON text", fld.Desc.FullName())
				}
			}
			if err := walk(msg.Messages); err != nil {
				return err
			}
		}
		return nil
	}
	for _, f := range files {
		if !f.Generate {
			continue
		}
		if err := walk(f.Messages); err != nil {
			return err
		}
	}
	return nil
}

// checkPyDefaults fails on a py_default the compat wire would not read or would read as another type: any under the
// connect wire, one on a field that is not a top-level field of an MCP tool's request, one on a field that is
// required or not a bool, string, number or enum, and a literal that is not one JSON value of the field's type.
func checkPyDefaults(files []*protogen.File, compat bool) error {
	requests := map[protoreflect.FullName]bool{}
	for _, f := range files {
		for _, svc := range f.Services {
			for _, m := range svc.Methods {
				if proto.HasExtension(m.Desc.Options(), authv1.E_McpTool) {
					requests[m.Input.Desc.FullName()] = true
				}
			}
		}
	}
	var walk func(msgs []*protogen.Message) error
	walk = func(msgs []*protogen.Message) error {
		for _, msg := range msgs {
			for _, fld := range msg.Fields {
				if !proto.HasExtension(fld.Desc.Options(), authv1.E_PyDefault) {
					continue
				}
				if err := checkPyDefault(fld, compat, requests[msg.Desc.FullName()]); err != nil {
					return fmt.Errorf("%s: option (%s) %w", fld.Desc.FullName(), authv1.E_PyDefault.TypeDescriptor().FullName(), err)
				}
			}
			if err := walk(msg.Messages); err != nil {
				return err
			}
		}
		return nil
	}
	for _, f := range files {
		if !f.Generate {
			continue
		}
		if err := walk(f.Messages); err != nil {
			return err
		}
	}
	return nil
}

func checkPyDefault(f *protogen.Field, compat, request bool) error {
	switch k := f.Desc.Kind(); {
	case !compat:
		return errors.New("is for mcp_wire=compat only")
	case !request:
		return errors.New("is only on a top-level field of an MCP tool's request")
	case f.Desc.IsList() || f.Desc.IsMap() || k == protoreflect.MessageKind || k == protoreflect.BytesKind:
		return errors.New("is only on a bool, string, number or enum field")
	}
	req, err := inputRequired(f, []protoreflect.FullName{f.Parent.Desc.FullName()})
	if err != nil {
		return err
	}
	if req {
		return errors.New("is on a required field, which takes no default")
	}
	v, err := pyDefault(f.Desc)
	if err != nil {
		return err
	}
	switch k := f.Desc.Kind(); k {
	case protoreflect.BoolKind:
		if _, ok := v.(bool); !ok {
			return errors.New("must be true or false")
		}
	case protoreflect.StringKind:
		if _, ok := v.(string); !ok {
			return errors.New("must be a JSON string")
		}
	case protoreflect.EnumKind:
		if name, ok := v.(string); !ok || f.Enum.Desc.Values().ByName(protoreflect.Name(name)) == nil {
			return fmt.Errorf("must be a JSON string naming a value of %s", f.Enum.Desc.FullName())
		}
	case protoreflect.FloatKind, protoreflect.DoubleKind:
		if _, ok := v.(json.Number); !ok {
			return errors.New("must be a JSON number")
		}
	default:
		r := intRanges[k]
		n, _ := v.(json.Number)
		i, ok := new(big.Int).SetString(string(n), 10)
		lo, _ := new(big.Int).SetString(string(r[0]), 10)
		hi, _ := new(big.Int).SetString(string(r[1]), 10)
		if !ok || i.Cmp(lo) < 0 || i.Cmp(hi) > 0 {
			return fmt.Errorf("must be an integer from %s to %s", r[0], r[1])
		}
	}
	return nil
}

// checkOneRule refuses a method whose access option sets more than one rule. Decoding keeps only the
// last member of a oneof, so this reads the request with the tenantkit options left undecoded.
func checkOneRule(in []byte) error {
	req := &pluginpb.CodeGeneratorRequest{}
	if err := (proto.UnmarshalOptions{Resolver: new(protoregistry.Types)}).Unmarshal(in, req); err != nil {
		return err
	}
	accessField := protowire.Number(authv1.E_Access.TypeDescriptor().Number())
	ruleFields := (&authv1.Access{}).ProtoReflect().Descriptor().Oneofs().ByName("rule").Fields()
	for _, f := range req.GetProtoFile() {
		if !slices.Contains(req.GetFileToGenerate(), f.GetName()) {
			continue
		}
		for _, svc := range f.GetService() {
			for _, m := range svc.GetMethod() {
				rules := map[protowire.Number]bool{}
				err := eachField(m.GetOptions().ProtoReflect().GetUnknown(), func(num protowire.Number, typ protowire.Type, v []byte) error {
					if num != accessField || typ != protowire.BytesType {
						return nil
					}
					return eachField(v, func(num protowire.Number, _ protowire.Type, _ []byte) error {
						if ruleFields.ByNumber(num) != nil {
							rules[num] = true
						}
						return nil
					})
				})
				name := strings.TrimPrefix(f.GetPackage()+"."+svc.GetName()+"."+m.GetName(), ".")
				if err != nil {
					return fmt.Errorf("%s: malformed options: %w", name, err)
				}
				if len(rules) > 1 {
					return fmt.Errorf("%s: option (tenantkit.auth.v1.access) sets more than one of permission, public, service or authenticated", name)
				}
			}
		}
	}
	return nil
}

// eachField calls fn with every field in the wire-format message b; v is the field's value bytes.
func eachField(b []byte, fn func(num protowire.Number, typ protowire.Type, v []byte) error) error {
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			return protowire.ParseError(n)
		}
		b = b[n:]
		m := protowire.ConsumeFieldValue(num, typ, b)
		if m < 0 {
			return protowire.ParseError(m)
		}
		v := b[:m]
		if typ == protowire.BytesType {
			v, _ = protowire.ConsumeBytes(v)
		}
		if err := fn(num, typ, v); err != nil {
			return err
		}
		b = b[m:]
	}
	return nil
}

var permissionPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*:[a-z][a-z0-9_]*$`)

// methodAccess reads and checks a method's tenantkit options.
func methodAccess(m *protogen.Method) (rpc.MethodAccess, error) {
	var a rpc.MethodAccess
	name := m.Desc.FullName()
	opts := m.Desc.Options()
	access, _ := proto.GetExtension(opts, authv1.E_Access).(*authv1.Access)
	if access == nil {
		return a, fmt.Errorf("%s: no (tenantkit.auth.v1.access) option; set exactly one of permission, public, service or authenticated", name)
	}
	switch rule := access.GetRule().(type) {
	case *authv1.Access_Permission:
		if !permissionPattern.MatchString(rule.Permission) {
			return a, fmt.Errorf(`%s: permission %q must be "<resource>:<action>" in lower case`, name, rule.Permission)
		}
		a.Permission = rule.Permission
	case *authv1.Access_Public:
		if !rule.Public {
			return a, fmt.Errorf("%s: public must be true when set", name)
		}
		a.Public = true
	case *authv1.Access_Service:
		if !rule.Service {
			return a, fmt.Errorf("%s: service must be true when set", name)
		}
		a.Service = true
	case *authv1.Access_Authenticated:
		if !rule.Authenticated {
			return a, fmt.Errorf("%s: authenticated must be true when set", name)
		}
		a.Authenticated = true
	default:
		return a, fmt.Errorf("%s: option (tenantkit.auth.v1.access) must set exactly one of permission, public, service or authenticated", name)
	}

	if rt := access.GetResourceType(); rt != "" {
		if a.Permission == "" {
			return a, fmt.Errorf("%s: resource_type needs a permission rule", name)
		}
		a.ResourceType = rt
	}

	for _, f := range m.Input.Fields {
		res, _ := proto.GetExtension(f.Desc.Options(), authv1.E_Resource).(*authv1.Resource)
		if res == nil {
			continue
		}
		switch {
		case access.GetResourceType() != "":
			return a, fmt.Errorf("%s: resource_type and a resource field (%s) are both set; the field already names the type", name, f.Desc.Name())
		case a.ResourceField != "":
			return a, fmt.Errorf("%s: request has more than one resource field (%s, %s)", name, a.ResourceField, f.Desc.Name())
		case res.GetType() == "":
			return a, fmt.Errorf("%s: field %s needs a resource type", name, f.Desc.Name())
		case a.Permission == "":
			return a, fmt.Errorf("%s: field %s marks a resource, which needs a permission rule", name, f.Desc.Name())
		case f.Desc.IsList() || f.Desc.IsMap() || !resourceKinds[f.Desc.Kind()]:
			return a, fmt.Errorf("%s: resource field %s must be a singular string or integer field", name, f.Desc.Name())
		}
		a.ResourceType, a.ResourceField = res.GetType(), string(f.Desc.Name())
	}

	tool, _ := proto.GetExtension(opts, authv1.E_McpTool).(*authv1.McpTool)
	if tool != nil {
		if m.Desc.IsStreamingClient() || m.Desc.IsStreamingServer() {
			return a, fmt.Errorf("%s: an MCP tool must be a unary method", name)
		}
		if a.Permission == "" {
			return a, fmt.Errorf("%s: an MCP tool needs a permission rule", name)
		}
		if strings.TrimSpace(tool.GetDescription()) == "" {
			return a, fmt.Errorf("%s: an MCP tool needs a description", name)
		}
		a.MCPTool = true
	}

	if proto.HasExtension(opts, authv1.E_Replay) {
		switch {
		case m.Desc.IsStreamingClient() || m.Desc.IsStreamingServer():
			return a, fmt.Errorf("%s: a replay method must be unary", name)
		case a.Public || a.Service:
			return a, fmt.Errorf("%s: a replay method needs a permission or authenticated rule, not public or service", name)
		}
		a.Replay = true
	}
	// The header is the handler's own, so no access rule or method shape is refused; only replay beside it.
	if proto.HasExtension(opts, authv1.E_OwnIdempotencyKey) {
		if a.Replay {
			return a, fmt.Errorf("%s: own_idempotency_key and replay are both set; the Idempotency-Key is either the method's own or replayed", name)
		}
		a.OwnIdempotencyKey = true
	}
	return a, nil
}

func toolDescription(m *protogen.Method) string {
	tool, _ := proto.GetExtension(m.Desc.Options(), authv1.E_McpTool).(*authv1.McpTool)
	return strings.TrimSpace(tool.GetDescription())
}

// permConst names the constant for a permission: "report_item:write" becomes PermReportItemWrite.
func permConst(permission string) string {
	var b strings.Builder
	b.WriteString("Perm")
	for _, part := range strings.FieldsFunc(permission, func(r rune) bool { return r == ':' || r == '_' }) {
		b.WriteString(strings.ToUpper(part[:1]) + part[1:])
	}
	return b.String()
}

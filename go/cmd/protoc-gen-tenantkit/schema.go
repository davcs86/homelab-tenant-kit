package main

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"buf.build/gen/go/bufbuild/protovalidate/protocolbuffers/go/buf/validate"
	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	authv1 "github.com/davcs86/homelab-tenant-kit/go/gen/tenantkit/auth/v1"
)

// schemaMode is what a schema describes: a connect input, or a compat input or output, which name fields as proto
// does and carry pydantic's titles.
type schemaMode int

const (
	connectInput schemaMode = iota
	compatInput
	compatOutput
)

// inputSchema returns the JSON Schema of a request message as protojson reads it, narrowed by the
// protovalidate rules it can state. A field is required when its rules refuse it unset.
func inputSchema(m *protogen.Message, mode schemaMode) (map[string]any, error) {
	return messageSchema(m, nil, mode)
}

// outputSchema returns the JSON Schema of a result as the compat wire writes it: a field is required unless
// its presence is OMIT_UNSET, and may be null when NULL_UNSET.
func outputSchema(m *protogen.Message) (map[string]any, error) {
	s, err := messageSchema(m, nil, compatOutput)
	if err == nil {
		s["title"] = string(m.Desc.Name())
	}
	return s, err
}

func messageSchema(m *protogen.Message, parents []protoreflect.FullName, mode schemaMode) (map[string]any, error) {
	for _, p := range parents {
		if p == m.Desc.FullName() {
			return nil, fmt.Errorf("message %s is recursive, which a tool input cannot be", m.Desc.FullName())
		}
	}
	parents = append(parents, m.Desc.FullName())
	props := map[string]any{}
	var required []any
	for _, f := range m.Fields {
		name := fieldName(f.Desc, mode)
		s, err := fieldSchema(f, parents, mode)
		if err != nil {
			return nil, err
		}
		if mode == compatOutput {
			p := presence(f.Desc)
			if p != authv1.Presence_PRESENCE_OMIT_UNSET {
				required = append(required, name)
			}
			if p == authv1.Presence_PRESENCE_NULL_UNSET {
				s = map[string]any{"anyOf": []any{s, map[string]any{"type": "null"}}}
			}
		} else if rules := activeRules(f.Desc); rules != nil {
			if rules.GetRequired() {
				requireNonZero(f.Desc, s)
			}
			if rules.GetRequired() || (!f.Desc.HasPresence() && zeroFails(f.Desc, s)) {
				required = append(required, name)
			}
		}
		if c := commentText(f.Comments.Leading); c != "" {
			s["description"] = c
		}
		if mode != connectInput {
			s["title"] = pyTitle(string(f.Desc.Name()))
		}
		if mode == compatInput && !slices.Contains(required, any(name)) {
			s["default"] = zeroDefault(f.Desc)
		}
		props[name] = s
	}
	s := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		s["required"] = required
	}
	if all := oneofSchemas(m, mode); len(all) > 0 && mode != compatOutput {
		s["allOf"] = all
	}
	return s, nil
}

func fieldName(fd protoreflect.FieldDescriptor, mode schemaMode) string {
	if mode == connectInput {
		return fd.JSONName()
	}
	return string(fd.Name())
}

// presence is the field's (tenantkit.auth.v1.presence), ALWAYS when unset.
func presence(fd protoreflect.FieldDescriptor) authv1.Presence {
	if p := proto.GetExtension(fd.Options(), authv1.E_Presence).(authv1.Presence); p != authv1.Presence_PRESENCE_UNSPECIFIED {
		return p
	}
	return authv1.Presence_PRESENCE_ALWAYS
}

var int64Kinds = map[protoreflect.Kind]bool{
	protoreflect.Int64Kind: true, protoreflect.Sint64Kind: true, protoreflect.Sfixed64Kind: true,
	protoreflect.Uint64Kind: true, protoreflect.Fixed64Kind: true,
}

// resultFields lists how the compat wire writes each field the result out reaches: a message's fields in order, then
// the messages they hold. Well-known types are written by protojson and are not listed.
func resultFields(out *protogen.Message) []fieldInfo {
	var infos []fieldInfo
	seen := map[protoreflect.FullName]bool{}
	var add func(m *protogen.Message)
	add = func(m *protogen.Message) {
		if seen[m.Desc.FullName()] || m.Desc.FullName().Parent() == "google.protobuf" {
			return
		}
		seen[m.Desc.FullName()] = true
		var next []*protogen.Message
		for _, f := range m.Fields {
			v := f
			if f.Desc.IsMap() {
				v = f.Message.Fields[1]
			}
			infos = append(infos, fieldInfo{
				Field:    string(f.Desc.FullName()),
				Presence: strings.TrimPrefix(presence(f.Desc).String(), "PRESENCE_"),
				RawJSON:  proto.GetExtension(f.Desc.Options(), authv1.E_RawJson).(bool),
				Int64:    int64Kinds[v.Desc.Kind()],
			})
			if v.Message != nil {
				next = append(next, v.Message)
			}
		}
		for _, n := range next {
			add(n)
		}
	}
	add(out)
	return infos
}

// pyTitle is pydantic's title for a field name: Python's str.title(), then underscores as spaces.
func pyTitle(name string) string {
	var b strings.Builder
	cased := false
	for _, r := range name {
		if cased {
			r = unicode.ToLower(r)
		} else {
			r = unicode.ToUpper(r)
		}
		b.WriteRune(r)
		cased = unicode.IsUpper(r) || unicode.IsLower(r)
	}
	return strings.ReplaceAll(b.String(), "_", " ")
}

// zeroDefault is the default of a field a compat input does not require: its proto zero value, null with presence.
func zeroDefault(fd protoreflect.FieldDescriptor) any {
	switch {
	case fd.IsList():
		return []any{}
	case fd.IsMap():
		return map[string]any{}
	case fd.HasPresence():
		return nil
	case fd.Kind() == protoreflect.BoolKind:
		return false
	case fd.Kind() == protoreflect.StringKind || fd.Kind() == protoreflect.BytesKind:
		return ""
	case fd.Kind() == protoreflect.EnumKind:
		return string(fd.Enum().Values().ByNumber(0).Name())
	}
	return zero
}

// activeRules returns the field's protovalidate rules, or nil when it has none or they may skip a set
// field. Under IGNORE_IF_ZERO_VALUE the zero value passes any bound, so the schema states no bound.
func activeRules(fd protoreflect.FieldDescriptor) *validate.FieldRules {
	rules, _ := proto.GetExtension(fd.Options(), validate.E_Field).(*validate.FieldRules)
	if rules.GetIgnore() == validate.Ignore_IGNORE_ALWAYS || rules.GetIgnore() == validate.Ignore_IGNORE_IF_ZERO_VALUE {
		return nil
	}
	return rules
}

// oneofSchemas states that at most one member of each oneof is given, and one when its rules require it.
func oneofSchemas(m *protogen.Message, mode schemaMode) []any {
	var out []any
	for _, o := range m.Oneofs {
		if o.Desc.IsSynthetic() {
			continue
		}
		var names []string
		for _, f := range o.Fields {
			names = append(names, fieldName(f.Desc, mode))
		}
		var pairs []any
		for i := range names {
			for _, b := range names[i+1:] {
				pairs = append(pairs, map[string]any{"required": []any{names[i], b}})
			}
		}
		if len(pairs) > 0 {
			out = append(out, map[string]any{"not": map[string]any{"anyOf": pairs}})
		}
		if rules, _ := proto.GetExtension(o.Desc.Options(), validate.E_Oneof).(*validate.OneofRules); rules.GetRequired() {
			var one []any
			for _, n := range names {
				one = append(one, map[string]any{"required": []any{n}})
			}
			out = append(out, map[string]any{"anyOf": one})
		}
	}
	return out
}

func fieldSchema(f *protogen.Field, parents []protoreflect.FullName, mode schemaMode) (map[string]any, error) {
	rules := activeRules(f.Desc)
	if f.Desc.IsMap() {
		v, err := singularSchema(f.Message.Fields[1], parents, rules.GetMap().GetValues(), mode)
		if err != nil {
			return nil, err
		}
		s := map[string]any{"type": "object", "additionalProperties": v}
		if r := rules.GetMap(); r != nil {
			setCount(s, r.ProtoReflect(), "min_pairs", "minProperties")
			setCount(s, r.ProtoReflect(), "max_pairs", "maxProperties")
		}
		return s, nil
	}
	if f.Desc.IsList() {
		item, err := singularSchema(f, parents, rules.GetRepeated().GetItems(), mode)
		if err != nil {
			return nil, err
		}
		s := map[string]any{"type": "array", "items": item}
		if r := rules.GetRepeated(); r != nil {
			setCount(s, r.ProtoReflect(), "min_items", "minItems")
			setCount(s, r.ProtoReflect(), "max_items", "maxItems")
			if r.GetUnique() {
				s["uniqueItems"] = true
			}
		}
		return s, nil
	}
	return singularSchema(f, parents, rules, mode)
}

const (
	minInt32, maxInt32 = json.Number("-2147483648"), json.Number("2147483647")
	maxUint32          = json.Number("4294967295")
	minInt64, maxInt64 = json.Number("-9223372036854775808"), json.Number("9223372036854775807")
	maxUint64          = json.Number("18446744073709551615")
	zero               = json.Number("0")
)

// intRanges are the values protojson accepts for each integer kind.
var intRanges = map[protoreflect.Kind][2]json.Number{
	protoreflect.Int32Kind: {minInt32, maxInt32}, protoreflect.Sint32Kind: {minInt32, maxInt32},
	protoreflect.Sfixed32Kind: {minInt32, maxInt32},
	protoreflect.Uint32Kind:   {zero, maxUint32}, protoreflect.Fixed32Kind: {zero, maxUint32},
	protoreflect.Int64Kind: {minInt64, maxInt64}, protoreflect.Sint64Kind: {minInt64, maxInt64},
	protoreflect.Sfixed64Kind: {minInt64, maxInt64},
	protoreflect.Uint64Kind:   {zero, maxUint64}, protoreflect.Fixed64Kind: {zero, maxUint64},
}

// singularSchema is the schema of one value of f, narrowed by rules (nil for none).
func singularSchema(f *protogen.Field, parents []protoreflect.FullName, rules *validate.FieldRules, mode schemaMode) (map[string]any, error) {
	switch k := f.Desc.Kind(); k {
	case protoreflect.BoolKind:
		s := map[string]any{"type": "boolean"}
		if r := rules.GetBool(); r != nil && r.Const != nil {
			s["const"] = r.GetConst()
		}
		return s, nil
	case protoreflect.StringKind:
		s := map[string]any{"type": "string"}
		stringRules(s, rules.GetString())
		return s, nil
	case protoreflect.BytesKind:
		return map[string]any{"type": "string", "contentEncoding": "base64"}, nil
	case protoreflect.FloatKind, protoreflect.DoubleKind:
		s := map[string]any{"type": "number"}
		numberRules(s, typeRules(rules))
		return s, nil
	case protoreflect.EnumKind:
		return enumSchema(f.Enum, rules.GetEnum()), nil
	case protoreflect.MessageKind:
		switch name := f.Message.Desc.FullName(); {
		case name == "google.protobuf.Timestamp":
			return map[string]any{"type": "string", "format": "date-time"}, nil
		case name == "google.protobuf.Duration":
			return map[string]any{"type": "string", "pattern": `^-?[0-9]+(\.[0-9]{1,9})?s$`}, nil
		case name.Parent() == "google.protobuf":
			return nil, fmt.Errorf("field %s: %s is not supported in a tool input", f.Desc.FullName(), name)
		}
		return messageSchema(f.Message, parents, mode)
	}
	if r, ok := intRanges[f.Desc.Kind()]; ok {
		s := map[string]any{"type": "integer", "minimum": r[0], "maximum": r[1]}
		numberRules(s, typeRules(rules))
		return s, nil
	}
	return nil, fmt.Errorf("field %s: kind %s is not supported in a tool input", f.Desc.FullName(), f.Desc.Kind())
}

// typeRules returns the type-specific rules message of rules (Int32Rules, DoubleRules, ...), or nil.
func typeRules(rules *validate.FieldRules) protoreflect.Message {
	if rules == nil {
		return nil
	}
	m := rules.ProtoReflect()
	fd := m.WhichOneof(m.Descriptor().Oneofs().ByName("type"))
	if fd == nil || fd.Kind() != protoreflect.MessageKind {
		return nil
	}
	return m.Get(fd).Message()
}

// numberRules states const, in, not_in and the bounds. A lower bound above the upper one is
// protovalidate's "outside the range", which becomes a choice of the two half-lines.
func numberRules(s map[string]any, r protoreflect.Message) {
	if r == nil {
		return
	}
	if v, ok := ruleNumber(r, "const"); ok {
		s["const"] = v
	}
	if in := ruleNumbers(r, "in"); len(in) > 0 {
		s["enum"] = in
	}
	if out := ruleNumbers(r, "not_in"); len(out) > 0 {
		s["not"] = map[string]any{"enum": out}
	}
	lower, upper := map[string]any{}, map[string]any{}
	var lo, hi json.Number
	if v, ok := ruleNumber(r, "gt"); ok {
		lower["exclusiveMinimum"], lo = v, v
	} else if v, ok := ruleNumber(r, "gte"); ok {
		lower["minimum"], lo = v, v
	}
	if v, ok := ruleNumber(r, "lt"); ok {
		upper["exclusiveMaximum"], hi = v, v
	} else if v, ok := ruleNumber(r, "lte"); ok {
		upper["maximum"], hi = v, v
	}
	if lo != "" && hi != "" && less(hi, lo) {
		s["anyOf"] = []any{lower, upper}
		return
	}
	for k, v := range lower {
		s[k] = v
	}
	for k, v := range upper {
		s[k] = v
	}
}

func less(a, b json.Number) bool {
	x, _ := a.Float64()
	y, _ := b.Float64()
	return x < y
}

func ruleNumber(r protoreflect.Message, name protoreflect.Name) (json.Number, bool) {
	fd := r.Descriptor().Fields().ByName(name)
	if fd == nil || fd.IsList() || !r.Has(fd) {
		return "", false
	}
	return number(r.Get(fd))
}

func ruleNumbers(r protoreflect.Message, name protoreflect.Name) []any {
	fd := r.Descriptor().Fields().ByName(name)
	if fd == nil || !fd.IsList() {
		return nil
	}
	var out []any
	l := r.Get(fd).List()
	for i := range l.Len() {
		if n, ok := number(l.Get(i)); ok {
			out = append(out, n)
		}
	}
	return out
}

// number writes v as JSON; a NaN or infinite value has no JSON form and is left out.
func number(v protoreflect.Value) (json.Number, bool) {
	switch x := v.Interface().(type) {
	case float32:
		if math.IsNaN(float64(x)) || math.IsInf(float64(x), 0) {
			return "", false
		}
		return json.Number(strconv.FormatFloat(float64(x), 'g', -1, 32)), true
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return "", false
		}
		return json.Number(strconv.FormatFloat(x, 'g', -1, 64)), true
	default:
		return json.Number(fmt.Sprint(x)), true
	}
}

// stringFormats are the well-known string rules a JSON Schema format states.
var stringFormats = map[protoreflect.Name]string{
	"email": "email", "hostname": "hostname", "ipv4": "ipv4", "ipv6": "ipv6", "uri": "uri", "uuid": "uuid",
}

func stringRules(s map[string]any, r *validate.StringRules) {
	if r == nil {
		return
	}
	m := r.ProtoReflect()
	if r.Const != nil {
		s["const"] = r.GetConst()
	}
	if r.Len != nil {
		n := json.Number(strconv.FormatUint(r.GetLen(), 10))
		s["minLength"], s["maxLength"] = n, n
	}
	setCount(s, m, "min_len", "minLength")
	setCount(s, m, "max_len", "maxLength")
	if len(r.GetIn()) > 0 {
		s["enum"] = strs(r.GetIn())
	}
	if len(r.GetNotIn()) > 0 {
		s["not"] = map[string]any{"enum": strs(r.GetNotIn())}
	}
	if fd := m.WhichOneof(m.Descriptor().Oneofs().ByName("well_known")); fd != nil && m.Get(fd).Interface() == true {
		if f, ok := stringFormats[fd.Name()]; ok {
			s["format"] = f
		}
	}
}

func strs(ss []string) []any {
	out := make([]any, len(ss))
	for i, v := range ss {
		out[i] = v
	}
	return out
}

func setCount(s map[string]any, r protoreflect.Message, rule protoreflect.Name, keyword string) {
	if fd := r.Descriptor().Fields().ByName(rule); fd != nil && r.Has(fd) {
		s[keyword] = json.Number(strconv.FormatUint(r.Get(fd).Uint(), 10))
	}
}

// enumSchema lists the value names protojson reads, narrowed to const or in, without not_in.
func enumSchema(e *protogen.Enum, r *validate.EnumRules) map[string]any {
	var names []any
	for _, v := range e.Values {
		n := int32(v.Desc.Number())
		switch {
		case r != nil && r.Const != nil && n != r.GetConst():
		case len(r.GetIn()) > 0 && !slices.Contains(r.GetIn(), n):
		case slices.Contains(r.GetNotIn(), n):
		default:
			names = append(names, string(v.Desc.Name()))
		}
	}
	return map[string]any{"type": "string", "enum": names}
}

// requireNonZero narrows s so that it refuses the zero value, as protovalidate's required does.
func requireNonZero(fd protoreflect.FieldDescriptor, s map[string]any) {
	switch {
	case fd.IsMap():
		s["minProperties"] = atLeastOne(s["minProperties"])
	case fd.IsList():
		s["minItems"] = atLeastOne(s["minItems"])
	case fd.Kind() == protoreflect.StringKind || fd.Kind() == protoreflect.BytesKind:
		s["minLength"] = atLeastOne(s["minLength"])
	case fd.Kind() == protoreflect.BoolKind:
		s["const"] = true
	case fd.Kind() == protoreflect.EnumKind:
		zeroName := string(fd.Enum().Values().ByNumber(0).Name())
		names, _ := s["enum"].([]any)
		s["enum"] = slices.DeleteFunc(slices.Clone(names), func(n any) bool { return n == zeroName })
	case fd.Kind() != protoreflect.MessageKind:
		if not, ok := s["not"]; ok {
			s["not"] = map[string]any{"anyOf": []any{not, map[string]any{"const": zero}}}
		} else {
			s["not"] = map[string]any{"const": zero}
		}
	}
}

func atLeastOne(have any) json.Number {
	if h, ok := have.(json.Number); ok && h != zero {
		return h
	}
	return "1"
}

// zeroFails reports whether the zero value of fd breaks the bounds s states. A field without presence
// is checked even when unset, so such a field is required.
func zeroFails(fd protoreflect.FieldDescriptor, s map[string]any) bool {
	switch {
	case fd.IsMap():
		return positive(s["minProperties"])
	case fd.IsList():
		return positive(s["minItems"])
	case fd.Kind() == protoreflect.EnumKind:
		names, _ := s["enum"].([]any)
		return !slices.Contains(names, any(string(fd.Enum().Values().ByNumber(0).Name())))
	case fd.Kind() == protoreflect.StringKind:
		if _, ok := s["format"]; ok {
			return true
		}
		if c, ok := s["const"]; ok && c != "" {
			return true
		}
		if in, ok := s["enum"].([]any); ok && !slices.Contains(in, any("")) {
			return true
		}
		if not, ok := s["not"].(map[string]any); ok {
			if out, ok := not["enum"].([]any); ok && slices.Contains(out, any("")) {
				return true
			}
		}
		return positive(s["minLength"])
	case fd.Kind() == protoreflect.BoolKind:
		return s["const"] == true
	case fd.Kind() == protoreflect.BytesKind || fd.Kind() == protoreflect.MessageKind:
		return false
	}
	return !acceptsZero(s)
}

func positive(v any) bool {
	n, ok := v.(json.Number)
	return ok && n != zero
}

// acceptsZero reports whether a number schema built by numberRules accepts 0.
func acceptsZero(s map[string]any) bool {
	f := func(k string) (float64, bool) {
		n, ok := s[k].(json.Number)
		if !ok {
			return 0, false
		}
		v, err := n.Float64()
		return v, err == nil
	}
	if v, ok := f("const"); ok && v != 0 {
		return false
	}
	if v, ok := f("minimum"); ok && v > 0 {
		return false
	}
	if v, ok := f("maximum"); ok && v < 0 {
		return false
	}
	if v, ok := f("exclusiveMinimum"); ok && v >= 0 {
		return false
	}
	if v, ok := f("exclusiveMaximum"); ok && v <= 0 {
		return false
	}
	if in, ok := s["enum"].([]any); ok && !slices.ContainsFunc(in, isZero) {
		return false
	}
	if not, ok := s["not"].(map[string]any); ok {
		if out, ok := not["enum"].([]any); ok && slices.ContainsFunc(out, isZero) {
			return false
		}
	}
	if alts, ok := s["anyOf"].([]any); ok {
		return slices.ContainsFunc(alts, func(a any) bool { return acceptsZero(a.(map[string]any)) })
	}
	return true
}

func isZero(v any) bool {
	n, ok := v.(json.Number)
	if !ok {
		return false
	}
	f, err := n.Float64()
	return err == nil && f == 0
}

func commentText(c protogen.Comments) string {
	lines := strings.Split(strings.TrimSpace(string(c)), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSpace(l)
	}
	return strings.Join(lines, " ")
}

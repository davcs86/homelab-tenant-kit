package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"unicode"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	authv1 "github.com/davcs86/homelab-tenant-kit/go/gen/tenantkit/auth/v1"
)

// pySchema is pydantic's schema of m as a Python tool's arguments (input) or TypedDict result: types only, properties
// in field order, nested messages under $defs, every other key sorted.
func pySchema(m *protogen.Message, input bool) (map[string]any, error) {
	d := pyDefs{schemas: map[string]any{}, owners: map[string]protoreflect.FullName{}}
	s, err := d.message(m, input, nil)
	if err == nil && len(d.schemas) > 0 {
		s["$defs"] = d.schemas
	}
	return s, err
}

type pyDefs struct {
	schemas map[string]any
	owners  map[string]protoreflect.FullName
}

func (d pyDefs) message(m *protogen.Message, input bool, parents []protoreflect.FullName) (map[string]any, error) {
	for _, p := range parents {
		if p == m.Desc.FullName() {
			return nil, fmt.Errorf("message %s is recursive, which a tool input cannot be", m.Desc.FullName())
		}
	}
	parents = append(parents, m.Desc.FullName())
	props := pyProps{}
	required := []any{}
	for _, f := range m.Fields {
		name := string(f.Desc.Name())
		s, err := d.field(f, input, parents)
		if err != nil {
			return nil, err
		}
		req, nullable := presence(f.Desc) != authv1.Presence_PRESENCE_OMIT_UNSET, presence(f.Desc) == authv1.Presence_PRESENCE_NULL_UNSET
		if input {
			if req, err = inputRequired(f, parents); err != nil {
				return nil, err
			}
			nullable = !req && f.Desc.HasPresence()
		}
		if nullable {
			s = map[string]any{"anyOf": []any{s, map[string]any{"type": "null"}}}
		}
		if c := commentText(f.Comments.Leading); c != "" {
			s["description"] = c
		}
		// pydantic leaves a field holding a model untitled.
		if f.Message == nil || f.Desc.IsList() || f.Desc.IsMap() || f.Message.Desc.FullName().Parent() == "google.protobuf" {
			s["title"] = pyTitle(name)
		}
		if input && !req {
			if s["default"], err = pyDefault(f.Desc); err != nil {
				return nil, err
			}
		}
		if req {
			required = append(required, name)
		}
		props = append(props, pyProp{name, s})
	}
	s := map[string]any{"type": "object", "properties": props, "title": string(m.Desc.Name())}
	if len(required) > 0 {
		s["required"] = required
	}
	return s, nil
}

// inputRequired is whether a Python tool declares the argument without a default: the connect schema requires it.
func inputRequired(f *protogen.Field, parents []protoreflect.FullName) (bool, error) {
	rules := activeRules(f.Desc)
	if rules == nil {
		return false, nil
	}
	s, err := fieldSchema(f, parents)
	return rules.GetRequired() || (!f.Desc.HasPresence() && zeroFails(f.Desc, s)), err
}

func (d pyDefs) field(f *protogen.Field, input bool, parents []protoreflect.FullName) (map[string]any, error) {
	raw := proto.GetExtension(f.Desc.Options(), authv1.E_RawJson).(bool)
	switch {
	case f.Desc.IsMap():
		v, err := d.single(f.Message.Fields[1], raw, input, parents)
		return map[string]any{"type": "object", "additionalProperties": v}, err
	case f.Desc.IsList():
		item, err := d.single(f, raw, input, parents)
		return map[string]any{"type": "array", "items": item}, err
	}
	return d.single(f, raw, input, parents)
}

// single is the schema of one value of f; a raw_json value is any JSON, which pydantic's Any leaves untyped.
func (d pyDefs) single(f *protogen.Field, raw, input bool, parents []protoreflect.FullName) (map[string]any, error) {
	switch f.Desc.Kind() {
	case protoreflect.BoolKind:
		return map[string]any{"type": "boolean"}, nil
	case protoreflect.StringKind:
		if raw {
			return map[string]any{}, nil
		}
		return map[string]any{"type": "string"}, nil
	case protoreflect.BytesKind:
		return map[string]any{"type": "string", "contentEncoding": "base64"}, nil
	case protoreflect.FloatKind, protoreflect.DoubleKind:
		return map[string]any{"type": "number"}, nil
	case protoreflect.EnumKind:
		return enumSchema(f.Enum, nil), nil
	case protoreflect.MessageKind:
		switch name := f.Message.Desc.FullName(); {
		case name == "google.protobuf.Timestamp":
			return map[string]any{"type": "string", "format": "date-time"}, nil
		case name == "google.protobuf.Duration":
			return map[string]any{"type": "string", "pattern": `^-?[0-9]+(\.[0-9]{1,9})?s$`}, nil
		case name.Parent() == "google.protobuf":
			return nil, fmt.Errorf("field %s: %s is not supported in a tool", f.Desc.FullName(), name)
		}
		def := string(f.Message.Desc.Name())
		switch owner, ok := d.owners[def]; {
		case ok && owner != f.Message.Desc.FullName():
			return nil, fmt.Errorf("messages %s and %s would both be $defs/%s", owner, f.Message.Desc.FullName(), def)
		case !ok:
			d.owners[def] = f.Message.Desc.FullName()
			s, err := d.message(f.Message, input, parents)
			if err != nil {
				return nil, err
			}
			d.schemas[def] = s
		}
		return map[string]any{"$ref": "#/$defs/" + def}, nil
	}
	if _, ok := intRanges[f.Desc.Kind()]; ok {
		return map[string]any{"type": "integer"}, nil
	}
	return nil, fmt.Errorf("field %s: kind %s is not supported in a tool", f.Desc.FullName(), f.Desc.Kind())
}

// pyProps are properties in field order, as pydantic writes them.
type pyProps []pyProp

type pyProp struct {
	name   string
	schema map[string]any
}

func (p pyProps) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, prop := range p {
		if i > 0 {
			b.WriteByte(',')
		}
		k, err := json.Marshal(prop.name)
		if err != nil {
			return nil, err
		}
		v, err := json.Marshal(prop.schema)
		if err != nil {
			return nil, err
		}
		b.Write(k)
		b.WriteByte(':')
		b.Write(v)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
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

// pyDefault is the default of an argument the schema does not require: its py_default literal, numbers as written, or
// else zeroDefault.
func pyDefault(fd protoreflect.FieldDescriptor) (any, error) {
	if !proto.HasExtension(fd.Options(), authv1.E_PyDefault) {
		return zeroDefault(fd), nil
	}
	lit := proto.GetExtension(fd.Options(), authv1.E_PyDefault).(string)
	dec := json.NewDecoder(strings.NewReader(lit))
	dec.UseNumber()
	var v any
	if !json.Valid([]byte(lit)) || dec.Decode(&v) != nil {
		return nil, fmt.Errorf("must be one JSON literal, not %q", lit)
	}
	return v, nil
}

// zeroDefault is the default of an argument the schema does not require: its proto zero value, as Python writes it,
// and null with presence.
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
	case fd.Kind() == protoreflect.FloatKind || fd.Kind() == protoreflect.DoubleKind:
		return json.Number("0.0")
	}
	return zero
}

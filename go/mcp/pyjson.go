package mcp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"strconv"
	"strings"
	"unicode/utf16"
)

// A Python JSON value is nil, bool, string, pyInt, float64, []any or *pyObject: what json.loads returns.

// pyObject is a JSON object as a Python dict holds it: keys in first-seen order, a duplicate key's last value.
type pyObject struct {
	keys []string
	vals map[string]any
}

// pyInt is a JSON integer as Python holds it: exact, written in canonical decimal.
type pyInt string

// pyObj builds an object from key, value pairs, in order.
func pyObj(kv ...any) *pyObject {
	o := &pyObject{vals: map[string]any{}}
	for i := 0; i < len(kv); i += 2 {
		o.set(kv[i].(string), kv[i+1])
	}
	return o
}

func (o *pyObject) set(k string, v any) {
	if _, ok := o.vals[k]; !ok {
		o.keys = append(o.keys, k)
	}
	o.vals[k] = v
}

// parsePy reads data as Python's json.loads does: an integer stays exact, a number with a fraction or exponent is a
// float, and an object keeps its first key order with the last duplicate's value.
func parsePy(data []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	v, err := parsePyValue(dec)
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("mcp: data after the JSON value")
	}
	return v, nil
}

func parsePyValue(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch t := tok.(type) {
	case json.Number:
		return pyNumber(string(t))
	case json.Delim:
		if t == '[' {
			list := []any{}
			for dec.More() {
				v, err := parsePyValue(dec)
				if err != nil {
					return nil, err
				}
				list = append(list, v)
			}
			_, err := dec.Token()
			return list, err
		}
		o := pyObj()
		for dec.More() {
			k, err := dec.Token()
			if err != nil {
				return nil, err
			}
			v, err := parsePyValue(dec)
			if err != nil {
				return nil, err
			}
			o.set(k.(string), v)
		}
		_, err := dec.Token()
		return o, err
	}
	return tok, nil
}

func pyNumber(s string) (any, error) {
	if strings.ContainsAny(s, ".eE") {
		f, err := strconv.ParseFloat(s, 64)
		if err != nil && !errors.Is(err, strconv.ErrRange) {
			return nil, err
		}
		return f, nil
	}
	n, ok := new(big.Int).SetString(s, 10)
	if !ok {
		return nil, fmt.Errorf("mcp: %q is not an integer", s)
	}
	return pyInt(n.String()), nil
}

// pyStyle is how Python writes JSON: json.dumps (repr floats, ASCII only) or pydantic's (its floats, raw non-ASCII);
// indent 2 is pydantic's to_json(indent=2), 0 compact.
type pyStyle struct {
	repr, ascii bool
	indent      int
}

func appendPy(b []byte, v any, st pyStyle, depth int) []byte {
	newline := func(b []byte, depth int) []byte {
		if st.indent == 0 {
			return b
		}
		return append(append(b, '\n'), strings.Repeat(" ", st.indent*depth)...)
	}
	switch x := v.(type) {
	case nil:
		return append(b, "null"...)
	case bool:
		return strconv.AppendBool(b, x)
	case string:
		return appendPyString(b, x, st.ascii)
	case pyInt:
		return append(b, x...)
	case float64:
		return append(b, pyFloat(x, st.repr)...)
	case []any:
		if len(x) == 0 {
			return append(b, "[]"...)
		}
		b = append(b, '[')
		for i, e := range x {
			if i > 0 {
				b = append(b, ',')
			}
			b = appendPy(newline(b, depth+1), e, st, depth+1)
		}
		return append(newline(b, depth), ']')
	case *pyObject:
		if len(x.keys) == 0 {
			return append(b, "{}"...)
		}
		b = append(b, '{')
		for i, k := range x.keys {
			if i > 0 {
				b = append(b, ',')
			}
			b = append(appendPyString(newline(b, depth+1), k, st.ascii), ':')
			if st.indent > 0 {
				b = append(b, ' ')
			}
			b = appendPy(b, x.vals[k], st, depth+1)
		}
		return append(newline(b, depth), '}')
	}
	panic(fmt.Sprintf("mcp: %T is not a Python JSON value", v))
}

// appendPyString escapes as both writers do; ascii also escapes everything outside printable ASCII, as json.dumps.
func appendPyString(b []byte, s string, ascii bool) []byte {
	b = append(b, '"')
	for _, r := range s {
		switch r {
		case '"':
			b = append(b, `\"`...)
		case '\\':
			b = append(b, `\\`...)
		case '\n':
			b = append(b, `\n`...)
		case '\r':
			b = append(b, `\r`...)
		case '\t':
			b = append(b, `\t`...)
		case '\b':
			b = append(b, `\b`...)
		case '\f':
			b = append(b, `\f`...)
		default:
			switch {
			case r < 0x20 || (ascii && r > 0x7e && r <= 0xffff):
				b = fmt.Appendf(b, `\u%04x`, r)
			case ascii && r > 0xffff:
				hi, lo := utf16.EncodeRune(r)
				b = fmt.Appendf(b, `\u%04x\u%04x`, hi, lo)
			default:
				b = append(b, string(r)...)
			}
		}
	}
	return append(b, '"')
}

// pyFloat writes f as Python's float repr (repr) or as pydantic does; both use the shortest round-trip digits.
func pyFloat(f float64, repr bool) string {
	switch {
	case math.IsNaN(f) && repr:
		return "NaN"
	case math.IsInf(f, 1) && repr:
		return "Infinity"
	case math.IsInf(f, -1) && repr:
		return "-Infinity"
	case math.IsNaN(f) || math.IsInf(f, 0):
		return "null"
	}
	sign := ""
	if math.Signbit(f) {
		sign = "-"
	}
	if f == 0 {
		return sign + "0.0"
	}
	mant, exp, _ := strings.Cut(strconv.FormatFloat(math.Abs(f), 'e', -1, 64), "e")
	digits := strings.Replace(mant, ".", "", 1)
	e, _ := strconv.Atoi(exp)
	point := e + 1 // digits before the decimal point
	fixed := -5 < point && point <= 16
	if repr {
		fixed = -4 < point && point <= 16
	}
	if fixed {
		switch {
		case point <= 0:
			return sign + "0." + strings.Repeat("0", -point) + digits
		case point >= len(digits):
			return sign + digits + strings.Repeat("0", point-len(digits)) + ".0"
		}
		return sign + digits[:point] + "." + digits[point:]
	}
	out := sign + digits[:1]
	if len(digits) > 1 {
		out += "." + digits[1:]
	}
	esign := "+"
	if e < 0 {
		esign, e = "-", -e
	}
	if repr {
		return fmt.Sprintf("%se%s%02d", out, esign, e)
	}
	return fmt.Sprintf("%se%s%d", out, esign, e)
}

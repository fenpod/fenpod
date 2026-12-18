// Package pyjson decodes JSON while preserving object key order and number literals, and
// encodes values byte-for-byte like Python's json.dumps. Maintainer commands use it so files
// formerly rewritten by Python scripts (fenpod-catalog.json, image-manifest.json, signature
// sidecars) keep identical formatting, and so the catalog signing canonicalization matches the
// historical Python signer exactly.
package pyjson

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"math/big"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Object is a JSON object that remembers key insertion order (like a Python dict).
type Object struct {
	keys []string
	vals map[string]any
}

// NewObject returns an empty ordered object.
func NewObject() *Object { return &Object{vals: map[string]any{}} }

// Obj builds an ordered object from alternating key, value pairs.
func Obj(kv ...any) *Object {
	if len(kv)%2 != 0 {
		panic("pyjson.Obj: odd number of arguments")
	}
	o := NewObject()
	for i := 0; i < len(kv); i += 2 {
		o.Set(kv[i].(string), kv[i+1])
	}
	return o
}

// Keys returns the keys in insertion order.
func (o *Object) Keys() []string { return append([]string(nil), o.keys...) }

// Len returns the number of keys.
func (o *Object) Len() int { return len(o.keys) }

// Get returns the value for key.
func (o *Object) Get(key string) (any, bool) {
	v, ok := o.vals[key]
	return v, ok
}

// Set assigns key, keeping its original position when it already exists (Python dict semantics).
func (o *Object) Set(key string, val any) {
	if _, ok := o.vals[key]; !ok {
		o.keys = append(o.keys, key)
	}
	o.vals[key] = val
}

// Delete removes key.
func (o *Object) Delete(key string) {
	if _, ok := o.vals[key]; !ok {
		return
	}
	delete(o.vals, key)
	for i, k := range o.keys {
		if k == key {
			o.keys = append(o.keys[:i], o.keys[i+1:]...)
			break
		}
	}
}

// GetObject returns the value for key when it is an object.
func (o *Object) GetObject(key string) (*Object, bool) {
	v, ok := o.vals[key].(*Object)
	return v, ok
}

// GetString returns the value for key when it is a string.
func (o *Object) GetString(key string) (string, bool) {
	v, ok := o.vals[key].(string)
	return v, ok
}

// Decode parses JSON into *Object, []any, string, json.Number, bool and nil values.
// Duplicate keys keep their first position and last value, like Python's json.loads.
func Decode(raw []byte) (any, error) {
	if !utf8.Valid(raw) {
		return nil, fmt.Errorf("JSON is not valid UTF-8")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	v, err := decodeValue(dec)
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("invalid JSON: trailing data after top-level value")
	}
	return v, nil
}

// DecodeObject parses JSON whose root must be an object.
func DecodeObject(raw []byte) (*Object, error) {
	v, err := Decode(raw)
	if err != nil {
		return nil, err
	}
	o, ok := v.(*Object)
	if !ok {
		return nil, fmt.Errorf("JSON root must be an object")
	}
	return o, nil
}

func decodeValue(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		if err == io.EOF {
			return nil, fmt.Errorf("invalid JSON: unexpected end of input")
		}
		return nil, fmt.Errorf("invalid JSON: %w", err)
	}
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '{':
			o := NewObject()
			for dec.More() {
				kt, err := dec.Token()
				if err != nil {
					return nil, fmt.Errorf("invalid JSON: %w", err)
				}
				key, ok := kt.(string)
				if !ok {
					return nil, fmt.Errorf("invalid JSON: object key is not a string")
				}
				val, err := decodeValue(dec)
				if err != nil {
					return nil, err
				}
				o.Set(key, val)
			}
			if _, err := dec.Token(); err != nil {
				return nil, fmt.Errorf("invalid JSON: %w", err)
			}
			return o, nil
		case '[':
			arr := []any{}
			for dec.More() {
				val, err := decodeValue(dec)
				if err != nil {
					return nil, err
				}
				arr = append(arr, val)
			}
			if _, err := dec.Token(); err != nil {
				return nil, fmt.Errorf("invalid JSON: %w", err)
			}
			return arr, nil
		default:
			return nil, fmt.Errorf("invalid JSON: unexpected %q", rune(t))
		}
	default:
		return t, nil
	}
}

// Options mirrors the json.dumps arguments the former Python tooling used.
type Options struct {
	Indent      int    // 0 = single line
	ItemSep     string // default "," with Indent, ", " without
	KeySep      string // default ": "
	SortKeys    bool
	EnsureASCII bool
}

// Dumps encodes v like Python json.dumps(v, **opts).
func Dumps(v any, opts Options) ([]byte, error) {
	if opts.ItemSep == "" {
		if opts.Indent > 0 {
			opts.ItemSep = ","
		} else {
			opts.ItemSep = ", "
		}
	}
	if opts.KeySep == "" {
		opts.KeySep = ": "
	}
	var buf bytes.Buffer
	if err := encode(&buf, v, opts, 0); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// DumpsIndent2 is json.dumps(v, indent=2, ensure_ascii=ensureASCII) + "\n".
func DumpsIndent2(v any, ensureASCII bool) ([]byte, error) {
	b, err := Dumps(v, Options{Indent: 2, EnsureASCII: ensureASCII})
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// Canonical is json.dumps(v, sort_keys=True, separators=(",", ":"), ensure_ascii=False).
func Canonical(v any) ([]byte, error) {
	return Dumps(v, Options{ItemSep: ",", KeySep: ":", SortKeys: true})
}

func newline(buf *bytes.Buffer, opts Options, level int) {
	buf.WriteByte('\n')
	buf.WriteString(strings.Repeat(" ", opts.Indent*level))
}

func encode(buf *bytes.Buffer, v any, opts Options, level int) error {
	switch t := v.(type) {
	case nil:
		buf.WriteString("null")
	case bool:
		if t {
			buf.WriteString("true")
		} else {
			buf.WriteString("false")
		}
	case string:
		writeString(buf, t, opts.EnsureASCII)
	case json.Number:
		s, err := formatNumberLiteral(string(t))
		if err != nil {
			return err
		}
		buf.WriteString(s)
	case int:
		buf.WriteString(strconv.Itoa(t))
	case int64:
		buf.WriteString(strconv.FormatInt(t, 10))
	case uint64:
		buf.WriteString(strconv.FormatUint(t, 10))
	case float64:
		buf.WriteString(FloatRepr(t))
	case *Object:
		if t == nil {
			buf.WriteString("null")
			return nil
		}
		if len(t.keys) == 0 {
			buf.WriteString("{}")
			return nil
		}
		keys := t.keys
		if opts.SortKeys {
			keys = append([]string(nil), keys...)
			sort.Strings(keys) // UTF-8 byte order == code point order (Python str sort)
		}
		buf.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				buf.WriteString(opts.ItemSep)
			}
			if opts.Indent > 0 {
				newline(buf, opts, level+1)
			}
			writeString(buf, k, opts.EnsureASCII)
			buf.WriteString(opts.KeySep)
			if err := encode(buf, t.vals[k], opts, level+1); err != nil {
				return err
			}
		}
		if opts.Indent > 0 {
			newline(buf, opts, level)
		}
		buf.WriteByte('}')
	case map[string]any:
		o := NewObject()
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			o.Set(k, t[k])
		}
		return encode(buf, o, opts, level)
	case []any:
		if len(t) == 0 {
			buf.WriteString("[]")
			return nil
		}
		buf.WriteByte('[')
		for i, item := range t {
			if i > 0 {
				buf.WriteString(opts.ItemSep)
			}
			if opts.Indent > 0 {
				newline(buf, opts, level+1)
			}
			if err := encode(buf, item, opts, level+1); err != nil {
				return err
			}
		}
		if opts.Indent > 0 {
			newline(buf, opts, level)
		}
		buf.WriteByte(']')
	case []*Object:
		arr := make([]any, len(t))
		for i := range t {
			arr[i] = t[i]
		}
		return encode(buf, arr, opts, level)
	case []string:
		arr := make([]any, len(t))
		for i := range t {
			arr[i] = t[i]
		}
		return encode(buf, arr, opts, level)
	default:
		return fmt.Errorf("pyjson: unsupported type %T", v)
	}
	return nil
}

const hexDigits = "0123456789abcdef"

// writeString mirrors CPython's py_encode_basestring(_ascii).
func writeString(buf *bytes.Buffer, s string, ensureASCII bool) {
	buf.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			buf.WriteString(`\"`)
		case '\\':
			buf.WriteString(`\\`)
		case '\n':
			buf.WriteString(`\n`)
		case '\r':
			buf.WriteString(`\r`)
		case '\t':
			buf.WriteString(`\t`)
		case '\b':
			buf.WriteString(`\b`)
		case '\f':
			buf.WriteString(`\f`)
		default:
			switch {
			case r < 0x20:
				writeU(buf, r)
			case ensureASCII && r > 0x7e:
				if r >= 0x10000 {
					v := r - 0x10000
					writeU(buf, 0xd800|((v>>10)&0x3ff))
					writeU(buf, 0xdc00|(v&0x3ff))
				} else {
					writeU(buf, r)
				}
			default:
				buf.WriteRune(r)
			}
		}
	}
	buf.WriteByte('"')
}

func writeU(buf *bytes.Buffer, r rune) {
	buf.WriteString(`\u`)
	buf.WriteByte(hexDigits[(r>>12)&0xf])
	buf.WriteByte(hexDigits[(r>>8)&0xf])
	buf.WriteByte(hexDigits[(r>>4)&0xf])
	buf.WriteByte(hexDigits[r&0xf])
}

// formatNumberLiteral re-encodes a JSON number literal the way Python's json round-trips it:
// integers stay exact (arbitrary precision), anything with a fraction/exponent becomes a float.
func formatNumberLiteral(lit string) (string, error) {
	if !strings.ContainsAny(lit, ".eE") {
		n, ok := new(big.Int).SetString(lit, 10)
		if !ok {
			return "", fmt.Errorf("pyjson: invalid integer literal %q", lit)
		}
		return n.String(), nil
	}
	f, err := strconv.ParseFloat(lit, 64)
	if err != nil {
		// ParseFloat reports ±Inf with ErrRange on overflow; Python yields inf too.
		if ne, ok := err.(*strconv.NumError); !ok || ne.Err != strconv.ErrRange {
			return "", fmt.Errorf("pyjson: invalid number literal %q", lit)
		}
	}
	return FloatRepr(f), nil
}

// FloatRepr formats f like Python's float.__repr__ (as used by json.dumps).
func FloatRepr(f float64) string {
	switch {
	case math.IsNaN(f):
		return "NaN"
	case math.IsInf(f, 1):
		return "Infinity"
	case math.IsInf(f, -1):
		return "-Infinity"
	}
	if f == 0 {
		if math.Signbit(f) {
			return "-0.0"
		}
		return "0.0"
	}
	// Shortest round-trip digits, e.g. "-1.2345e+06".
	e := strconv.FormatFloat(f, 'e', -1, 64)
	sign := ""
	if e[0] == '-' {
		sign = "-"
		e = e[1:]
	}
	mant, expStr, _ := strings.Cut(e, "e")
	exp, _ := strconv.Atoi(expStr)
	digits := strings.Replace(mant, ".", "", 1)
	decpt := exp + 1 // value = 0.DIGITS × 10^decpt
	if decpt > -4 && decpt <= 16 {
		var s string
		switch {
		case decpt <= 0:
			s = "0." + strings.Repeat("0", -decpt) + digits
		case decpt >= len(digits):
			s = digits + strings.Repeat("0", decpt-len(digits)) + ".0"
		default:
			s = digits[:decpt] + "." + digits[decpt:]
		}
		return sign + s
	}
	m := digits[:1]
	if len(digits) > 1 {
		m += "." + digits[1:]
	}
	esign := "+"
	if exp < 0 {
		esign = "-"
		exp = -exp
	}
	return fmt.Sprintf("%s%se%s%02d", sign, m, esign, exp)
}

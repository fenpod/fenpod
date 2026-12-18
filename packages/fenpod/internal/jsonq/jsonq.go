// Package jsonq implements `fenpod json`, a tiny JSON field reader so repo shell
// scripts can parse fenpod --format json output without Python or jq.
package jsonq

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// Lookup walks a dotted path ("a.b.0.c") through decoded JSON. Numeric segments index
// arrays; a key=value segment picks the first array element whose field matches
// ("rules.name=agent.port"). An empty path returns the whole document.
func Lookup(doc any, path string) (any, bool) {
	cur := doc
	if strings.TrimSpace(path) == "" {
		return cur, true
	}
	for _, seg := range strings.Split(path, ".") {
		switch v := cur.(type) {
		case map[string]any:
			next, ok := v[seg]
			if !ok {
				return nil, false
			}
			cur = next
		case []any:
			if key, want, isSel := strings.Cut(seg, "="); isSel {
				// key=value selects the first element whose field key equals value.
				found := false
				for _, el := range v {
					m, ok := el.(map[string]any)
					if !ok {
						continue
					}
					if got, err := Format(m[key]); err == nil && m[key] != nil && got == want {
						cur, found = el, true
						break
					}
				}
				if !found {
					return nil, false
				}
				continue
			}
			i, err := strconv.Atoi(seg)
			if err != nil || i < 0 || i >= len(v) {
				return nil, false
			}
			cur = v[i]
		default:
			return nil, false
		}
	}
	return cur, true
}

// Format renders a value for shell use: strings raw, null as empty, numbers and
// booleans as JSON literals, objects and arrays as compact JSON.
func Format(v any) (string, error) {
	switch t := v.(type) {
	case nil:
		return "", nil
	case string:
		return t, nil
	case json.Number:
		return t.String(), nil
	case bool:
		return strconv.FormatBool(t), nil
	default:
		b, err := json.Marshal(t)
		if err != nil {
			return "", err
		}
		return string(b), nil
	}
}

// Decode reads one JSON document, keeping numbers exact.
func Decode(r io.Reader) (any, error) {
	dec := json.NewDecoder(r)
	dec.UseNumber()
	var doc any
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("invalid JSON on stdin: %w", err)
	}
	return doc, nil
}

const usage = `usage: fenpod json get PATH [--default VALUE]   print a field (dotted path; N or key=value index arrays)
       fenpod json exists PATH                     exit 0 if the path exists and is not null/false/""`

// Run implements the `fenpod json` subcommand.
func Run(args []string, stdin io.Reader, stdout io.Writer) error {
	if len(args) < 2 {
		return fmt.Errorf("%s", usage)
	}
	verb, path := args[0], args[1]
	def, hasDef := "", false
	for i := 2; i < len(args); i++ {
		if args[i] == "--default" && i+1 < len(args) {
			i++
			def, hasDef = args[i], true
			continue
		}
		return fmt.Errorf("unknown argument %q\n%s", args[i], usage)
	}
	doc, err := Decode(stdin)
	if err != nil {
		return err
	}
	v, ok := Lookup(doc, path)
	switch verb {
	case "get":
		if !ok || v == nil {
			if hasDef {
				_, err := fmt.Fprintln(stdout, def)
				return err
			}
			if !ok {
				return fmt.Errorf("json path not found: %s", path)
			}
		}
		s, err := Format(v)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(stdout, s)
		return err
	case "exists":
		if !ok || v == nil || v == false || v == "" {
			return ErrFalse
		}
		return nil
	default:
		return fmt.Errorf("unknown verb %q\n%s", verb, usage)
	}
}

// ErrFalse signals a negative `exists` result (exit 1, no message).
var ErrFalse = fmt.Errorf("json exists: false")

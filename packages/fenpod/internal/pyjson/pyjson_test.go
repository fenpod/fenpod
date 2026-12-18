package pyjson

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// testdata/*.json (except input.json) were produced once by CPython's json module from
// testdata/input.json; see the comment in each case for the exact json.dumps call.
func TestDumpsMatchesPythonFixtures(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "input.json"))
	if err != nil {
		t.Fatal(err)
	}
	v, err := Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		file string
		opts Options
		nl   bool
	}{
		{"indent2_ascii.json", Options{Indent: 2, EnsureASCII: true}, true},           // json.dumps(d, indent=2) + "\n"
		{"indent2_utf8.json", Options{Indent: 2}, true},                               // json.dumps(d, indent=2, ensure_ascii=False) + "\n"
		{"compact_default.json", Options{EnsureASCII: true}, false},                   // json.dumps(d)
		{"canonical.json", Options{ItemSep: ",", KeySep: ":", SortKeys: true}, false}, // sort_keys, (",", ":"), ensure_ascii=False
	}
	for _, c := range cases {
		want, err := os.ReadFile(filepath.Join("testdata", c.file))
		if err != nil {
			t.Fatal(err)
		}
		got, err := Dumps(v, c.opts)
		if err != nil {
			t.Fatal(err)
		}
		if c.nl {
			got = append(got, '\n')
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s mismatch\n got: %s\nwant: %s", c.file, got, want)
		}
	}
	canon, err := Canonical(v)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := os.ReadFile(filepath.Join("testdata", "canonical.json"))
	if !bytes.Equal(canon, want) {
		t.Errorf("Canonical mismatch")
	}
}

func TestFloatRepr(t *testing.T) {
	cases := map[float64]string{
		1: "1.0", 0.5: "0.5", 1e16: "1e+16", 1e15: "1000000000000000.0", 1e-4: "0.0001",
		1e-5: "1e-05", -2.5e-7: "-2.5e-07", 123.456: "123.456", 1.5e300: "1.5e+300",
	}
	for f, want := range cases {
		if got := FloatRepr(f); got != want {
			t.Errorf("FloatRepr(%v) = %q, want %q", f, got, want)
		}
	}
}

func TestObjectOrderAndDuplicates(t *testing.T) {
	o, err := DecodeObject([]byte(`{"b":1,"a":2,"b":3}`))
	if err != nil {
		t.Fatal(err)
	}
	got, _ := Dumps(o, Options{})
	if string(got) != `{"b": 3, "a": 2}` {
		t.Fatalf("got %s", got)
	}
	o.Set("c", Obj("x", []any{}))
	o.Delete("b")
	got, _ = Dumps(o, Options{Indent: 2})
	if string(got) != "{\n  \"a\": 2,\n  \"c\": {\n    \"x\": []\n  }\n}" {
		t.Fatalf("got %s", got)
	}
}

func TestDecodeErrors(t *testing.T) {
	for _, in := range []string{``, `{`, `{"a":1} x`, "\xff", `[1,]`} {
		if _, err := Decode([]byte(in)); err == nil {
			t.Errorf("Decode(%q) succeeded", in)
		}
	}
	if _, err := DecodeObject([]byte(`[]`)); err == nil {
		t.Error("DecodeObject([]) succeeded")
	}
}

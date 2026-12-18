package jsonq

import (
	"bytes"
	"strings"
	"testing"
)

func run(t *testing.T, in string, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := Run(args, strings.NewReader(in), &out)
	return strings.TrimRight(out.String(), "\n"), err
}

func TestGet(t *testing.T) {
	doc := `{"edition":"pro","n":12345678901234,"ok":true,"from_scratch":{"status":"done"},"items":[{"name":"a"},{"name":"b"}],"obj":{"x":1},"nul":null}`
	cases := map[string]string{
		"edition":             "pro",
		"n":                   "12345678901234",
		"ok":                  "true",
		"from_scratch.status": "done",
		"items.1.name":        "b",
		"obj":                 `{"x":1}`,
		"nul":                 "",
	}
	for path, want := range cases {
		got, err := run(t, doc, "get", path)
		if err != nil || got != want {
			t.Errorf("get %s = %q, %v; want %q", path, got, err, want)
		}
	}
	if _, err := run(t, doc, "get", "missing.key"); err == nil {
		t.Error("missing path should error")
	}
	if got, err := run(t, doc, "get", "missing", "--default", "community"); err != nil || got != "community" {
		t.Errorf("default: %q %v", got, err)
	}
	if got, err := run(t, doc, "get", "nul", "--default", "d"); err != nil || got != "d" {
		t.Errorf("null default: %q %v", got, err)
	}
}

func TestExists(t *testing.T) {
	doc := `{"a":1,"f":false,"e":"","z":null,"s":"x"}`
	for _, p := range []string{"a", "s"} {
		if _, err := run(t, doc, "exists", p); err != nil {
			t.Errorf("exists %s: %v", p, err)
		}
	}
	for _, p := range []string{"f", "e", "z", "nope"} {
		if _, err := run(t, doc, "exists", p); err != ErrFalse {
			t.Errorf("exists %s should be false, got %v", p, err)
		}
	}
}

func TestBadInput(t *testing.T) {
	if _, err := run(t, "not json", "get", "a"); err == nil {
		t.Error("invalid JSON should error")
	}
	if _, err := run(t, "{}", "get"); err == nil {
		t.Error("missing path should print usage")
	}
}

func TestSelector(t *testing.T) {
	doc := `{"nat_rules":[{"name":"rdp","host_port":3389},{"name":"fenpod-agent","host_port":18081}]}`
	if got, err := run(t, doc, "get", "nat_rules.name=fenpod-agent.host_port"); err != nil || got != "18081" {
		t.Fatalf("selector: %q %v", got, err)
	}
	if got, err := run(t, doc, "get", "nat_rules.host_port=3389.name"); err != nil || got != "rdp" {
		t.Fatalf("numeric selector: %q %v", got, err)
	}
	if _, err := run(t, doc, "get", "nat_rules.name=agent.host_port"); err == nil {
		t.Fatal("no match should error")
	}
}

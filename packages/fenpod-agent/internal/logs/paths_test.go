package logs

import "testing"

func TestResolveAllowlisted(t *testing.T) {
	path, err := Resolve("/tmp/work", "agent")
	if err != nil {
		t.Fatal(err)
	}
	if path == "" {
		t.Fatal("empty path")
	}
	if _, err := Resolve("/tmp/work", "missing"); err == nil {
		t.Fatal("expected error")
	}
}

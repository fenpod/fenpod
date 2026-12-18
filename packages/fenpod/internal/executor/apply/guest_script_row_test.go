package apply

import "testing"

func TestFailGuestScriptRow(t *testing.T) {
	row := map[string]any{"package_id": "x"}
	got, msg := failGuestScriptRow(row, "boom")
	if msg != "boom" || got["status"] != "error" || got["message"] != "boom" {
		t.Fatalf("%v %q", got, msg)
	}
	if got["package_id"] != "x" {
		t.Fatalf("lost fields: %v", got)
	}
}

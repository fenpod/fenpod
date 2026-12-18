package apply

import "testing"

func TestDeployDeployedAtFromInfo(t *testing.T) {
	if got := deployDeployedAtFromInfo(nil); got != "" {
		t.Fatalf("%q", got)
	}
	raw := map[string]any{
		"deploy": map[string]any{"deployed_at": " 2026-01-02T03:04:05Z "},
	}
	if got := deployDeployedAtFromInfo(raw); got != "2026-01-02T03:04:05Z" {
		t.Fatalf("%q", got)
	}
	raw = map[string]any{
		"deploy": map[string]any{"deployedAt": "alt"},
	}
	if got := deployDeployedAtFromInfo(raw); got != "alt" {
		t.Fatalf("%q", got)
	}
}

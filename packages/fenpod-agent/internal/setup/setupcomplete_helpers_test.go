package setup_test

import (
	"encoding/json"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/catalog"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/setup"
)

func TestTruthyEnvValue(t *testing.T) {
	truthy := []string{"1", "true", "TRUE", " yes ", "on", "ON"}
	for _, v := range truthy {
		if !setup.TruthyEnvValue(v) {
			t.Fatalf("expected truthy for %q", v)
		}
	}
	falsy := []string{"", "0", "false", "no", "off", "maybe"}
	for _, v := range falsy {
		if setup.TruthyEnvValue(v) {
			t.Fatalf("expected falsy for %q", v)
		}
	}
}

func TestSetupCompleteStrictEnabled(t *testing.T) {
	t.Setenv("FENPOD_SETUPCOMPLETE_STRICT", "1")
	if !setup.SetupCompleteStrictEnabled() {
		t.Fatal("expected strict enabled")
	}
	t.Setenv("FENPOD_SETUPCOMPLETE_STRICT", "0")
	if setup.SetupCompleteStrictEnabled() {
		t.Fatal("expected strict disabled")
	}
}

func TestHostPackageIDsDedupes(t *testing.T) {
	plan := catalog.Plan{
		Version: 1,
		Steps: []catalog.Step{
			{PackageID: "a", Provider: "exe"},
			{PackageID: "a", Provider: "exe"},
			{PackageID: "b", Provider: "msi"},
			{PackageID: "  ", Provider: "exe"},
		},
	}
	ids := setup.HostPackageIDs(plan)
	if len(ids) != 2 || ids[0] != "a" || ids[1] != "b" {
		t.Fatalf("unexpected ids: %#v", ids)
	}
}

func TestHostPackageRecordJSON(t *testing.T) {
	b, err := setup.HostPackageRecordJSON(catalog.Plan{Version: 1, Steps: nil})
	if err != nil {
		t.Fatal(err)
	}
	if b != nil {
		t.Fatalf("expected nil for empty plan, got %s", string(b))
	}
	b, err = setup.HostPackageRecordJSON(catalog.Plan{
		Version: 1,
		Steps:   []catalog.Step{{PackageID: "pkg-1", Provider: "winget"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	if doc["version"].(float64) != 1 {
		t.Fatalf("unexpected doc: %#v", doc)
	}
}

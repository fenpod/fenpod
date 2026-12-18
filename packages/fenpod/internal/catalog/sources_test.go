package catalog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSourceValidate(t *testing.T) {
	s := Source{Name: "BadName", URL: "https://example.com/c.json"}
	if err := s.Validate(); err == nil {
		t.Fatal("expected invalid name")
	}
	s = Source{Name: "ok-src", URL: "https://example.com/c.json", Path: "/tmp/x"}
	if err := s.Validate(); err == nil {
		t.Fatal("expected url xor path")
	}
	s = Source{Name: "ok-src", URL: "https://example.com/c.json", Enabled: true}
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestCollectSourcesDefaultOfficial(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("FENPOD_CONFIG_DIR", cfg)
	reg, err := CollectSources("", nil, true, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(reg.Sources) != 1 || reg.Sources[0].Name != "fenpod-official" {
		t.Fatalf("%+v", reg.Sources)
	}
}

func TestUpsertRemoveEnableSource(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sources.json")
	src := Source{Name: "local-dev", Path: "./fenpod-catalog.json", Priority: 10, Enabled: true}
	if err := UpsertSource(path, src); err != nil {
		t.Fatal(err)
	}
	reg, err := LoadSourcesRegistry(path)
	if err != nil || len(reg.Sources) != 1 {
		t.Fatalf("%+v %v", reg, err)
	}
	if err := SetSourceEnabled(path, "local-dev", false); err != nil {
		t.Fatal(err)
	}
	reg, _ = LoadSourcesRegistry(path)
	if reg.Sources[0].Enabled {
		t.Fatal("expected disabled")
	}
	if err := RemoveSource(path, "local-dev"); err != nil {
		t.Fatal(err)
	}
	reg, _ = LoadSourcesRegistry(path)
	if len(reg.Sources) != 0 {
		t.Fatalf("%+v", reg.Sources)
	}
}

func TestFetchSourceToCacheLocal(t *testing.T) {
	harness := t.TempDir()
	vm := filepath.Join(harness, "packages", "windows-vm")
	_ = os.MkdirAll(vm, 0o755)
	_ = os.WriteFile(filepath.Join(vm, "image-manifest.json"), []byte(`{"version":1,"images":[]}`), 0o644)
	catPath := filepath.Join(vm, "fenpod-catalog.json")
	cat := `{"version":1,"packages":{},"windows_images":{},"host_tools":{}}`
	if err := os.WriteFile(catPath, []byte(cat), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FENPOD_HARNESS_ROOT", harness)
	t.Setenv("FENPOD_CONFIG_DIR", t.TempDir())

	src := Source{Name: "local-dev", Path: catPath, Enabled: true}
	cache, err := FetchSourceToCache(src, harness, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(cache); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(cache)
	if !strings.Contains(string(raw), `"version"`) {
		t.Fatalf("bad cache: %s", raw)
	}
}

func TestFormatSourcesListText(t *testing.T) {
	reg := SourcesRegistry{Sources: []Source{
		DefaultOfficialSource(),
		{Name: "extra", URL: "https://example.com/c.json", Priority: 5, Enabled: false},
	}}
	text := FormatSourcesListText(reg)
	if !strings.Contains(text, "fenpod-official") || !strings.Contains(text, "[disabled] extra") {
		t.Fatal(text)
	}
}

func TestLoadCatalogFromSourcesLocal(t *testing.T) {
	harness := t.TempDir()
	catPath := filepath.Join(harness, "overlay.json")
	cat := `{"version":1,"packages":{"demo":{"display_name":"Demo","provider":"winget","versions":{"latest":{}}}},"windows_images":{},"host_tools":{}}`
	if err := os.WriteFile(catPath, []byte(cat), 0o644); err != nil {
		t.Fatal(err)
	}
	reg := SourcesRegistry{Sources: []Source{
		{Name: "local-dev", Path: catPath, Enabled: true, Priority: 10},
	}}
	merged, err := LoadCatalogFromSources(reg, harness, "", LoadFromSourcesOptions{
		PreferCache: true, AllowNetwork: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	pkgs, _ := merged["packages"].(map[string]any)
	if pkgs["demo"] == nil {
		t.Fatalf("%+v", merged)
	}
}

func TestLoadMergedCatalogFallsBackToLocal(t *testing.T) {
	harness := t.TempDir()
	vm := filepath.Join(harness, "packages", "windows-vm")
	_ = os.MkdirAll(vm, 0o755)
	_ = os.WriteFile(filepath.Join(vm, "image-manifest.json"), []byte(`{"version":1,"images":[]}`), 0o644)
	cat := `{"version":1,"packages":{"localpkg":{"display_name":"L","provider":"winget","versions":{"latest":{}}}},"windows_images":{},"host_tools":{}}`
	if err := os.WriteFile(filepath.Join(vm, "fenpod-catalog.json"), []byte(cat), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FENPOD_HARNESS_ROOT", harness)
	t.Setenv("FENPOD_CONFIG_DIR", t.TempDir())
	t.Setenv("FENPOD_SKIP_REMOTE_CATALOG", "1")

	merged, err := LoadMergedCatalog(LoadMergedOptions{Repo: harness, PreferRemote: false})
	if err != nil {
		t.Fatal(err)
	}
	pkgs, _ := merged["packages"].(map[string]any)
	if pkgs["localpkg"] == nil {
		t.Fatalf("%+v", merged)
	}
}

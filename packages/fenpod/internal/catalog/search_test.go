package catalog

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func repoWindowsVM(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	// packages/fenpod/internal/catalog → repo root
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "..", ".."))
	return filepath.Join(root, "packages", "windows-vm")
}

func TestTokenizeQuery(t *testing.T) {
	got := TokenizeQuery("  .NET  SDK-8  ")
	want := []string{"net", "sdk", "8"}
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v want %v", got, want)
		}
	}
}

func TestSearchCatalogPackagesDotnet(t *testing.T) {
	vm := repoWindowsVM(t)
	cat, err := ReadFile(filepath.Join(vm, "fenpod-catalog.json"))
	if err != nil {
		t.Fatal(err)
	}
	imx, err := LoadImageManifestIndex(filepath.Join(vm, "image-manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	index := BuildCatalogIndex(cat, imx)
	result := SearchCatalogIndex(index, "dotnet sdk", []string{"packages"}, 20)
	found := false
	for _, h := range result.Hits {
		if strings.Contains(strings.ToLower(h.ID), "dotnet") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected dotnet hit, got %+v", result.Hits)
	}
}

func TestSearchCatalogWindowsArm64(t *testing.T) {
	vm := repoWindowsVM(t)
	cat, err := ReadFile(filepath.Join(vm, "fenpod-catalog.json"))
	if err != nil {
		t.Fatal(err)
	}
	index := BuildCatalogIndex(cat, nil)
	result := SearchCatalogIndex(index, "arm64", []string{"windows"}, 10)
	if result.Total < 1 {
		t.Fatal("expected windows hits")
	}
	found := false
	for _, h := range result.Hits {
		if h.ID == "win11pro" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected win11pro, got %+v", idsOf(result.Hits))
	}
}

func TestSearchImageManifestWS2022(t *testing.T) {
	vm := repoWindowsVM(t)
	listing, err := BuildImageManifestListing(filepath.Join(vm, "image-manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	result := SearchImageManifestIndex(listing, "server 2022", 10)
	found := false
	for _, h := range result.Hits {
		if h.ID == "ws2022-eval-x64" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected ws2022-eval-x64, got %+v", idsOf(result.Hits))
	}
}

func TestSearchImageManifestAppleSilicon(t *testing.T) {
	vm := repoWindowsVM(t)
	listing, err := BuildImageManifestListing(filepath.Join(vm, "image-manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	result := SearchImageManifestIndex(listing, "apple silicon desktop testing", 10)
	found := false
	for _, h := range result.Hits {
		if h.ID == "win11-client-arm64" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected win11-client-arm64, got %+v", idsOf(result.Hits))
	}
}

func TestSearchCombinedMerges(t *testing.T) {
	vm := repoWindowsVM(t)
	cat, err := ReadFile(filepath.Join(vm, "fenpod-catalog.json"))
	if err != nil {
		t.Fatal(err)
	}
	catIndex := BuildCatalogIndex(cat, nil)
	imgIndex, err := BuildImageManifestListing(filepath.Join(vm, "image-manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	result := SearchCombined(catIndex, imgIndex, "win11", "all", 20, nil)
	kinds := map[string]bool{}
	for _, h := range result.Hits {
		kinds[h.Kind] = true
	}
	if !kinds["windows"] && !kinds["image"] {
		t.Fatalf("expected windows or image hits, got %+v", idsOf(result.Hits))
	}
}

func idsOf(hits []Hit) []string {
	out := make([]string, len(hits))
	for i, h := range hits {
		out[i] = h.ID
	}
	return out
}

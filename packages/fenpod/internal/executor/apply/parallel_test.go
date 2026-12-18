package apply

import (
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod/internal/catalog"
)

func TestOverlapSafeWithVisualStudio(t *testing.T) {
	if !overlapSafeWithVisualStudio("demoapp-git") {
		t.Fatal("git should overlap")
	}
	if overlapSafeWithVisualStudio("demoapp-build") {
		t.Fatal("build must not overlap")
	}
	if overlapSafeWithVisualStudio("demoapp-sql-localdb") {
		t.Fatal("localdb must not overlap (reboot/download)")
	}
}

func TestIsVisualStudioPackage(t *testing.T) {
	if !isVisualStudioPackage(catalog.ResolvedPackage{PackageID: "demoapp-visual-studio"}) {
		t.Fatal("id")
	}
	if !isVisualStudioPackage(catalog.ResolvedPackage{
		PackageID: "x",
		Install:   map[string]any{"payload": map[string]any{"recipe": "visual-studio"}},
	}) {
		t.Fatal("payload recipe")
	}
	if isVisualStudioPackage(catalog.ResolvedPackage{PackageID: "demoapp-git"}) {
		t.Fatal("git")
	}
}

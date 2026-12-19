package catalog_test

import (
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/catalog"
)

func TestIsWingetBenignExit(t *testing.T) {
	if !catalog.IsWingetBenignExit(0x8A15002B) {
		t.Fatal("expected UPDATE_NOT_APPLICABLE benign")
	}
	if !catalog.IsWingetBenignExit(2316632107) {
		t.Fatal("expected unsigned UPDATE_NOT_APPLICABLE benign")
	}
	if catalog.IsWingetBenignExit(1) {
		t.Fatal("unexpected benign for exit 1")
	}
}

func TestWingetNoPackageFoundIsNotAlreadyInstalled(t *testing.T) {
	// "No package found matching input criteria": a wrong or withdrawn id.
	// Counting it as installed reported success with nothing installed.
	for _, code := range []int{0x8A150014, -1978335212} {
		if catalog.IsWingetBenignExit(code) {
			t.Errorf("exit %d (no package found) must not count as already installed", code)
		}
	}
	if !catalog.IsWingetBenignExit(0x8A150061) {
		t.Error("0x8A150061 (package already installed) is benign")
	}
}

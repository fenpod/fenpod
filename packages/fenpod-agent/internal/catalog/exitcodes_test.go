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

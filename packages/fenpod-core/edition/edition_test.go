package edition_test

import (
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod-core/edition"
)

func TestDefaultCommunity(t *testing.T) {
	if edition.Get() != edition.Community {
		t.Fatalf("default edition: got %q want %q", edition.Get(), edition.Community)
	}
	if edition.IsPro() {
		t.Fatal("IsPro should be false by default")
	}
}

func TestSetPro(t *testing.T) {
	prev := edition.Get()
	t.Cleanup(func() { edition.Set(prev) })

	edition.Set(edition.Pro)
	if edition.Get() != edition.Pro || !edition.IsPro() {
		t.Fatalf("after Set(Pro): got %q IsPro=%v", edition.Get(), edition.IsPro())
	}
}

func TestProBinaryFlag(t *testing.T) {
	if edition.ProBinary() {
		t.Fatal("Community test binary should not report ProBinary")
	}
	edition.MarkProBinary()
	if !edition.ProBinary() {
		t.Fatal("MarkProBinary should stick for process lifetime")
	}
}

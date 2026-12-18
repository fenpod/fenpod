package installiso

import (
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu"
)

func TestNeedsRepack(t *testing.T) {
	if NeedsRepack(qemu.CreateVmSpec{}) {
		t.Fatal("empty should not need repack")
	}
	if !NeedsRepack(qemu.CreateVmSpec{WindowsISO: "/tmp/a.iso"}) {
		t.Fatal("stock iso needs repack")
	}
	if NeedsRepack(qemu.CreateVmSpec{WindowsISO: "/tmp/a.iso", InstallISORepacked: true}) {
		t.Fatal("flag skips repack")
	}
}

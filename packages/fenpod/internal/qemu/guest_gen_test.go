package qemu

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMintAndReadGuestGen(t *testing.T) {
	vmDir := t.TempDir()
	a, err := MintGuestGen(vmDir)
	if err != nil || a == "" {
		t.Fatalf("mint: %q %v", a, err)
	}
	if got := ReadGuestGen(vmDir); got != a {
		t.Fatalf("read=%q want %q", got, a)
	}
	b, err := MintGuestGen(vmDir)
	if err != nil || b == "" || b == a {
		t.Fatalf("second mint should differ: a=%q b=%q err=%v", a, b, err)
	}
}

func TestEnsureGuestGenMintsOnce(t *testing.T) {
	vmDir := t.TempDir()
	a, err := EnsureGuestGen(vmDir)
	if err != nil {
		t.Fatal(err)
	}
	b, err := EnsureGuestGen(vmDir)
	if err != nil || b != a {
		t.Fatalf("a=%q b=%q err=%v", a, b, err)
	}
	raw, err := os.ReadFile(filepath.Join(vmDir, ".fenpod", "guest-gen"))
	if err != nil || string(raw) == "" {
		t.Fatalf("file: %v %q", err, raw)
	}
}

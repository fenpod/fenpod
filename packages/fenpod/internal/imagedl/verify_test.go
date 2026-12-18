package imagedl

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVerifySHA256(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f.bin")
	if err := os.WriteFile(path, []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}
	// echo -n abc | shasum -a 256
	want := "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	if err := VerifySHA256(path, want); err != nil {
		t.Fatal(err)
	}
	if err := VerifySHA256(path, "deadbeef"); err == nil {
		t.Fatal("expected mismatch")
	}
	if err := VerifySHA256(path, ""); err != nil {
		t.Fatal(err)
	}
}

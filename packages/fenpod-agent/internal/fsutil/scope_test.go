package fsutil

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPathScopeResolveExtraRoot(t *testing.T) {
	workdir := t.TempDir()
	extra := t.TempDir()
	file := filepath.Join(extra, "artifact.exe")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	scope := PathScope{Workdir: workdir, ExtraRoots: []string{extra}}
	got, err := scope.Resolve(file)
	if err != nil {
		t.Fatal(err)
	}
	if got != file {
		t.Fatalf("got %q want %q", got, file)
	}
}

func TestPathScopeResolveRejectsOutside(t *testing.T) {
	workdir := t.TempDir()
	outside := filepath.Join(filepath.Dir(workdir), "escape.exe")
	if err := os.WriteFile(outside, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	scope := DefaultScope(workdir)
	_, err := scope.Resolve(outside)
	if err == nil {
		t.Fatal("expected rejection")
	}
}

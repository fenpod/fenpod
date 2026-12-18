package repack

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnsureDriverTreeFallsBackTo7z(t *testing.T) {
	dir := t.TempDir()
	iso := filepath.Join(dir, "virtio-win.iso")
	if err := os.WriteFile(iso, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	oldLook, oldRun := LookPath, RunCommand
	defer func() { LookPath, RunCommand = oldLook, oldRun }()
	LookPath = func(file string) (string, error) {
		if file == "7z" {
			return "/usr/bin/7z", nil
		}
		return "", os.ErrNotExist
	}
	var gotTool string
	var gotArgs []string
	tree := filepath.Join(dir, "tree")
	RunCommand = func(name string, args ...string) error {
		gotTool, gotArgs = name, args
		inf := filepath.Join(tree, "viostor", "w11", VirtioWinArchDir(), "viostor.inf")
		if err := os.MkdirAll(filepath.Dir(inf), 0o755); err != nil {
			return err
		}
		return os.WriteFile(inf, []byte("inf"), 0o644)
	}
	if _, err := EnsureDriverTreeFromVirtioISO(iso, tree); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotTool != "/usr/bin/7z" || gotArgs[0] != "x" || !strings.HasPrefix(gotArgs[2], "-o") {
		t.Fatalf("expected 7z extraction, got %s %v", gotTool, gotArgs)
	}
}

func TestEnsureDriverTreeHintWhenNoTool(t *testing.T) {
	dir := t.TempDir()
	iso := filepath.Join(dir, "virtio-win.iso")
	_ = os.WriteFile(iso, []byte("x"), 0o644)
	old := LookPath
	defer func() { LookPath = old }()
	LookPath = func(string) (string, error) { return "", os.ErrNotExist }
	_, err := EnsureDriverTreeFromVirtioISO(iso, filepath.Join(dir, "tree"))
	if err == nil || !strings.Contains(err.Error(), "bsdtar nor 7z") {
		t.Fatalf("want a clear error, got %v", err)
	}
}

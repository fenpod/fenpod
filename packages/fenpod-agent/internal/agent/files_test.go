package agent_test

import (
	"path/filepath"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/fsutil"
)

func TestResolveJailedPathRejectsTraversal(t *testing.T) {
	workdir := t.TempDir()
	_, err := fsutil.ResolveWorkdirPath(workdir, "../escape.txt")
	if err == nil {
		t.Fatal("expected error for .. traversal")
	}
	_, err = fsutil.ResolveWorkdirPath(workdir, filepath.Join("subdir", "..", "..", "outside.txt"))
	if err == nil {
		t.Fatal("expected error for nested traversal")
	}
}

func TestResolveJailedPathAllowsNested(t *testing.T) {
	workdir := t.TempDir()
	abs, err := fsutil.ResolveWorkdirPath(workdir, "subdir/file.txt")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(workdir, "subdir", "file.txt")
	if abs != want {
		t.Fatalf("got %q want %q", abs, want)
	}
}

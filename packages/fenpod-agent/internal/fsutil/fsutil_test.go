package fsutil

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExtractZipBlocksZipSlip(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "bad.zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	hdr := &zip.FileHeader{Name: "../escape.txt", Method: zip.Deflate}
	entry, err := w.CreateHeader(hdr)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entry.Write([]byte("nope")); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(dir, "out")
	if err := ExtractZip(zipPath, dest); err == nil {
		t.Fatal("expected zip slip error")
	} else if !strings.Contains(err.Error(), "zip slip") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestCopyFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.txt")
	dst := filepath.Join(dir, "nested", "dst.txt")
	if err := os.WriteFile(src, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := CopyFile(src, dst); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "hello" {
		t.Fatalf("got %q", b)
	}
}

func TestResolveWorkdirPathRejectsTraversal(t *testing.T) {
	workdir := t.TempDir()
	_, err := ResolveWorkdirPath(workdir, "../escape.txt")
	if err == nil {
		t.Fatal("expected traversal error")
	}
}

func TestResolveWorkdirPathRejectsAbsoluteOutside(t *testing.T) {
	workdir := t.TempDir()
	outside := filepath.Join(filepath.Dir(workdir), "outside.txt")
	_, err := ResolveWorkdirPath(workdir, outside)
	if err == nil {
		t.Fatal("expected outside workdir error")
	}
}

func TestResolveWorkdirPathAllowsAbsoluteInside(t *testing.T) {
	workdir := t.TempDir()
	inside := filepath.Join(workdir, "nested", "file.bin")
	if err := os.MkdirAll(filepath.Dir(inside), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := ResolveWorkdirPath(workdir, inside)
	if err != nil {
		t.Fatal(err)
	}
	if got != inside {
		t.Fatalf("got %q want %q", got, inside)
	}
}

func TestResolveWorkdirPathAllowsRelative(t *testing.T) {
	workdir := t.TempDir()
	got, err := ResolveWorkdirPath(workdir, "subdir/file.txt")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(workdir, "subdir", "file.txt")
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

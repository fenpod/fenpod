package catalog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/fsutil"
)

func TestResolveArtifactPathLocal(t *testing.T) {
	dir := t.TempDir()
	artifact := filepath.Join(dir, "setup.exe")
	if err := os.WriteFile(artifact, []byte("MZ"), 0o644); err != nil {
		t.Fatal(err)
	}
	scope := fsutil.PathScope{Workdir: t.TempDir(), ExtraRoots: []string{dir}}
	got, err := ResolveArtifactPath(scope, artifact, "pkg")
	if err != nil {
		t.Fatal(err)
	}
	if got != artifact {
		t.Fatalf("got %q want %q", got, artifact)
	}
}

func TestResolveArtifactPathRejectsOutsideScope(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(filepath.Dir(dir), "outside.exe")
	if err := os.WriteFile(outside, []byte("MZ"), 0o644); err != nil {
		t.Fatal(err)
	}
	scope := fsutil.DefaultScope(dir)
	_, err := ResolveArtifactPath(scope, outside, "pkg")
	if err == nil || !strings.Contains(err.Error(), "not allowed") {
		t.Fatalf("unexpected err: %v", err)
	}
}

func TestResolveArtifactPathMissing(t *testing.T) {
	dir := t.TempDir()
	scope := fsutil.DefaultScope(dir)
	_, err := ResolveArtifactPath(scope, filepath.Join(dir, "missing.exe"), "pkg")
	if err == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestResolveArtifactPathEmpty(t *testing.T) {
	_, err := ResolveArtifactPath(fsutil.DefaultScope(t.TempDir()), "  ", "pkg")
	if err == nil || !strings.Contains(err.Error(), "empty") {
		t.Fatalf("unexpected err: %v", err)
	}
}

func TestResolveArtifactPathRejectsRemoteURL(t *testing.T) {
	scope := fsutil.DefaultScope(t.TempDir())
	_, err := ResolveArtifactPath(scope, "https://evil.example/pkg.exe", "pkg", "http://10.0.2.2:18765/harness")
	if err == nil || !strings.Contains(err.Error(), "not allowed") {
		t.Fatalf("unexpected: %v", err)
	}
}

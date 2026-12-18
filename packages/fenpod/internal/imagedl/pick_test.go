package imagedl

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func touchISO(t *testing.T, dir, name string, age time.Duration) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	ts := time.Now().Add(-age)
	_ = os.Chtimes(p, ts, ts)
	return p
}

func TestPickISODropISOPrefersArchThenNewest(t *testing.T) {
	dir := realTempDir(t)
	touchISO(t, dir, "Win11_x64_old.iso", 3*time.Hour)
	x64new := touchISO(t, dir, "Win11_x64_new.iso", time.Hour)
	arm := touchISO(t, dir, "Win11_ARM64.iso", 2*time.Hour)
	touchISO(t, dir, "notes.txt", 0)
	touchISO(t, dir, "other.iso", 0) // newest but no arch tag
	if got, err := PickISODropISO(dir, "amd64"); err != nil || got != x64new {
		t.Fatalf("amd64: %s %v", got, err)
	}
	if got, err := PickISODropISO(dir, "arm64"); err != nil || got != arm {
		t.Fatalf("arm64: %s %v", got, err)
	}
}

func TestPickISODropISOFallsBackAndErrors(t *testing.T) {
	dir := realTempDir(t)
	only := touchISO(t, dir, "custom.ISO", 0)
	if got, err := PickISODropISO(dir, "arm64"); err != nil || got != only {
		t.Fatalf("fallback: %s %v", got, err)
	}
	if _, err := PickISODropISO(t.TempDir(), "amd64"); err == nil {
		t.Fatal("empty dir should error")
	}
}

// realTempDir resolves symlinks (macOS: /var -> /private/var) so paths compare equal.
func realTempDir(t *testing.T) string {
	t.Helper()
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return d
}

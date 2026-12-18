package tasks

import (
	"path/filepath"
	"testing"
)

func TestResolveTaskPathRejectsOutsideWorkdir(t *testing.T) {
	dir := t.TempDir()
	ctx := &Context{Workdir: dir}
	outside := filepath.Join(filepath.Dir(dir), "outside.exe")
	_, err := resolveTaskPath(ctx, outside)
	if err == nil {
		t.Fatal("expected rejection")
	}
}

func TestResolveTaskPathAllowsRelative(t *testing.T) {
	dir := t.TempDir()
	ctx := &Context{Workdir: dir}
	got, err := resolveTaskPath(ctx, "artifacts/pkg.exe")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(dir, "artifacts", "pkg.exe")
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestResolveTaskPathAllowsRelativeStaging(t *testing.T) {
	dir := t.TempDir()
	ctx := &Context{Workdir: dir}
	got, err := resolveTaskPath(ctx, "staging/policy.reg")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(dir, "staging", "policy.reg")
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

package project

import (
	"path/filepath"
	"runtime"
	"testing"
)

func TestVMNameForWorkspaceID(t *testing.T) {
	got := VMNameForWorkspaceID("test")
	wantSuffix := "amd64"
	if runtime.GOARCH == "arm64" {
		wantSuffix = "arm64"
	}
	want := "fenpod-test-" + wantSuffix
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	if VMNameForWorkspaceID("  ") != "" {
		t.Fatal("empty id")
	}
}

func TestEffectiveVMNamePriority(t *testing.T) {
	t.Setenv("VM_NAME", "")
	explicit := &Project{VMName: "explicit-vm", WorkspaceID: "test"}
	if EffectiveVMName(explicit) != "explicit-vm" {
		t.Fatalf("explicit: %s", EffectiveVMName(explicit))
	}

	t.Setenv("VM_NAME", "from-env")
	fromEnv := &Project{WorkspaceID: "test"}
	if EffectiveVMName(fromEnv) != "from-env" {
		t.Fatalf("env: %s", EffectiveVMName(fromEnv))
	}

	t.Setenv("VM_NAME", "")
	derived := &Project{WorkspaceID: "test"}
	want := VMNameForWorkspaceID("test")
	if EffectiveVMName(derived) != want {
		t.Fatalf("derived: got %q want %q", EffectiveVMName(derived), want)
	}

	if EffectiveVMName(nil) == "" {
		t.Fatal("nil project should fall back to DefaultVMName")
	}
}

func TestResolveVMName(t *testing.T) {
	t.Setenv("VM_NAME", "")
	root := repoRoot(t)
	projDir := filepath.Join(root, "projects", "test")
	if got := ResolveVMName("explicit", projDir); got != "explicit" {
		t.Fatalf("explicit: %s", got)
	}
	want := VMNameForWorkspaceID("test")
	if got := ResolveVMName("", projDir); got != want {
		t.Fatalf("project: got %q want %q", got, want)
	}
}

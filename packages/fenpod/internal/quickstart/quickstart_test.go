package quickstart

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
)

func TestParseGoal(t *testing.T) {
	g, err := ParseGoal("dev-minimal")
	if err != nil || g != GoalDevMinimal {
		t.Fatalf("%v %v", g, err)
	}
	if _, err := ParseGoal("nope"); err == nil {
		t.Fatal("expected error")
	}
}

func TestRunScaffold(t *testing.T) {
	// Harness marker: packages/windows-vm/image-manifest.json
	harness := t.TempDir()
	vmDir := filepath.Join(harness, "packages", "windows-vm")
	if err := os.MkdirAll(vmDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(vmDir, "image-manifest.json"), []byte(`{"version":1,"images":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FENPOD_HARNESS_ROOT", harness)

	ws := filepath.Join(t.TempDir(), "my-app")
	res, err := Run(Options{
		Workspace:     ws,
		Goal:          GoalDevMinimal,
		Yes:           true,
		Force:         true,
		SkipHostTools: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK || !res.WroteTOML || !res.WroteState {
		t.Fatalf("%+v", res)
	}
	tomlBody, err := os.ReadFile(res.TOMLPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(tomlBody), "fenpod_schema") || !strings.Contains(string(tomlBody), "dev-minimal") {
		t.Fatalf("toml=%s", tomlBody)
	}
	stateBody, err := os.ReadFile(res.StatePath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(stateBody), "win11pro") || !strings.Contains(string(stateBody), "windows-app-testing") {
		t.Fatalf("state=%s", stateBody)
	}
	// Second run without force keeps files
	res2, err := Run(Options{
		Workspace: ws, Goal: GoalDevMinimal, Yes: true, SkipHostTools: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res2.WroteTOML || res2.WroteState {
		t.Fatalf("expected keep: %+v", res2)
	}
}

func TestRunNewProject(t *testing.T) {
	harness := t.TempDir()
	vmDir := filepath.Join(harness, "packages", "windows-vm")
	_ = os.MkdirAll(vmDir, 0o755)
	_ = os.WriteFile(filepath.Join(vmDir, "image-manifest.json"), []byte(`{"version":1,"images":[]}`), 0o644)
	t.Setenv("FENPOD_HARNESS_ROOT", harness)

	res, err := Run(Options{
		NewProject: true, WorkspaceID: "Demo App!", Yes: true, Force: true, SkipHostTools: true,
		Goal: GoalStateOnly,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Workspace, filepath.Join("projects", "demo-app")) {
		t.Fatalf("workspace=%s", res.Workspace)
	}
	if _, err := project.LoadForCLI(res.Workspace); err != nil {
		t.Fatalf("load project: %v", err)
	}
}

func TestRunUpRefused(t *testing.T) {
	_, err := Run(Options{RunUp: true, Yes: true})
	if err == nil || !strings.Contains(err.Error(), "project up") {
		t.Fatalf("%v", err)
	}
}

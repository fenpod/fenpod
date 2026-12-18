//go:build windows

package catalog

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/fsutil"
)

func TestRunProviderStepValidationErrors(t *testing.T) {
	dir := t.TempDir()
	missingExe := filepath.Join(dir, "missing-setup.exe")

	cases := []struct {
		name    string
		step    Step
		wantSub []string
	}{
		{
			name:    "exe missing artifact_path",
			step:    Step{Provider: "exe", PackageID: "pkg"},
			wantSub: []string{"artifact_path required"},
		},
		{
			name:    "msi missing artifact_path",
			step:    Step{Provider: "msi", PackageID: "pkg"},
			wantSub: []string{"artifact_path required"},
		},
		{
			name:    "zip missing artifact_path",
			step:    Step{Provider: "zip", PackageID: "pkg"},
			wantSub: []string{"artifact_path required"},
		},
		{
			name: "exe missing file",
			step: Step{
				Provider:     "exe",
				PackageID:    "pkg",
				ArtifactPath: missingExe,
			},
			wantSub: []string{"artifact not found", "missing-setup.exe"},
		},
		{
			name:    "unknown provider",
			step:    Step{Provider: "brew", PackageID: "pkg"},
			wantSub: []string{"not handled", "brew"},
		},
		{
			name: "winget missing id",
			step: Step{
				Provider:  "winget",
				PackageID: "pkg",
				Install:   mustJSON(InstallSpec{}),
			},
			wantSub: []string{"winget_id required", "winget.exe not found"},
		},
		{
			name: "choco missing package",
			step: Step{
				Provider:  "choco",
				PackageID: "pkg",
				Install:   mustJSON(InstallSpec{}),
			},
			wantSub: []string{"choco_package required", "choco.exe not found"},
		},
		{
			name: "scoop missing package",
			step: Step{
				Provider:  "scoop",
				PackageID: "pkg",
				Install:   mustJSON(InstallSpec{}),
			},
			wantSub: []string{"scoop_package required", "scoop.cmd not found"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := RunProviderStep(context.Background(), tc.step, ProviderContext{
				LogPath: filepath.Join(dir, tc.name+".log"),
				// Log paths must sit under an allowed root; the test temp dir is the workdir.
				Paths: fsutil.PathScope{Workdir: dir},
			})
			if err == nil {
				t.Fatal("expected error")
			}
			msg := err.Error()
			if !containsAny(msg, tc.wantSub) {
				t.Fatalf("error %q want one of %v", msg, tc.wantSub)
			}
		})
	}
}

func TestRunProviderStepExeMissingArtifactWritesLog(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "install.log")
	step := Step{
		Provider:     "exe",
		PackageID:    "pkg",
		ArtifactPath: filepath.Join(dir, "nope.exe"),
	}
	_, err := RunProviderStep(context.Background(), step, ProviderContext{
		LogPath: logPath,
		Paths:   fsutil.PathScope{Workdir: dir},
	})
	if err == nil {
		t.Fatal("expected error")
	}
	raw, readErr := os.ReadFile(logPath)
	if readErr != nil {
		t.Fatalf("expected log file: %v", readErr)
	}
	if !strings.Contains(string(raw), "artifact not found") {
		t.Fatalf("log: %s", raw)
	}
}

func containsAny(msg string, subs []string) bool {
	for _, s := range subs {
		if strings.Contains(msg, s) {
			return true
		}
	}
	return false
}

func mustJSON(v InstallSpec) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

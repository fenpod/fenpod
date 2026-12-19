package workloadhints

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadCatalogMergeFilesRegistersHints(t *testing.T) {
	dir := t.TempDir()
	withHints := filepath.Join(dir, "catalog.merge.json")
	if err := os.WriteFile(withHints, []byte(`{
  "version": 1,
  "packages": {},
  "hints": {
    "always_run": ["hint-test-deploy"],
    "overlap_safe_with_visual_studio": ["hint-test-git"],
    "visual_studio_packages": ["hint-test-vs"],
    "live_log_tails": {"hint-test-deploy": ["C:\\logs\\hint-test-deploy.log"]},
    "diagnostic_logs": ["hint-test-deploy.log"],
    "repo_zip_hints": {"hint-test-repo.zip": "package the repo first"}
  }
}`), 0o644); err != nil {
		t.Fatal(err)
	}
	plain := filepath.Join(dir, "plain.merge.json")
	if err := os.WriteFile(plain, []byte(`{"version": 1, "packages": {}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	paths := []string{plain, withHints, filepath.Join(dir, "missing.json")}
	// Twice: a project is loaded more than once in one run.
	for i := 0; i < 2; i++ {
		if err := LoadCatalogMergeFiles(paths); err != nil {
			t.Fatal(err)
		}
	}
	if !AlwaysRun("hint-test-deploy") || AlwaysRun("hint-test-git") {
		t.Fatal("always_run not registered as written")
	}
	if !OverlapSafeWithVisualStudio("hint-test-git") {
		t.Fatal("overlap_safe_with_visual_studio not registered")
	}
	if !IsVisualStudioPackage("hint-test-vs") || !IsVisualStudioPackage("visual-studio") {
		t.Fatal("visual_studio_packages must add to the built-in id")
	}
	if tails := LiveLogTails("hint-test-deploy"); len(tails) != 1 || !strings.HasSuffix(tails[0], "hint-test-deploy.log") {
		t.Fatalf("live_log_tails: %v", tails)
	}
	count := 0
	for _, name := range DiagnosticLogs() {
		if name == "hint-test-deploy.log" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("diagnostic log listed %d times, want once", count)
	}
	if hint, ok := RepoZipHint("hint-test-repo.zip"); !ok || hint != "package the repo first" {
		t.Fatalf("repo_zip_hints: %q %v", hint, ok)
	}
}

func TestLoadCatalogMergeFilesRejectsWrongShape(t *testing.T) {
	path := filepath.Join(t.TempDir(), "catalog.merge.json")
	if err := os.WriteFile(path, []byte(`{"version": 1, "hints": {"always_run": "not-a-list"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	err := LoadCatalogMergeFiles([]string{path})
	if err == nil || !strings.Contains(err.Error(), "hints") || !strings.Contains(err.Error(), path) {
		t.Fatalf("want an error naming the file and the section, got %v", err)
	}
}

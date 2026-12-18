package guest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHasPostScript(t *testing.T) {
	if HasPostScript(map[string]any{}) {
		t.Fatal("empty")
	}
	if !HasPostScript(map[string]any{"post_script": "scripts/hook.ps1"}) {
		t.Fatal("expected true")
	}
	if HasPostScript(map[string]any{"post_script": "  "}) {
		t.Fatal("blank")
	}
}

func TestValidatePostScriptInstallOK(t *testing.T) {
	errs := ValidatePostScriptInstall(map[string]any{
		"post_script":      "scripts/hook.ps1",
		"post_argv":        []any{"-Flag"},
		"post_script_root": "harness",
	})
	if len(errs) != 0 {
		t.Fatalf("%v", errs)
	}
}

func TestValidatePostScriptInstallRejectsBadArgv(t *testing.T) {
	errs := ValidatePostScriptInstall(map[string]any{"post_script": "x.ps1", "post_argv": "nope"})
	if len(errs) == 0 || !strings.Contains(errs[0], "post_argv") {
		t.Fatalf("%v", errs)
	}
}

func TestEnrichCatalogPlanSetsPostScriptGuest(t *testing.T) {
	root := t.TempDir()
	hook := filepath.Join(root, "hook.ps1")
	if err := os.WriteFile(hook, []byte("# hook\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	plan := map[string]any{
		"version": 1,
		"steps": []any{
			map[string]any{
				"package_id": "my-pkg",
				"provider":   "winget",
				"install": map[string]any{
					"winget_id":        "Git.Git",
					"post_script":      "hook.ps1",
					"post_script_root": "harness",
				},
			},
		},
	}
	copies, err := EnrichCatalogPlanPostScripts(plan, nil, root)
	if err != nil {
		t.Fatal(err)
	}
	if len(copies) != 1 {
		t.Fatalf("%v", copies)
	}
	absHook, _ := filepath.Abs(hook)
	if copies[0][0] != absHook {
		t.Fatalf("%s != %s", copies[0][0], absHook)
	}
	install := plan["steps"].([]any)[0].(map[string]any)["install"].(map[string]any)
	guest := install["post_script_guest"].(string)
	if !strings.HasSuffix(guest, `post-my-pkg.ps1`) {
		t.Fatalf("%q", guest)
	}
	if !strings.Contains(guest, `C:\ProgramData\fenpod\scripts`) {
		t.Fatalf("%q", guest)
	}
}

func TestCopyPostScriptFilesToDir(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "hook.ps1")
	if err := os.WriteFile(src, []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(root, "scripts")
	errs := CopyPostScriptFilesToDir([][2]string{{src, "post-pkg.ps1"}}, dest)
	if len(errs) != 0 {
		t.Fatalf("%v", errs)
	}
	raw, err := os.ReadFile(filepath.Join(dest, "post-pkg.ps1"))
	if err != nil || string(raw) != "ok" {
		t.Fatalf("%s %v", raw, err)
	}
}

func TestSafePostScriptGuestName(t *testing.T) {
	if got := SafePostScriptGuestName("my/pkg!"); got != "post-my-pkg.ps1" {
		t.Fatalf("%s", got)
	}
}

package catalog

import (
	"strings"
	"testing"
)

func TestHasPostScript(t *testing.T) {
	if !hasPostScript(InstallSpec{"post_script_guest": "C:\\ProgramData\\fenpod\\scripts\\post-x.ps1"}) {
		t.Fatal("expected guest path")
	}
	if !hasPostScript(InstallSpec{"post_script": "scripts/hook.ps1"}) {
		t.Fatal("expected relative post_script")
	}
	if hasPostScript(InstallSpec{}) {
		t.Fatal("expected false")
	}
}

func TestPostScriptProviderSet(t *testing.T) {
	if !postScriptProvider("exe") || postScriptProvider("brew") {
		t.Fatal("provider set mismatch")
	}
}

func TestSafePostScriptGuestName(t *testing.T) {
	got := safePostScriptGuestName("my/pkg@v1")
	if got != "post-my-pkg-v1.ps1" {
		t.Fatalf("got %q", got)
	}
}

func TestValidatePostScriptInstallRejectsBadArgv(t *testing.T) {
	err := validatePostScriptInstall(InstallSpec{
		"post_script": "hook.ps1",
		"post_argv":   "not-array",
	})
	if err == nil || !strings.Contains(err.Error(), "post_argv") {
		t.Fatalf("unexpected: %v", err)
	}
}

func TestParsePostCopyGuestPaths(t *testing.T) {
	paths := parsePostCopyGuestPaths(InstallSpec{
		"post_copy": []any{
			[]any{"host/config.json", "config.json"},
			map[string]any{"to": "extra/tool.exe"},
		},
	})
	if len(paths) != 2 || paths[0] != "config.json" || paths[1] != "extra/tool.exe" {
		t.Fatalf("paths=%v", paths)
	}
}

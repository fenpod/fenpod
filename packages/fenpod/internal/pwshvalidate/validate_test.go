package pwshvalidate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "packages", "fenpod")); err != nil {
		t.Skip("not inside the fenpod checkout")
	}
	return root
}

func TestASCIIRejectsBOMAndUnicode(t *testing.T) {
	issues := ASCIIIssues("x.ps1", append([]byte{0xEF, 0xBB, 0xBF}, []byte("Write-Host 'a — b'\n")...))
	kinds := map[string]bool{}
	for _, it := range issues {
		kinds[it.Kind] = true
	}
	if !kinds["bom"] || !kinds["ascii"] {
		t.Fatalf("%+v", issues)
	}
	if !strings.Contains(issues[1].Detail, "'—'") {
		t.Fatalf("detail should name the character: %s", issues[1].Detail)
	}
	if got := ASCIIIssues("x.ps1", []byte{0xff, 0xfe}); len(got) != 1 || got[0].Kind != "ascii" {
		t.Fatalf("invalid utf-8: %+v", got)
	}
}

func TestFileOKAndParseErrors(t *testing.T) {
	dir := t.TempDir()
	ok := filepath.Join(dir, "ok.ps1")
	_ = os.WriteFile(ok, []byte("Write-Host 'hello'\n"), 0o644)
	cmd := filepath.Join(dir, "x.cmd")
	_ = os.WriteFile(cmd, []byte("@echo off\r\n"), 0o644)
	v := New()
	defer v.Close()
	if issues := v.Files([]string{ok, cmd}); len(issues) != 0 {
		t.Fatalf("%+v", issues)
	}
	if issues := v.File(filepath.Join(dir, "nope.ps1")); len(issues) != 1 || issues[0].Kind != "missing" {
		t.Fatalf("%+v", issues)
	}
	if v.Pwsh == "" {
		t.Skip("pwsh not on PATH")
	}
	bad := filepath.Join(dir, "bad.ps1")
	_ = os.WriteFile(bad, []byte("function Broken {\n  if ($x {\n"), 0o644)
	issues := v.File(bad)
	if len(issues) == 0 || issues[0].Kind != "parse" || !parseLineRE.MatchString(issues[0].Detail) {
		t.Fatalf("want line:col parse errors, got %+v", issues)
	}
}

func TestMissingPwshRequired(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.ps1")
	_ = os.WriteFile(p, []byte("Write-Host 1\n"), 0o644)
	v := &Validator{RequireParse: true}
	if issues := v.File(p); len(issues) != 1 || issues[0].Kind != "pwsh" {
		t.Fatalf("%+v", issues)
	}
	v.RequireParse = false
	if issues := v.File(p); len(issues) != 0 {
		t.Fatalf("%+v", issues)
	}
}

func TestFormatRelative(t *testing.T) {
	got := Format([]Issue{{"/r/projects/a.ps1", "ascii", "bad"}}, "/r")
	if got != "FAIL projects/a.ps1 [ascii] bad" {
		t.Fatal(got)
	}
	if Format(nil, "/r") != "" {
		t.Fatal("empty")
	}
}

func TestRepoArtifactsSkipsDirs(t *testing.T) {
	root := t.TempDir()
	keep := filepath.Join(root, "projects", "p", "scripts", "a.PS1")
	skip := filepath.Join(root, "projects", "p", "node_modules", "b.ps1")
	for _, f := range []string{keep, skip} {
		_ = os.MkdirAll(filepath.Dir(f), 0o755)
		_ = os.WriteFile(f, []byte("x"), 0o644)
	}
	got, err := RepoArtifacts(root)
	if err != nil || len(got) != 1 || got[0] != keep {
		t.Fatalf("%v %v", got, err)
	}
}

// The repo's own guest scripts must stay valid (replaces the Python repo-wide tests).
func TestRepoScriptsValid(t *testing.T) {
	root := repoRoot(t)
	paths, err := RepoArtifacts(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 {
		t.Fatal("expected guest scripts under the repo roots")
	}
	v := New()
	defer v.Close()
	if issues := v.Files(paths); len(issues) > 0 {
		t.Fatalf("guest script issues (fix, then run scripts/validate-powershell.sh --all):\n%s", Format(issues, root))
	}
	for _, rel := range []string{
		"packages/windows-vm/scripts/provisioning/Stage-FenpodProvisioning.ps1",
		"packages/windows-vm/lib/powershell/Fenpod-SetupLog.ps1",
	} {
		if _, err := os.Stat(filepath.Join(root, rel)); err != nil {
			t.Errorf("critical provisioning script missing: %s", rel)
		}
	}
}

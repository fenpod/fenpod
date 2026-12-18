package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod/internal/ext"
)

func TestVersionJSON(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "fenpod")
	cmd := exec.Command("go", "build", "-o", exe, ".")
	cmd.Dir = filepath.Dir(mustHere(t))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	got, err := exec.Command(exe, "version", "--format", "json").Output()
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(got), &doc); err != nil {
		t.Fatalf("json: %v raw=%s", err, got)
	}
	if doc["implementation"] != "go" || doc["version"] == "" || doc["name"] != "fenpod" {
		t.Fatalf("unexpected version json: %+v", doc)
	}
	if doc["edition"] != "community" {
		t.Fatalf("expected community edition, got %+v", doc)
	}
	if doc["pro_binary"] != false {
		t.Fatalf("expected pro_binary=false for Community build, got %+v", doc["pro_binary"])
	}
	lic, _ := doc["license"].(map[string]any)
	if lic == nil || lic["status"] == nil {
		t.Fatalf("expected license status in version json: %+v", doc)
	}
}

func TestCatalogPlanValidateFixture(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "fenpod")
	cmd := exec.Command("go", "build", "-o", exe, ".")
	cmd.Dir = filepath.Dir(mustHere(t))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	plan := filepath.Join(filepath.Dir(mustHere(t)), "..", "..", "testdata", "contracts", "catalog", "plan-valid.json")
	got, err := exec.Command(exe, "catalog-plan", "validate", plan).CombinedOutput()
	if err != nil {
		t.Fatalf("validate: %v\n%s", err, got)
	}
	if string(bytes.TrimSpace(got)) != "ok" {
		t.Fatalf("want ok, got %s", got)
	}
}

func TestDoctorJSONKeys(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "fenpod")
	cmd := exec.Command("go", "build", "-o", exe, ".")
	cmd.Dir = filepath.Dir(mustHere(t))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	run := exec.Command(exe, "doctor", "--format", "json", "--skip-qemu-check")
	got, err := run.Output()
	if err != nil && len(got) == 0 {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(got, &doc); err != nil {
		t.Fatalf("json: %v raw=%s", err, got)
	}
	for _, key := range []string{"ok", "host", "qemu", "windows_image", "catalog", "project", "next_steps", "implementation", "edition"} {
		if _, ok := doc[key]; !ok {
			t.Fatalf("missing key %s in %s", key, got)
		}
	}
	ed, _ := doc["edition"].(map[string]any)
	if ed["edition"] != "community" && ed["edition"] != "pro" {
		t.Fatalf("edition.edition=%v", ed["edition"])
	}
}

func TestDoctorFromScratchJSONKey(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "fenpod")
	cmd := exec.Command("go", "build", "-o", exe, ".")
	cmd.Dir = filepath.Dir(mustHere(t))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	repo := filepath.Join(filepath.Dir(mustHere(t)), "..", "..", "..", "..")
	ws := filepath.Join(repo, "projects", "test")
	run := exec.Command(exe, "doctor", "--format", "json", "--skip-qemu-check", "--from-scratch", "--project", ws)
	got, err := run.Output() // stdout only (warnings go to stderr)
	if err != nil && len(got) == 0 {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(got, &doc); err != nil {
		t.Fatalf("json: %v raw=%s", err, got)
	}
	fs, ok := doc["from_scratch"].(map[string]any)
	if !ok || fs["provisioning_iso"] == nil {
		t.Fatalf("missing from_scratch: %s", got)
	}
	vm, _ := fs["vm_name"].(string)
	if !strings.HasPrefix(vm, "fenpod-test-") {
		t.Fatalf("doctor vm_name=%q want fenpod-test-*", vm)
	}
}

func TestProjectValidateDevMinimal(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "fenpod")
	cmd := exec.Command("go", "build", "-o", exe, ".")
	cmd.Dir = filepath.Dir(mustHere(t))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	repo := filepath.Join(filepath.Dir(mustHere(t)), "..", "..", "..", "..")
	ws := filepath.Join(repo, "projects", "dev-minimal")
	got, err := exec.Command(exe, "project", "validate", ws).CombinedOutput()
	if err != nil {
		t.Fatalf("validate: %v\n%s", err, got)
	}
	s := string(got)
	if !bytes.Contains(got, []byte("harness_root:")) || !bytes.Contains(got, []byte("dual_root:")) {
		t.Fatalf("output %s", s)
	}
}

func TestStateValidateDemo(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "fenpod")
	cmd := exec.Command("go", "build", "-o", exe, ".")
	cmd.Dir = filepath.Dir(mustHere(t))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	repo := filepath.Join(filepath.Dir(mustHere(t)), "..", "..", "..", "..")
	demo := filepath.Join(repo, "examples", "state", "demo-minimal-windows.json")
	got, err := exec.Command(exe, "state", "validate", demo).CombinedOutput()
	if err != nil {
		t.Fatalf("validate: %v\n%s", err, got)
	}
	if string(bytes.TrimSpace(got)) != "OK" {
		t.Fatalf("got %s", got)
	}
}

func TestCatalogValidateJSON(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "fenpod")
	cmd := exec.Command("go", "build", "-o", exe, ".")
	cmd.Dir = filepath.Dir(mustHere(t))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	repo := filepath.Join(filepath.Dir(mustHere(t)), "..", "..", "..", "..")
	cat := filepath.Join(repo, "packages", "windows-vm", "fenpod-catalog.json")
	got, err := exec.Command(exe, "catalog", "validate", cat, "--format", "json").Output()
	if err != nil {
		t.Fatalf("validate: %v\n%s", err, got)
	}
	var doc map[string]any
	if err := json.Unmarshal(got, &doc); err != nil {
		t.Fatalf("%s", got)
	}
	if doc["ok"] != true {
		t.Fatalf("%s", got)
	}
}

func TestValidateStateJSON(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "fenpod")
	cmd := exec.Command("go", "build", "-o", exe, ".")
	cmd.Dir = filepath.Dir(mustHere(t))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	repo := filepath.Join(filepath.Dir(mustHere(t)), "..", "..", "..", "..")
	demo := filepath.Join(repo, "examples", "state", "demo-minimal-windows.json")
	got, err := exec.Command(exe, "validate-state", demo, "--format", "json").Output()
	if err != nil {
		t.Fatalf("validate-state: %v\n%s", err, got)
	}
	var doc map[string]any
	if err := json.Unmarshal(got, &doc); err != nil {
		t.Fatalf("%s", got)
	}
	if doc["ok"] != true {
		t.Fatalf("%s", got)
	}
}

func TestCatalogListJSON(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "fenpod")
	cmd := exec.Command("go", "build", "-o", exe, ".")
	cmd.Dir = filepath.Dir(mustHere(t))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	got, err := exec.Command(exe, "catalog", "list", "--format", "json").Output()
	if err != nil {
		t.Fatalf("list: %v\n%s", err, got)
	}
	var doc map[string]any
	if err := json.Unmarshal(got, &doc); err != nil {
		t.Fatalf("%s", got)
	}
	pkgs, _ := doc["packages"].([]any)
	if len(pkgs) == 0 {
		t.Fatalf("empty packages %s", got)
	}
}

func TestProjectValidateJSON(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "fenpod")
	cmd := exec.Command("go", "build", "-o", exe, ".")
	cmd.Dir = filepath.Dir(mustHere(t))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	repo := filepath.Join(filepath.Dir(mustHere(t)), "..", "..", "..", "..")
	ws := filepath.Join(repo, "projects", "dev-minimal")
	got, err := exec.Command(exe, "project", "validate", ws, "--format", "json").Output()
	if err != nil {
		t.Fatalf("validate: %v\n%s", err, got)
	}
	var doc map[string]any
	if err := json.Unmarshal(got, &doc); err != nil {
		t.Fatalf("%s", got)
	}
	if doc["ok"] != true || doc["dual_root"] != true {
		t.Fatalf("%s", got)
	}
}

func TestHelpListsCommands(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "fenpod")
	cmd := exec.Command("go", "build", "-o", exe, ".")
	cmd.Dir = filepath.Dir(mustHere(t))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	got, err := exec.Command(exe, "help").CombinedOutput()
	if err != nil {
		t.Fatalf("help: %v\n%s", err, got)
	}
	s := string(got)
	for _, want := range []string{"create-vm", "resume", "check-guest", "destroy-vm", "automate", "diagnose", "mark-install-complete", "watch-setup", "guest-agent", "setup-host", "quickstart", "host", "manual", "unattend"} {
		if !strings.Contains(s, want) {
			t.Fatalf("help missing %q:\n%s", want, s)
		}
	}
}

func TestResumeJSONShape(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "fenpod")
	cmd := exec.Command("go", "build", "-o", exe, ".")
	cmd.Dir = filepath.Dir(mustHere(t))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	home := t.TempDir()
	c := exec.Command(exe, "resume", "--format", "json", "--vm-name", "no-such-vm-resume")
	c.Env = append(os.Environ(), "HOME="+home)
	got, err := c.CombinedOutput()
	if err != nil {
		t.Fatalf("resume: %v\n%s", err, got)
	}
	var doc map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(got), &doc); err != nil {
		t.Fatalf("json: %v raw=%s", err, got)
	}
	if doc["ok"] != true || doc["implementation"] != "go" {
		t.Fatalf("%s", got)
	}
	rec, _ := doc["recommendation"].(map[string]any)
	if rec["action"] == "" {
		t.Fatalf("%s", got)
	}
}

func TestAutomateDryRunTextPlain(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "fenpod")
	cmd := exec.Command("go", "build", "-o", exe, ".")
	cmd.Dir = filepath.Dir(mustHere(t))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	c := exec.Command(exe, "automate", "--dry-run", "--format", "text", "--vm-name", "demo")
	c.Env = append(os.Environ(), "NO_COLOR=1", "FENPOD_PLAIN=1")
	got, err := c.CombinedOutput()
	if err != nil {
		t.Fatalf("automate: %v\n%s", err, got)
	}
	s := string(got)
	if strings.Contains(s, "\x1b[") {
		t.Fatalf("ANSI under NO_COLOR: %q", s)
	}
	if !strings.Contains(s, "[ok]") && !strings.Contains(s, "[skip]") {
		t.Fatalf("%s", s)
	}
	if !strings.Contains(s, "create-vm") {
		t.Fatalf("%s", s)
	}
}

func mustHere(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(wd, "main.go")
}

func TestEveryRegisteredCommandHasHelp(t *testing.T) {
	groups := map[string]bool{}
	for _, g := range helpGroups {
		groups[g] = true
	}
	for _, c := range registeredCommands() {
		d, ok := lookupCommandDoc(c)
		if !ok {
			t.Fatalf("command %q has no help entry", c)
		}
		if d.Summary == "" || !strings.HasPrefix(d.Usage, c) || !groups[d.Group] {
			t.Fatalf("bad help entry for %q: %+v", c, d)
		}
	}
}

func TestHelpGroupedAndPerCommand(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "fenpod")
	cmd := exec.Command("go", "build", "-o", exe, ".")
	cmd.Dir = filepath.Dir(mustHere(t))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	got, err := exec.Command(exe, "help").CombinedOutput()
	if err != nil {
		t.Fatalf("help: %v\n%s", err, got)
	}
	for _, want := range []string{"Getting started:", "VM lifecycle:", "Licence & Pro:", "cache (Pro)", "diagnose (Pro)", "Create a QEMU Windows VM"} {
		if !strings.Contains(string(got), want) {
			t.Fatalf("help missing %q:\n%s", want, got)
		}
	}
	for _, c := range registeredCommands() {
		for _, args := range [][]string{{c, "--help"}, {c, "-h"}, {"help", c}} {
			out, err := exec.Command(exe, args...).CombinedOutput()
			if err != nil {
				t.Fatalf("%v: %v\n%s", args, err, out)
			}
			if !strings.HasPrefix(string(out), "usage: fenpod "+c) || strings.Contains(string(out), "unknown flag") {
				t.Fatalf("%v: unexpected output:\n%s", args, out)
			}
		}
	}
	if out, err := exec.Command(exe, "help", "no-such-cmd").CombinedOutput(); err == nil {
		t.Fatalf("help for unknown command should fail:\n%s", out)
	}
}

func TestExtensionVerbReceivesHelp(t *testing.T) {
	if !wantsGenericHelp([]string{"cache", "--help"}) {
		t.Fatal("unregistered verb should get generic help")
	}
	ext.RegisterHostCLI("test-help-verb", func([]string) error { return nil })
	if wantsGenericHelp([]string{"test-help-verb", "--help"}) || wantsGenericHelp([]string{"test-help-verb", "-h"}) {
		t.Fatal("registered extension verb must receive --help itself")
	}
	if wantsGenericHelp([]string{"cache"}) {
		t.Fatal("no --help flag")
	}
}

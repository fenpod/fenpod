package provision

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
	"github.com/fenpod/fenpod/packages/fenpod/internal/paths"
)

func emptySplit() *CatalogSplit {
	return EmptyCatalogSplit()
}

func stubAgent(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "fenpod-agent-stub.exe")
	if err := os.WriteFile(p, append([]byte("MZ"), make([]byte, 64)...), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FENPOD_AGENT_BINARY", p)
	return p
}

func TestPopulateProvisioningStagingLayout(t *testing.T) {
	stubAgent(t)
	staging := filepath.Join(t.TempDir(), "iso-root")
	vmDir := filepath.Join(t.TempDir(), "windows-vm")
	if err := PopulateProvisioningStaging(staging, PopulateOptions{VMDir: vmDir, Catalog: emptySplit()}); err != nil {
		t.Fatal(err)
	}
	marker := env.ProvisioningMarker()
	if _, err := os.Stat(filepath.Join(staging, marker)); err != nil {
		t.Fatal(err)
	}
	cmd, err := os.ReadFile(filepath.Join(staging, "SetupComplete.cmd"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(cmd)
	if !strings.Contains(s, "LOCAL SYSTEM") || !strings.Contains(s, env.AgentExeName()) || !strings.Contains(s, "bootstrap") || !strings.Contains(s, `C:\Provisioning\fenpod`) {
		t.Fatalf("%s", s)
	}
	if _, err := os.Stat(filepath.Join(staging, env.AgentExeName())); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(staging, env.SetupCompletePS1Name())); err == nil {
		t.Fatal("setupcomplete ps1 must not be staged")
	}
	uac, _ := os.ReadFile(filepath.Join(staging, "policy", "uac-dev-never-notify.reg"))
	wu, _ := os.ReadFile(filepath.Join(staging, "policy", "wu-defer-auto-update-dev.reg"))
	if !strings.Contains(string(uac), "ConsentPromptBehaviorAdmin") {
		t.Fatalf("%s", uac)
	}
	if !strings.Contains(string(wu), "AUOptions") {
		t.Fatalf("%s", wu)
	}
	if _, err := os.Stat(filepath.Join(staging, "catalog", "catalog-plan-initial.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(staging, "catalog", "catalog-plan-additional.json")); err != nil {
		t.Fatal(err)
	}
}

func TestPopulateCopiesOptionalPayload(t *testing.T) {
	stubAgent(t)
	vmDir := filepath.Join(t.TempDir(), "windows-vm")
	payload := filepath.Join(vmDir, "provisioning-payload", "bin")
	if err := os.MkdirAll(payload, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(payload, "setup.exe"), append([]byte("MZ"), make([]byte, 100)...), 0o644); err != nil {
		t.Fatal(err)
	}
	staging := filepath.Join(t.TempDir(), "iso-root")
	if err := PopulateProvisioningStaging(staging, PopulateOptions{VMDir: vmDir}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(staging, "payload", "bin", "setup.exe")); err != nil {
		t.Fatal(err)
	}
}

func TestPopulateNilCatalogStillWritesPlanFiles(t *testing.T) {
	stubAgent(t)
	staging := filepath.Join(t.TempDir(), "iso-root")
	vmDir := filepath.Join(t.TempDir(), "windows-vm")
	if err := PopulateProvisioningStaging(staging, PopulateOptions{VMDir: vmDir}); err != nil {
		t.Fatal(err)
	}
	ok, errors := ValidateProvisioningStaging(staging)
	if !ok {
		t.Fatalf("validation failed: %v", errors)
	}
	if _, err := os.Stat(filepath.Join(staging, "catalog", "catalog-plan-initial.json")); err != nil {
		t.Fatal(err)
	}
}

func TestPopulateDoesNotBakeVCRedistOnISO(t *testing.T) {
	stubAgent(t)
	harness := t.TempDir()
	vmDir := filepath.Join(harness, "packages", "windows-vm")
	if err := os.MkdirAll(filepath.Join(vmDir, "scripts", "provisioning"), 0o755); err != nil {
		t.Fatal(err)
	}
	cache := filepath.Join(harness, ".cache", "fenpod", "catalog-staging")
	if err := os.MkdirAll(filepath.Join(cache, "vc-redist-x86", "latest"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(cache, "vc-redist-x64", "latest"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(cache, "vc-redist-x86", "latest", "vc_redist.x86.exe"), []byte("MZ"), 0o644)
	_ = os.WriteFile(filepath.Join(cache, "vc-redist-x64", "latest", "vc_redist.x64.exe"), []byte("MZ"), 0o644)
	staging := filepath.Join(t.TempDir(), "iso-root")
	if err := PopulateProvisioningStaging(staging, PopulateOptions{VMDir: vmDir, HarnessRoot: harness}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(staging, "payload", "bin", "vc_redist.x86.exe")); err == nil {
		t.Fatal("vcredist must not be on ISO")
	}
	if _, err := os.Stat(filepath.Join(staging, "payload", "bin", "vc_redist.x64.exe")); err == nil {
		t.Fatal("vcredist must not be on ISO")
	}
}

func TestProvisioningStagingIncludesSpecializeHookScripts(t *testing.T) {
	stubAgent(t)
	root, err := paths.ResolveHarnessRoot("")
	if err != nil {
		t.Fatal(err)
	}
	staging := filepath.Join(t.TempDir(), "staging")
	vmDir := filepath.Join(t.TempDir(), "vm")
	if err := os.Mkdir(vmDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := PopulateProvisioningStaging(staging, PopulateOptions{
		VMDir:       vmDir,
		HarnessRoot: root,
		Catalog:     nil,
	}); err != nil {
		t.Fatal(err)
	}
	mustExist := []string{
		"fenpod-stage.cmd",
		"Stage-FenpodProvisioning.ps1",
		filepath.Join("lib", "powershell", "Fenpod-SetupLog.ps1"),
		filepath.Join("scripts", "Tail-FenpodGuestLogs.ps1"),
		"diagnostics.manifest.json",
		"fenpod-provisioning.json",
	}
	for _, rel := range mustExist {
		if _, err := os.Stat(filepath.Join(staging, rel)); err != nil {
			t.Fatalf("missing %s: %v", rel, err)
		}
	}
	mustAbsent := []string{
		filepath.Join("lib", "powershell", "Fenpod-Progress.ps1"),
		filepath.Join("scripts", "Launch-FenpodGuestTools.ps1"),
		filepath.Join("scripts", "Apply-CatalogPackage.ps1"),
		filepath.Join("scripts", "Check-GuestProvision.ps1"),
	}
	for _, rel := range mustAbsent {
		if _, err := os.Stat(filepath.Join(staging, rel)); err == nil {
			t.Fatalf("unexpected %s", rel)
		}
	}
}

func TestPopulateStagingUsesTokenVMDir(t *testing.T) {
	stubAgent(t)
	vmDir := filepath.Join(t.TempDir(), "windows-vm")
	if err := os.Mkdir(vmDir, 0o755); err != nil {
		t.Fatal(err)
	}
	legacy := filepath.Join(vmDir, ".fenpod")
	if err := os.Mkdir(legacy, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "agent-token.txt"), []byte("legacy-token\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	tokenVM := filepath.Join(t.TempDir(), "qemu-vm")
	per := filepath.Join(tokenVM, ".fenpod")
	if err := os.MkdirAll(per, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(per, "agent-token.txt"), []byte("per-vm-token\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	staging := filepath.Join(t.TempDir(), "iso-root")
	if err := PopulateProvisioningStaging(staging, PopulateOptions{
		VMDir:      vmDir,
		TokenVMDir: tokenVM,
		Catalog:    emptySplit(),
	}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(staging, "token.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(got)) != "per-vm-token" {
		t.Fatalf("%q", got)
	}
}

func TestProvisioningISONotCurrentWhenHostTokenMissing(t *testing.T) {
	t.Setenv("FENPOD_AGENT_TOKEN", "")
	vmDir := filepath.Join(t.TempDir(), "windows-vm")
	if err := os.Mkdir(vmDir, 0o755); err != nil {
		t.Fatal(err)
	}
	vmHome := filepath.Join(t.TempDir(), "vm-home")
	token := filepath.Join(vmHome, ".fenpod", "agent-token.txt")
	if err := os.MkdirAll(filepath.Dir(token), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(token, []byte("t\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	iso := filepath.Join(t.TempDir(), "fenpod-provisioning.iso")
	if err := os.WriteFile(iso, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.Chtimes(token, time.Unix(1, 0), time.Unix(1, 0))
	_ = os.Chtimes(iso, time.Unix(4_000_000_000, 0), time.Unix(4_000_000_000, 0))
	if !ProvisioningISOIsCurrent(iso, vmDir, "", vmHome) {
		t.Fatal("expected current while token exists")
	}
	if err := os.Remove(token); err != nil {
		t.Fatal(err)
	}
	if ProvisioningISOIsCurrent(iso, vmDir, "", vmHome) {
		t.Fatal("expected stale after token deleted")
	}
}

func TestPopulateStagingCopiesPostScripts(t *testing.T) {
	stubAgent(t)
	harness := t.TempDir()
	hook := filepath.Join(harness, "hook.ps1")
	if err := os.WriteFile(hook, []byte("# post\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	staging := filepath.Join(t.TempDir(), "iso-root")
	vmDir := filepath.Join(t.TempDir(), "windows-vm")
	split := &CatalogSplit{
		InitialPlan: map[string]any{"version": 1, "role": "initial", "steps": []any{}},
		AdditionalPlan: map[string]any{
			"version": 1,
			"role":    "additional",
			"steps": []any{
				map[string]any{
					"package_id": "git",
					"provider":   "winget",
					"install": map[string]any{
						"winget_id":        "Git.Git",
						"post_script":      "hook.ps1",
						"post_script_root": "harness",
					},
				},
			},
		},
	}
	if err := PopulateProvisioningStaging(staging, PopulateOptions{
		VMDir: vmDir, HarnessRoot: harness, Catalog: split,
	}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(staging, "scripts", "post-git.ps1"))
	if err != nil || !strings.Contains(string(raw), "# post") {
		t.Fatalf("%s %v", raw, err)
	}
	install := split.AdditionalPlan["steps"].([]any)[0].(map[string]any)["install"].(map[string]any)
	if guest, _ := install["post_script_guest"].(string); !strings.Contains(guest, `post-git.ps1`) {
		t.Fatalf("%v", install)
	}
}

package provision

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseSetupCompleteLogOK(t *testing.T) {
	status, issues := ParseSetupCompleteLog("2026-01-01T00:00:00 fenpod-setupcomplete start\n2026-01-01T00:01:00 fenpod-setupcomplete ok\n")
	if status != "ok" || len(issues) != 0 {
		t.Fatalf("%s %v", status, issues)
	}
}

func TestParseSetupCompleteLogFailed(t *testing.T) {
	text := "2026-01-01T00:00:00 fenpod-setupcomplete start\n2026-01-01T00:01:00 ERR catalog-plan-initial exit 1\n"
	status, issues := ParseSetupCompleteLog(text)
	if status != "failed" || len(issues) == 0 {
		t.Fatalf("%s %v", status, issues)
	}
}

func TestParseSetupCompleteLogMissing(t *testing.T) {
	status, issues := ParseSetupCompleteLog("")
	if status != "missing" || issues != nil && len(issues) != 0 {
		t.Fatalf("%s %v", status, issues)
	}
}

func TestValidateProvisioningStagingRequiresLayout(t *testing.T) {
	staging := filepath.Join(t.TempDir(), "staging")
	if err := os.Mkdir(staging, 0o755); err != nil {
		t.Fatal(err)
	}
	ok, errors := ValidateProvisioningStaging(staging)
	if ok {
		t.Fatal("expected fail")
	}
	found := false
	for _, e := range errors {
		if strings.Contains(e, "SetupComplete.cmd") {
			found = true
		}
	}
	if !found {
		t.Fatalf("%v", errors)
	}
}

func TestValidateProvisioningStagingAcceptsPopulated(t *testing.T) {
	staging := filepath.Join(t.TempDir(), "iso-root")
	if err := WriteSetupCompleteAgentCMD(staging); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(staging, "fenpod-agent.exe"), append([]byte("MZ"), make([]byte, 64)...), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(staging, ".fenpod-provisioning"), []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(staging, "policy"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(staging, "policy", "uac-dev-never-notify.reg"), []byte("Windows Registry Editor"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(staging, "catalog"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(staging, "catalog", "catalog-plan-initial.json"), []byte(`{"version":1,"role":"initial","steps":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(staging, "catalog", "catalog-plan-additional.json"), []byte(`{"version":1,"role":"additional","steps":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	ok, errors := ValidateProvisioningStaging(staging)
	if !ok {
		t.Fatalf("%v", errors)
	}
}

func TestSetupCompleteCMDBootstrapsFenpodAgent(t *testing.T) {
	dir := t.TempDir()
	if err := WriteSetupCompleteAgentCMD(dir); err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile(filepath.Join(dir, "SetupComplete.cmd"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(text)
	if !strings.Contains(s, "fenpod-agent.exe") || !strings.Contains(s, "bootstrap --provisioning-root") || !strings.Contains(s, "--install-service") {
		t.Fatalf("%s", s)
	}
}

func TestParseAgentReadyJSONOK(t *testing.T) {
	status, errs := ParseAgentReadyJSON(`{"ready": true, "ts": "2026-01-01T00:00:00Z"}`)
	if status != "ok" || len(errs) != 0 {
		t.Fatalf("%s %v", status, errs)
	}
}

func TestResolveSetupCompleteLogPrefersMirrorOK(t *testing.T) {
	primary := "2026-07-01T13:04:17.3896835Z RDP enable\n"
	mirror := "2026-07-01T13:04:17.3896835Z RDP enable\n2026-07-01T13:04:22.7150003Z virtio guest install ok\n2026-07-01T13:04:22.7150003Z fenpod-setupcomplete ok\n"
	path, _, status, issues := ResolveSetupCompleteLog([][2]string{
		{`C:\Provisioning\fenpod\setupcomplete.log`, primary},
		{`C:\ProgramData\fenpod\logs\setupcomplete.log`, mirror},
	})
	if status != "ok" || len(issues) != 0 {
		t.Fatalf("%s %v", status, issues)
	}
	if !strings.Contains(path, "ProgramData") {
		t.Fatalf("%s", path)
	}
}

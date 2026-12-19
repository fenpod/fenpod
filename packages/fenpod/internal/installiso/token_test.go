package installiso

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod/internal/paths"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/repack"
)

func readTrim(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(raw))
}

func TestUseISOAgentTokenAdoptsCachedToken(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("FENPOD_AGENT_TOKEN", "")
	harness := t.TempDir()
	staging := filepath.Join(harness, paths.WindowsVMRelpath(), "cache", "provisioning-iso-staging")
	if err := os.MkdirAll(staging, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(staging, "token.txt"), []byte("fresh-random-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	spec := &qemu.CreateVmSpec{VMName: "tokvm", RepoRoot: harness}
	if err := useISOAgentToken(spec, "token-of-the-cached-iso"); err != nil {
		t.Fatal(err)
	}
	vmDir, _ := paths.QemuVMDir("tokvm")
	tokenFile := filepath.Join(vmDir, ".fenpod", "agent-token.txt")
	if got := readTrim(t, tokenFile); got != "token-of-the-cached-iso" {
		t.Fatalf("VM token = %q", got)
	}
	if st, _ := os.Stat(tokenFile); st.Mode().Perm() != 0o600 {
		t.Fatalf("token file mode %v", st.Mode().Perm())
	}
	// create-vm restores the VM token from staging after a from-scratch wipe.
	if got := readTrim(t, filepath.Join(staging, "token.txt")); got != "token-of-the-cached-iso" {
		t.Fatalf("staging token = %q", got)
	}
}

func TestUseISOAgentTokenKeepsVMTokenWhenISOHasNone(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("FENPOD_AGENT_TOKEN", "")
	spec := &qemu.CreateVmSpec{VMName: "tokvm2", RepoRoot: t.TempDir()}
	if err := useISOAgentToken(spec, ""); err != nil {
		t.Fatal(err)
	}
	vmDir, _ := paths.QemuVMDir("tokvm2")
	if got := readTrim(t, filepath.Join(vmDir, ".fenpod", "agent-token.txt")); len(got) < 20 {
		t.Fatalf("expected a generated token, got %q", got)
	}
}

func TestUseISOAgentTokenRespectsExplicitToken(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("FENPOD_AGENT_TOKEN", "explicit-token")
	spec := &qemu.CreateVmSpec{VMName: "tokvm3", RepoRoot: t.TempDir()}
	if err := useISOAgentToken(spec, "iso-token"); err != nil {
		t.Fatal(err)
	}
	vmDir, _ := paths.QemuVMDir("tokvm3")
	if _, err := os.Stat(filepath.Join(vmDir, ".fenpod", "agent-token.txt")); err == nil {
		t.Fatal("with FENPOD_AGENT_TOKEN set no token file is written")
	}
}

func TestRecordInstallISOWritesTheVMsOwnRecord(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	spec := &qemu.CreateVmSpec{VMName: "recvm"}
	vmDir, _ := paths.QemuVMDir("recvm")
	cases := []struct {
		name string
		meta repack.Metadata
		want repack.VMInstallRecord
	}{
		{"provisioned media", repack.Metadata{Fingerprint: "fp1", ProvisioningEmbedded: true, AgentToken: "ta"}, repack.VMInstallRecord{Fingerprint: "fp1", AgentToken: "ta"}},
		{"no provisioning drops the record", repack.Metadata{Fingerprint: "fp1", AgentToken: "ta"}, repack.VMInstallRecord{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := recordInstallISO(spec, tc.meta); err != nil {
				t.Fatal(err)
			}
			got, _ := repack.ReadVMInstallRecord(vmDir)
			if got != tc.want {
				t.Fatalf("got %+v want %+v", got, tc.want)
			}
		})
	}
}

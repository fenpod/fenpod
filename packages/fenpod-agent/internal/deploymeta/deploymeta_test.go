package deploymeta

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRecordBootstrapAndUpgrade(t *testing.T) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "fenpod-agent.exe")
	if err := os.WriteFile(binary, []byte("agent-binary-v1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := RecordBootstrap(dir, binary); err != nil {
		t.Fatal(err)
	}
	first, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if first.DeployedAt == "" || first.Version == "" {
		t.Fatalf("bootstrap record incomplete: %+v", first)
	}
	if first.BinarySHA256 == "" {
		t.Fatal("expected binary sha256")
	}
	if err := os.WriteFile(binary, []byte("agent-binary-v2"), 0o644); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(dir, "upgrade.exe")
	if err := RecordUpgrade(dir, binary, source); err != nil {
		t.Fatal(err)
	}
	second, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if second.UpgradedAt == "" {
		t.Fatal("expected upgraded_at")
	}
	if second.PreviousVersion != first.Version {
		t.Fatalf("previous_version=%q want %q", second.PreviousVersion, first.Version)
	}
}

func TestEnsurePresentBackfill(t *testing.T) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "fenpod-agent.exe")
	if err := os.WriteFile(binary, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := EnsurePresent(dir, binary); err != nil {
		t.Fatal(err)
	}
	info, err := Load(dir)
	if err != nil || info.DeployedAt == "" {
		t.Fatalf("EnsurePresent: %+v err=%v", info, err)
	}
}

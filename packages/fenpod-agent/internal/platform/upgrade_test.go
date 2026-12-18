package platform_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/ospolicy"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/paths"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/platform"
)

func TestBuildUpgradeArgvDefaults(t *testing.T) {
	argv, err := platform.BuildUpgradeArgv(platform.UpgradeSpawnOptions{
		SourcePath: `C:\ProgramData\fenpod\catalog-staging\fenpod-agent-upgrade.exe`,
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"upgrade",
		"--source", `C:\ProgramData\fenpod\catalog-staging\fenpod-agent-upgrade.exe`,
		"--config", platform.ServiceConfigPath(),
		"--service-name", paths.DefaultServiceName,
	}
	if len(argv) != len(want) {
		t.Fatalf("argv=%v want=%v", argv, want)
	}
	for i := range want {
		if argv[i] != want[i] {
			t.Fatalf("argv[%d]=%q want %q", i, argv[i], want[i])
		}
	}
}

func TestInstallUpgradeBinaryCopies(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "source.exe")
	dest := filepath.Join(dir, "nested", "fenpod-agent.exe")
	if err := os.WriteFile(source, []byte("simulated-agent-binary"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := platform.InstallUpgradeBinaryForTest(source, dest); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "simulated-agent-binary" {
		t.Fatalf("dest=%q", data)
	}
}

func TestUpgradeUnsupportedOnNonWindows(t *testing.T) {
	if ospolicy.IsTargetHost() {
		t.Skip("native windows")
	}
	if err := platform.Upgrade(platform.UpgradeOptions{}); err != ospolicy.ErrUnsupported {
		t.Fatalf("err=%v want ErrUnsupported", err)
	}
	if err := platform.SpawnDetachedUpgrade(platform.UpgradeSpawnOptions{SourcePath: "x.exe"}); err != ospolicy.ErrUnsupported {
		t.Fatalf("spawn err=%v want ErrUnsupported", err)
	}
}

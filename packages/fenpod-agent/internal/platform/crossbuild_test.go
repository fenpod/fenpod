package platform_test

import (
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/ospolicy"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/platform"
)

func TestBootstrapUnsupportedOnNonWindows(t *testing.T) {
	if ospolicy.IsTargetHost() {
		t.Skip("native windows")
	}
	if err := platform.Bootstrap(platform.BootstrapOptions{}); err != ospolicy.ErrUnsupported {
		t.Fatalf("err=%v want ErrUnsupported", err)
	}
}

func TestSpawnDetachedUpgradeUnsupportedOnNonWindows(t *testing.T) {
	if ospolicy.IsTargetHost() {
		t.Skip("native windows")
	}
	if err := platform.SpawnDetachedUpgrade(platform.UpgradeSpawnOptions{SourcePath: "x.exe"}); err != ospolicy.ErrUnsupported {
		t.Fatalf("err=%v want ErrUnsupported", err)
	}
}

func TestStageUnsupportedOnNonWindows(t *testing.T) {
	if ospolicy.IsTargetHost() {
		t.Skip("native windows")
	}
	if err := platform.Stage("", ""); err != ospolicy.ErrUnsupported {
		t.Fatalf("err=%v want ErrUnsupported", err)
	}
}

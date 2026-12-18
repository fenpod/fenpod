package catalog

import (
	"context"
	"testing"
	"time"
)

func TestIntFromInstall(t *testing.T) {
	in := InstallSpec{"timeout_seconds": 900.0}
	if got := intFromInstall(in, "timeout_seconds", 0); got != 900 {
		t.Fatalf("got %d", got)
	}
	if got := intFromInstall(InstallSpec{}, "timeout_seconds", 42); got != 42 {
		t.Fatalf("default got %d", got)
	}
	if got := intFromInstall(InstallSpec{"timeout_seconds": "120"}, "timeout_seconds", 0); got != 120 {
		t.Fatalf("string got %d", got)
	}
}

func TestWithInstallTimeoutDefaultForExe(t *testing.T) {
	ctx, cancel, sec := withInstallTimeout(context.Background(), "exe", InstallSpec{})
	defer cancel()
	if sec != DefaultInstallerTimeoutSec {
		t.Fatalf("sec=%d want %d", sec, DefaultInstallerTimeoutSec)
	}
	deadline, ok := ctx.Deadline()
	if !ok {
		t.Fatal("expected deadline")
	}
	remain := time.Until(deadline)
	if remain < 1190*time.Second || remain > 1210*time.Second {
		t.Fatalf("remain=%s", remain)
	}
}

func TestWithInstallTimeoutExplicit(t *testing.T) {
	ctx, cancel, sec := withInstallTimeout(context.Background(), "exe", InstallSpec{"timeout_seconds": 30})
	defer cancel()
	if sec != 30 {
		t.Fatalf("sec=%d", sec)
	}
	deadline, ok := ctx.Deadline()
	if !ok {
		t.Fatal("expected deadline")
	}
	if time.Until(deadline) > 35*time.Second {
		t.Fatalf("deadline too far: %s", time.Until(deadline))
	}
}

func TestWithInstallTimeoutSkippedForWinget(t *testing.T) {
	ctx, cancel, sec := withInstallTimeout(context.Background(), "winget", InstallSpec{})
	defer cancel()
	if sec != 0 {
		t.Fatalf("sec=%d want 0", sec)
	}
	if _, ok := ctx.Deadline(); ok {
		t.Fatal("winget must not get a default step deadline")
	}
}

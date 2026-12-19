package catalog

import (
	"context"
	"os/exec"
	"runtime"
	"testing"
	"time"
)

func helperSleep(ctx context.Context, seconds string) *exec.Cmd {
	if runtime.GOOS == "windows" {
		return exec.CommandContext(ctx, "cmd.exe", "/c", "ping -n "+seconds+" 127.0.0.1 >NUL")
	}
	return exec.CommandContext(ctx, "sleep", seconds)
}

func TestExitFromRunSuccessAndExitCode(t *testing.T) {
	ok := exec.Command(goBinary(t), "version")
	if code, err := exitFromRun(ok, ok.Run()); code != 0 || err != nil {
		t.Fatalf("success: code=%d err=%v", code, err)
	}
	bad := exec.Command(goBinary(t), "definitely-not-a-go-command")
	code, err := exitFromRun(bad, bad.Run())
	if code == 0 || err == nil {
		t.Fatalf("failure: code=%d err=%v", code, err)
	}
	missing := exec.Command("fenpod-no-such-binary-xyz")
	if code, err := exitFromRun(missing, missing.Run()); code != 1 || err == nil {
		t.Fatalf("missing binary: code=%d err=%v", code, err)
	}
}

func TestKillTreeOnCancelEndsTimedOutCommand(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	cmd := helperSleep(ctx, "60")
	killTreeOnCancel(cmd)
	start := time.Now()
	code, err := exitFromRun(cmd, cmd.Run())
	if err == nil || code == 0 {
		t.Fatalf("timed-out command must fail: code=%d err=%v", code, err)
	}
	if elapsed := time.Since(start); elapsed > 20*time.Second {
		t.Fatalf("cancel took %s", elapsed)
	}
	if ctx.Err() != context.DeadlineExceeded {
		t.Fatalf("ctx.Err()=%v", ctx.Err())
	}
}

func TestKillTreeOnCancelSetsWaitDelay(t *testing.T) {
	cmd := exec.Command(goBinary(t), "version")
	killTreeOnCancel(cmd)
	if cmd.WaitDelay != outputWaitDelay || cmd.Cancel == nil {
		t.Fatalf("WaitDelay=%s Cancel set=%v", cmd.WaitDelay, cmd.Cancel != nil)
	}
	// Cancel before Start must not panic or fail.
	if err := cmd.Cancel(); err != nil {
		t.Fatalf("Cancel before Start: %v", err)
	}
}

func goBinary(t *testing.T) string {
	t.Helper()
	path, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go binary not on PATH")
	}
	return path
}

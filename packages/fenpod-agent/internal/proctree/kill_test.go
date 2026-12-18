package proctree

import (
	"os/exec"
	"runtime"
	"testing"
	"time"
)

func TestKillIgnoresBadPid(t *testing.T) {
	if err := Kill(0); err != nil {
		t.Fatalf("pid 0: %v", err)
	}
	if err := Kill(-5); err != nil {
		t.Fatalf("negative pid: %v", err)
	}
}

func TestKillEndsRunningProcess(t *testing.T) {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("cmd.exe", "/c", "ping -n 60 127.0.0.1 >NUL")
	} else {
		cmd = exec.Command("sleep", "60")
	}
	if err := cmd.Start(); err != nil {
		t.Skipf("cannot start helper process: %v", err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	if err := Kill(cmd.Process.Pid); err != nil {
		t.Fatalf("Kill: %v", err)
	}
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("process still running 10s after Kill")
	}
	// A second Kill on the exited process must not fail.
	if err := Kill(cmd.Process.Pid); err != nil {
		t.Fatalf("Kill on exited process: %v", err)
	}
}

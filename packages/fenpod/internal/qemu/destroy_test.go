package qemu

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestStopVMFailsClosedWhenPidfileMissingButQMPLive(t *testing.T) {
	// UNIX socket paths are ~104 bytes; t.TempDir is too long on macOS.
	home, err := os.MkdirTemp("/tmp", "wbst")
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(home) })
	t.Setenv("HOME", home)
	vmName := "orphan-qmp"
	vmDir := filepath.Join(home, ".fenpod", "qemu", vmName)
	if err := os.MkdirAll(vmDir, 0o755); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("unix", ControlSocketPath(vmDir))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	err = StopVM(vmName, true)
	if err == nil || !strings.Contains(err.Error(), "QMP still answers") {
		t.Fatalf("err=%v want orphan QMP refuse", err)
	}
}

func TestStopVMFailsClosedWhenPidfileDeadButQMPLive(t *testing.T) {
	home, err := os.MkdirTemp("/tmp", "wbst")
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(home) })
	t.Setenv("HOME", home)
	vmName := "stale-pid"
	vmDir := filepath.Join(home, ".fenpod", "qemu", vmName)
	if err := os.MkdirAll(vmDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Dead PID in qemu.pid + live QMP listener (orphan / wrong pid).
	if err := os.WriteFile(PidFilePath(vmDir), []byte("999999\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("unix", ControlSocketPath(vmDir))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	err = StopVM(vmName, true)
	if err == nil || !strings.Contains(err.Error(), "QMP still answers") {
		t.Fatalf("err=%v want stale-pidfile refuse", err)
	}
	if _, err := os.Stat(PidFilePath(vmDir)); err != nil {
		t.Fatal("qemu.pid must remain when stop fails closed")
	}
}

func TestStopVMClearsStaleSocketsWithoutPidfile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	vmName := "stale-socks"
	vmDir := filepath.Join(home, ".fenpod", "qemu", vmName)
	if err := os.MkdirAll(vmDir, 0o755); err != nil {
		t.Fatal(err)
	}
	ctl := ControlSocketPath(vmDir)
	if err := os.WriteFile(ctl, []byte("not-a-socket"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := StopVM(vmName, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(ctl); !os.IsNotExist(err) {
		t.Fatal("stale control sock should be removed")
	}
}

func TestStopVMFailsClosedWhenProcessSurvives(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	vmName := "sticky-qemu"
	vmDir := filepath.Join(home, ".fenpod", "qemu", vmName)
	if err := os.MkdirAll(vmDir, 0o755); err != nil {
		t.Fatal(err)
	}
	pidFile := PidFilePath(vmDir)
	pid := os.Getpid()
	if err := os.WriteFile(pidFile, []byte(strconv.Itoa(pid)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Direct postcondition check (avoid signaling the test process).
	if err := clearPidFileIfStopped(vmName, vmDir, pidFile, pid); err == nil {
		t.Fatal("must fail closed while this test process is still alive")
	} else if !strings.Contains(err.Error(), "still running") {
		t.Fatalf("err=%v want still running", err)
	}
	if _, err := os.Stat(pidFile); err != nil {
		t.Fatal("qemu.pid must remain when stop fails closed")
	}
}

func TestStopVMRemovesPidWhenProcessExits(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	vmName := "dying-qemu"
	vmDir := filepath.Join(home, ".fenpod", "qemu", vmName)
	if err := os.MkdirAll(vmDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("sleep", "30")
	if err := cmd.Start(); err != nil {
		t.Skip(err)
	}
	pid := cmd.Process.Pid
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	})
	if err := os.WriteFile(PidFilePath(vmDir), []byte(strconv.Itoa(pid)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := StopVM(vmName, true); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(PidFilePath(vmDir)); os.IsNotExist(err) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("qemu.pid should be removed after successful stop")
}

func TestDestroyVMRequiresConfirm(t *testing.T) {
	_, err := DestroyVM("x", false)
	if err == nil {
		t.Fatal("expected confirm required")
	}
}

func TestDestroyVMRemovesDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	vmName := "scratch-destroy"
	vmDir := filepath.Join(home, ".fenpod", "qemu", vmName)
	if err := os.MkdirAll(vmDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(vmDir, "launch-spec.json"), []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(DiskPath(vmDir, vmName), []byte("qcow"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := DestroyVM(vmName, true)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Removed {
		t.Fatalf("%+v", res)
	}
	if _, err := os.Stat(vmDir); !os.IsNotExist(err) {
		t.Fatalf("dir still present: %v", err)
	}
}

func TestStopVMKillsAProcessThatIgnoresTheRequest(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	vmName := "deaf-qemu"
	vmDir := filepath.Join(home, ".fenpod", "qemu", vmName)
	if err := os.MkdirAll(vmDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Ignores SIGTERM; "ready" tells us the trap is in place.
	cmd := exec.Command("sh", "-c", `trap "" TERM; echo ready; while :; do sleep 1; done`)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Skip(err)
	}
	if err := cmd.Start(); err != nil {
		t.Skip(err)
	}
	pid := cmd.Process.Pid
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	})
	buf := make([]byte, 16)
	if _, err := out.Read(buf); err != nil {
		t.Skip(err)
	}
	if err := os.WriteFile(PidFilePath(vmDir), []byte(strconv.Itoa(pid)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	oldTerm := stopTermWait
	stopTermWait = 300 * time.Millisecond
	t.Cleanup(func() { stopTermWait = oldTerm })

	started := time.Now()
	if err := StopVM(vmName, false); err != nil {
		t.Fatalf("StopVM: %v", err)
	}
	if took := time.Since(started); took > 10*time.Second {
		t.Fatalf("StopVM took %s: it should return as soon as the process is gone", took)
	}
	if _, err := os.Stat(PidFilePath(vmDir)); !os.IsNotExist(err) {
		t.Fatal("qemu.pid should be removed after the stop")
	}
}

func TestWaitProcessGoneWaitsForASlowEnd(t *testing.T) {
	cmd := exec.Command("sleep", "1")
	if err := cmd.Start(); err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { _, _ = cmd.Process.Wait() })
	if waitProcessGone(cmd.Process.Pid, 200*time.Millisecond) {
		t.Fatal("the process cannot be gone after 200 ms")
	}
	if !waitProcessGone(cmd.Process.Pid, 10*time.Second) {
		t.Fatal("the process ends after one second: a longer wait must see it")
	}
}

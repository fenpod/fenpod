package qemu

import (
	"fmt"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/qmp"
)

// ResetVM issues a hard reboot via QMP.
//
// While install handoff is armed (-action reboot=shutdown,shutdown=pause), a bare
// system_reset freezes the VM in runstate "shutdown" instead of resetting. This
// temporarily allows a real reset, re-arms or clears the install action, then cont.
func ResetVM(vmDir string) error {
	sock := CommandSocketPath(vmDir)
	setRes := qmp.Execute(sock, "set-action", map[string]any{"reboot": "reset"}, 10*time.Second)
	if !setRes.OK {
		// Some older QEMU builds reject set-action; under install pause-on-reboot a bare
		// system_reset freezes to runstate=shutdown — fail closed if that happens.
		WriteInstallBootLog(vmDir, "qmp: set-action reboot=reset before system_reset: "+setRes.Error)
	}
	res := qmp.Execute(sock, "system_reset", nil, 15*time.Second)
	if !res.OK {
		if res.Error != "" {
			return fmt.Errorf("qmp system_reset: %s", res.Error)
		}
		return fmt.Errorf("qmp system_reset failed")
	}
	// Under install reboot=shutdown, bare system_reset freezes to "shutdown". cont would
	// only unpause — not reset. Refuse that false success when set-action failed.
	if !setRes.OK {
		st, stErr := queryStatus(sock)
		if stErr != nil {
			return fmt.Errorf("qmp system_reset after set-action failed (%s); cannot verify runstate: %w", setRes.Error, stErr)
		}
		if st != "running" {
			return fmt.Errorf("qmp system_reset left runstate=%s after set-action failed (%s) — refuse cont without a real reset", st, setRes.Error)
		}
	}
	if err := restoreRebootActionAfterReset(vmDir, sock); err != nil {
		return fmt.Errorf("qmp system_reset issued but restore reboot action failed: %w", err)
	}
	if err := ensureRunning(sock); err != nil {
		if !setRes.OK {
			return fmt.Errorf("qmp system_reset froze after set-action failed (%s): %w", setRes.Error, err)
		}
		return fmt.Errorf("qmp system_reset issued but VM not running: %w", err)
	}
	return nil
}

func restoreRebootActionAfterReset(vmDir, sock string) error {
	if env.InstallHandoffEnabled() && !InstallBootHandedOff(vmDir) {
		return setQMPAction(sock, map[string]any{
			"reboot": "shutdown", "shutdown": "pause", "panic": "pause",
		})
	}
	return RestoreNormalRebootAction(vmDir)
}

// RestoreNormalRebootAction clears install pause-on-reboot/panic so later guest/host
// resets actually reboot. Safe after soft eject / ready handoff.
func RestoreNormalRebootAction(vmDir string) error {
	if vmDir == "" {
		return fmt.Errorf("vmDir required")
	}
	return setQMPAction(CommandSocketPath(vmDir), map[string]any{
		"reboot": "reset", "shutdown": "poweroff", "panic": "none",
	})
}

func setQMPAction(sock string, args map[string]any) error {
	res := qmp.Execute(sock, "set-action", args, 10*time.Second)
	if !res.OK {
		return fmt.Errorf("qmp set-action: %s", res.Error)
	}
	return nil
}

func ensureRunning(sock string) error {
	status, err := queryStatus(sock)
	if err != nil {
		return err
	}
	if status == "running" {
		return nil
	}
	cont := qmp.Execute(sock, "cont", nil, 10*time.Second)
	if !cont.OK {
		return fmt.Errorf("cont from %s: %s", status, cont.Error)
	}
	status, err = queryStatus(sock)
	if err != nil {
		return err
	}
	if status != "running" {
		return fmt.Errorf("still %s after cont", status)
	}
	return nil
}

func queryStatus(sock string) (string, error) {
	res := qmp.Execute(sock, "query-status", nil, 5*time.Second)
	if !res.OK {
		return "", fmt.Errorf("query-status: %s", res.Error)
	}
	m, _ := res.ReturnValue.(map[string]any)
	status, _ := m["status"].(string)
	return status, nil
}

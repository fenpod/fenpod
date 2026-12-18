package automate

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu"
)

const (
	postHandoffAttemptsMarker = ".fenpod-post-handoff-bootstrap-attempts"
	postHandoffLastMarker     = ".fenpod-post-handoff-bootstrap-last"
)

func warnPostHandoffBootstrap(vmDir string, logFn func(string, ...any), screenshot func(vmDir, label string, logFn func(string, ...any))) {
	if !env.PostHandoffBootstrapEnabled() || vmDir == "" {
		return
	}
	if !qemu.InstallBootHandedOff(vmDir) {
		return
	}
	st, err := os.Stat(qemu.InstallMediaEjectedMarkerPath(vmDir))
	if err != nil {
		st, err = os.Stat(qemu.InstallBootHandoffMarkerPath(vmDir))
	}
	if err != nil {
		return
	}
	if time.Since(st.ModTime()) < env.PostHandoffGrace() {
		return
	}
	attempts := readIntFile(vmDir, postHandoffAttemptsMarker)
	if attempts >= env.PostHandoffBootstrapMax() {
		return
	}
	if last := readFloatFile(vmDir, postHandoffLastMarker); last > 0 {
		if time.Since(time.Unix(int64(last), 0)) < env.PostHandoffBootstrapCooldown() {
			return
		}
	}
	attempts++
	_ = os.WriteFile(filepath.Join(vmDir, postHandoffAttemptsMarker), []byte(strconv.Itoa(attempts)+"\n"), 0o644)
	_ = os.WriteFile(filepath.Join(vmDir, postHandoffLastMarker), []byte(strconv.FormatFloat(float64(time.Now().Unix()), 'f', 3, 64)+"\n"), 0o644)
	qemu.WriteInstallBootLog(vmDir, "post-handoff: fenpod-agent still not ready after handoff grace")
	if logFn != nil {
		logFn("wait-guest: post-handoff: fenpod-agent still not ready after handoff grace (attempt %d/%d). Rebuild the provisioning ISO / recreate the VM if this persists",
			attempts, env.PostHandoffBootstrapMax())
	}
	if screenshot != nil {
		screenshot(vmDir, "post-handoff-"+strconv.Itoa(attempts), logFn)
	}
}

func readIntFile(vmDir, name string) int {
	raw, err := os.ReadFile(filepath.Join(vmDir, name))
	if err != nil {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || n < 0 {
		return 0
	}
	return n
}

func readFloatFile(vmDir, name string) float64 {
	raw, err := os.ReadFile(filepath.Join(vmDir, name))
	if err != nil {
		return 0
	}
	n, err := strconv.ParseFloat(strings.TrimSpace(string(raw)), 64)
	if err != nil {
		return 0
	}
	return n
}

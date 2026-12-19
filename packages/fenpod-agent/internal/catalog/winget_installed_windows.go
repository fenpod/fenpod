//go:build windows

package catalog

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// loadWingetInstalled asks winget once per run for everything it sees installed.
// Any failure leaves the list empty: each package is then asked about by itself.
func loadWingetInstalled(ctx context.Context, wingetExe string, state *RunState, log func(string)) {
	if state == nil || state.wingetInstalledAsked {
		return
	}
	state.wingetInstalledAsked = true
	out := filepath.Join(os.TempDir(), fmt.Sprintf("fenpod-winget-installed-%d.json", os.Getpid()))
	defer os.Remove(out)
	_ = os.Remove(out)
	listCtx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	// winget reports packages it cannot match to a source as warnings; the file
	// is written all the same, so the file decides, not the exit code.
	_ = exec.CommandContext(listCtx, wingetExe, "export", "--output", out,
		"--disable-interactivity", "--accept-source-agreements").Run()
	data, err := os.ReadFile(out)
	if err != nil {
		return
	}
	ids, err := parseWingetExport(data)
	if err != nil {
		log("winget: could not read the list of installed packages (" + err.Error() + "); asking per package")
		return
	}
	state.wingetInstalled = ids
}

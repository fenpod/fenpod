//go:build windows

package catalog

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/fsutil"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/installerlog"
)

func msiInstall(ctx context.Context, msiPath string, catalogArgs []string, log func(string), progress func(string, string), state *RunState) (StepResult, error) {
	if _, err := os.Stat(msiPath); err != nil {
		return StepResult{}, fmt.Errorf("MSI not found: %s", msiPath)
	}
	args := mergeArgs([]string{"/package", msiPath, "/quiet", "/norestart"}, catalogArgs)
	if withLog, err := installerlog.AppendMSILog(args, msiPath); err != nil {
		log("WARN: msi log: " + err.Error())
	} else {
		args = withLog
	}
	progress("running", "msiexec "+msiPath)
	log("msiexec.exe " + strings.Join(args, " "))
	code, err := runCmd(ctx, "msiexec.exe", args...)
	if !IsSuccess(code) {
		return StepResult{}, fmt.Errorf("msiexec exit %d for %s: %w", code, msiPath, err)
	}
	noteReboot(state, code)
	return StepResult{Status: "ok", ExitCode: code, RebootRequested: IsRebootRequested(code)}, nil
}

func exeInstall(ctx context.Context, exePath string, catalogArgs []string, log func(string), progress func(string, string), state *RunState) (StepResult, error) {
	if _, err := os.Stat(exePath); err != nil {
		return StepResult{}, fmt.Errorf("installer not found: %s", exePath)
	}
	if len(catalogArgs) == 0 {
		log("WARN: no silent_args in catalog for exe - vendor may show UI")
	}
	progress("running", "exe "+exePath)
	log("run " + installerCommandLine(exePath, catalogArgs))
	code, err := runInstaller(ctx, exePath, catalogArgs...)
	if !IsSuccess(code) {
		log(fmt.Sprintf("ERROR: installer exit %d for %s", code, filepath.Base(exePath)))
		return StepResult{}, fmt.Errorf("installer exit %d for %s: %w", code, exePath, err)
	}
	noteReboot(state, code)
	log(fmt.Sprintf("installer exit %d for %s", code, filepath.Base(exePath)))
	return StepResult{Status: "ok", ExitCode: code, RebootRequested: IsRebootRequested(code)}, nil
}

func zipInstall(ctx context.Context, zipPath, innerGlob, subdir string, catalogArgs []string, log func(string), progress func(string, string), state *RunState) (StepResult, error) {
	if _, err := os.Stat(zipPath); err != nil {
		return StepResult{}, fmt.Errorf("archive not found: %s", zipPath)
	}
	extractRoot := filepath.Join(os.TempDir(), "fenpod-zip-"+fmt.Sprintf("%d", time.Now().UnixNano()))
	if err := os.MkdirAll(extractRoot, 0o755); err != nil {
		return StepResult{}, err
	}
	log("Expand-Archive " + zipPath + " -> " + extractRoot)
	if err := fsutil.ExtractZip(zipPath, extractRoot); err != nil {
		return StepResult{}, err
	}
	searchRoot := extractRoot
	if subdir != "" {
		searchRoot = filepath.Join(extractRoot, subdir)
	}
	inner, err := findGlobFile(searchRoot, innerGlob)
	if err != nil {
		return StepResult{}, err
	}
	if strings.EqualFold(filepath.Ext(inner), ".msi") {
		return msiInstall(ctx, inner, catalogArgs, log, progress, state)
	}
	return exeInstall(ctx, inner, catalogArgs, log, progress, state)
}

func portableZipInstall(ctx context.Context, zipPath, installDir, launcherGlob, shimName string, stripSingleRoot bool, log func(string), progress func(string, string)) (StepResult, error) {
	if _, err := os.Stat(zipPath); err != nil {
		return StepResult{}, fmt.Errorf("archive not found: %s", zipPath)
	}
	if installDir == "" {
		installDir = `C:\ProgramData\fenpod\apps\portable`
	}
	tempRoot := filepath.Join(os.TempDir(), "fenpod-portable-"+fmt.Sprintf("%d", time.Now().UnixNano()))
	if err := os.MkdirAll(tempRoot, 0o755); err != nil {
		return StepResult{}, err
	}
	defer os.RemoveAll(tempRoot)
	progress("running", "portable_zip extract "+zipPath)
	log("Expand-Archive " + zipPath + " -> " + tempRoot)
	if err := fsutil.ExtractZip(zipPath, tempRoot); err != nil {
		return StepResult{}, err
	}
	source := tempRoot
	if stripSingleRoot {
		entries, err := os.ReadDir(tempRoot)
		if err == nil && len(entries) == 1 && entries[0].IsDir() {
			source = filepath.Join(tempRoot, entries[0].Name())
		}
	}
	if err := os.RemoveAll(installDir); err != nil && !os.IsNotExist(err) {
		return StepResult{}, err
	}
	if err := os.MkdirAll(filepath.Dir(installDir), 0o755); err != nil {
		return StepResult{}, err
	}
	if err := os.Rename(source, installDir); err != nil {
		return StepResult{}, err
	}
	if launcherGlob != "" && shimName != "" {
		launcher, err := findGlobFile(installDir, launcherGlob)
		if err == nil {
			binDir := `C:\ProgramData\fenpod\bin`
			_ = os.MkdirAll(binDir, 0o755)
			shimPath := filepath.Join(binDir, shimName+".cmd")
			body := "@echo off\r\n\"" + launcher + "\" %*\r\n"
			if err := os.WriteFile(shimPath, []byte(body), 0o644); err != nil {
				return StepResult{}, err
			}
			log("portable shim " + shimPath + " -> " + launcher)
		}
	}
	log("portable_zip installed -> " + installDir)
	return StepResult{Status: "ok", ExitCode: 0}, nil
}

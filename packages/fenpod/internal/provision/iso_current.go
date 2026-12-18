package provision

import (
	"os"
	"path/filepath"

	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
)

func payloadMaxMtime(payloadDir string) (float64, bool) {
	if payloadDir == "" {
		return 0, false
	}
	st, err := os.Stat(payloadDir)
	if err != nil || !st.IsDir() {
		return 0, false
	}
	var max float64
	found := false
	_ = filepath.Walk(payloadDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		found = true
		mt := float64(info.ModTime().Unix())
		if mt > max {
			max = mt
		}
		return nil
	})
	return max, found
}

func ProvisioningISOIsCurrent(isoPath, vmDir, harnessRoot, tokenVMDir string) bool {
	st, err := os.Stat(isoPath)
	if err != nil || st.IsDir() {
		return false
	}
	if vmDir == "" {
		vmDir = windowsVMDir(harnessRoot)
	}
	tokenDir := vmDir
	if tokenVMDir != "" {
		tokenDir = tokenVMDir
	}
	if tokenVMDir != "" && env.AgentToken() == "" {
		if _, err := os.Stat(filepath.Join(tokenDir, ".fenpod", "agent-token.txt")); err != nil {
			return false
		}
	}
	mtime := float64(st.ModTime().Unix())
	root := resolvedHarnessRoot(harnessRoot)
	agentPkg := filepath.Join(root, "packages", "fenpod-agent")
	deps := []string{
		filepath.Join(agentPkg, "internal", "setup", "setupcomplete_windows.go"),
		filepath.Join(agentPkg, "cmd", "fenpod-agent", "main.go"),
		filepath.Join(vmDir, "scripts", "provisioning", "Stage-FenpodProvisioning.ps1"),
		filepath.Join(vmDir, "scripts", "provisioning", "fenpod-stage.cmd"),
		filepath.Join(vmDir, "lib", "powershell", "Fenpod-SetupLog.ps1"),
		filepath.Join(vmDir, "diagnostics.manifest.json"),
		filepath.Join(tokenDir, ".fenpod", "agent-token.txt"),
	}
	for _, p := range deps {
		info, err := os.Stat(p)
		if err != nil || info.IsDir() {
			continue
		}
		if float64(info.ModTime().Unix()) > mtime {
			return false
		}
	}
	if pmax, ok := payloadMaxMtime(provisioningPayloadDir(vmDir)); ok && pmax > mtime {
		return false
	}
	return true
}

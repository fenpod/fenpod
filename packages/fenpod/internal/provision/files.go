package provision

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
	"github.com/fenpod/fenpod/packages/fenpod/internal/paths"
)

const (
	stageCMDName     = "fenpod-stage.cmd"
	stagePS1Name     = "Stage-FenpodProvisioning.ps1"
	enableRDPCMDName = "fenpod-enable-rdp.cmd"
)

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	info, err := os.Stat(src)
	if err == nil {
		_ = os.Chmod(dst, info.Mode())
	}
	return nil
}

func copyTree(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		return copyFile(path, target)
	})
}

func resolvedHarnessRoot(explicit string) string {
	if explicit != "" {
		return explicit
	}
	root, err := paths.ResolveHarnessRoot("")
	if err != nil {
		return ""
	}
	return root
}

func windowsVMDir(harnessRoot string) string {
	root := resolvedHarnessRoot(harnessRoot)
	if root == "" {
		return ""
	}
	return filepath.Join(root, paths.WindowsVMRelpath())
}

func WriteSpecializeStageScripts(targetDir, harnessVMDir string) error {
	src := filepath.Join(harnessVMDir, "scripts", "provisioning")
	if _, err := os.Stat(filepath.Join(src, stageCMDName)); err != nil {
		fallback := windowsVMDir("")
		src = filepath.Join(fallback, "scripts", "provisioning")
	}
	for _, name := range []string{stageCMDName, stagePS1Name, enableRDPCMDName} {
		hook := filepath.Join(src, name)
		if _, err := os.Stat(hook); err != nil {
			return fmt.Errorf("Missing specialize hook script: %s", hook)
		}
		if err := copyFile(hook, filepath.Join(targetDir, name)); err != nil {
			return err
		}
	}
	logHelper := filepath.Join(harnessVMDir, "lib", "powershell", "Fenpod-SetupLog.ps1")
	if _, err := os.Stat(logHelper); err != nil {
		logHelper = filepath.Join(windowsVMDir(""), "lib", "powershell", "Fenpod-SetupLog.ps1")
	}
	if _, err := os.Stat(logHelper); err == nil {
		dst := filepath.Join(targetDir, "lib", "powershell", "Fenpod-SetupLog.ps1")
		if err := copyFile(logHelper, dst); err != nil {
			return err
		}
	}
	meta := map[string]any{
		"marker":      env.ProvisioningMarker(),
		"dir_segment": env.ProvisioningDirSegment(),
	}
	raw, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(targetDir, "fenpod-provisioning.json"), append(raw, '\n'), 0o644)
}

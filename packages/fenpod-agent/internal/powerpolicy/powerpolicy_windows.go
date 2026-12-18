//go:build windows

package powerpolicy

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/windows/registry"
)

// KeepAwake turns off display blanking, sleep and hibernation timeouts when the
// machine is a Fenpod VM. It is safe to call on every agent start.
func KeepAwake(ctx context.Context) Result {
	manufacturer := systemManufacturer()
	if !IsFenpodVM(manufacturer) {
		return Result{Reason: fmt.Sprintf("not a Fenpod VM (system manufacturer %q)", manufacturer)}
	}
	res := Result{Applied: true}
	for _, s := range KeepAwakeSettings() {
		runCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		out, err := exec.CommandContext(runCtx, powercfgPath(), "/change", s.Name, strconv.Itoa(s.Minutes)).CombinedOutput()
		cancel()
		if err != nil {
			res.Errors = append(res.Errors, fmt.Sprintf("%s: %v %s", s.Name, err, strings.TrimSpace(string(out))))
		}
	}
	return res
}

func systemManufacturer() string {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DESCRIPTION\System\BIOS`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer key.Close()
	value, _, err := key.GetStringValue("SystemManufacturer")
	if err != nil {
		return ""
	}
	return value
}

func powercfgPath() string {
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	return filepath.Join(root, "System32", "powercfg.exe")
}

//go:build windows

package guestprovision

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/installlog"
)

const virtioGuestDirName = "fenpod-qemu-virtio-guest"

// InstallVirtioGuest installs pnputil driver trees and optional qemu-ga MSI from provisioning stick.
func InstallVirtioGuest(provisioningRoot, logPath string) error {
	log := func(msg string) {
		if logPath != "" {
			_ = installlog.Append(logPath, msg)
		}
	}
	log("fenpod-qemu-virtio-guest start")

	roots := resolveVirtioDriverRoots(provisioningRoot)
	if len(roots) == 0 {
		log("WARN: no virtio guest driver roots found")
		return nil
	}

	total := 0
	for _, root := range roots {
		total += installDriverTree(root, log)
	}
	log(fmt.Sprintf("pnputil trees attempted: %d", total))
	if installQemuGuestAgent(roots, log) {
		log("qemu-ga install ok")
	} else {
		log("qemu-ga MSI not found on stick (optional)")
	}
	log("fenpod-qemu-virtio-guest ok")
	return nil
}

func resolveVirtioDriverRoots(provisioningRoot string) []string {
	seen := map[string]bool{}
	out := []string{}
	collect := func(p string) {
		abs, err := filepath.Abs(p)
		if err != nil {
			abs = p
		}
		if fileExistsDir(abs) && !seen[abs] {
			seen[abs] = true
			out = append(out, abs)
		}
	}

	if provisioningRoot != "" {
		collect(filepath.Join(provisioningRoot, virtioGuestDirName))
	}
	for _, drive := range []string{"D:", "E:", "F:", "G:", "H:", "I:", "J:", "K:"} {
		root := drive + `\`
		if _, err := os.Stat(root); err != nil {
			continue
		}
		collect(filepath.Join(root, virtioGuestDirName))
		collect(filepath.Join(root, "viostor"))
	}
	return out
}

func installDriverTree(root string, log func(string)) int {
	installed := 0
	tops := []string{"viostor", "NetKVM", "Balloon", "pvpanic"}
	if envTruthy("FENPOD_QEMU_ENABLE_VIRTIO_GPU") {
		tops = append([]string{"viogpudo"}, tops...)
	}
	for _, top := range tops {
		dir := filepath.Join(root, top)
		if !fileExistsDir(dir) {
			continue
		}
		log("pnputil driver tree: " + dir)
		cmd := exec.Command("pnputil.exe", "/add-driver", filepath.Join(dir, "*.inf"), "/subdirs", "/install")
		out, err := cmd.CombinedOutput()
		if err != nil {
			code := exitCode(err)
			log(fmt.Sprintf("WARN: pnputil exit %d for %s: %s", code, dir, strings.TrimSpace(string(out))))
			continue
		}
		installed++
	}
	return installed
}

func installQemuGuestAgent(roots []string, log func(string)) bool {
	for _, root := range roots {
		gt := filepath.Join(root, "guest-tools")
		if !fileExistsDir(gt) {
			continue
		}
		entries, err := os.ReadDir(gt)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			name := strings.ToLower(e.Name())
			if !strings.HasPrefix(name, "qemu-ga") || !strings.HasSuffix(name, ".msi") {
				continue
			}
			msi := filepath.Join(gt, e.Name())
			log("Installing guest agent: " + msi)
			cmd := exec.Command("msiexec.exe", "/i", msi, "/qn", "/norestart")
			out, err := cmd.CombinedOutput()
			code := 0
			if err != nil {
				code = exitCode(err)
			}
			if code != 0 && code != 3010 {
				log(fmt.Sprintf("WARN: qemu-ga msi exit %d: %s", code, strings.TrimSpace(string(out))))
				continue
			}
			return true
		}
	}
	return false
}

func fileExistsDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func envTruthy(name string) bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv(name)))
	return v == "1" || v == "true" || v == "yes" || v == "on"
}

func exitCode(err error) int {
	if err == nil {
		return 0
	}
	if ee, ok := err.(*exec.ExitError); ok {
		return ee.ExitCode()
	}
	return 1
}

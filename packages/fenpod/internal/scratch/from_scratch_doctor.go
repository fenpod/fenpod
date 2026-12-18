package scratch

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
	"github.com/fenpod/fenpod/packages/fenpod/internal/provision"
)

// FromScratchDoctorOptions drives fenpod doctor --from-scratch extras.
type FromScratchDoctorOptions struct {
	Project *project.Project
	VMDir   string
}

// RunFromScratchDoctorChecks mirrors Python from_scratch_doctor.run_from_scratch_doctor_checks.
func RunFromScratchDoctorChecks(opts FromScratchDoctorOptions) map[string]any {
	fs := map[string]any{}
	var warnings []string
	vmDir := opts.VMDir
	if vmDir == "" {
		fs["warnings"] = []string{"vm_dir required for from-scratch doctor"}
		return fs
	}

	for _, pair := range []struct {
		label string
		path  string
	}{
		// Historical layout: windows-vm/.cache/fenpod beside the ISO tree.
		// For ~/.fenpod/qemu/<vm>, the path may not exist — walk to an ancestor.
		{"harness_cache", filepath.Join(filepath.Dir(vmDir), ".cache", "fenpod")},
		{"vm_dir", vmDir},
	} {
		checkPath := existingAncestorDir(pair.path)
		if checkPath == "" {
			warnings = append(warnings, fmt.Sprintf("disk check %s: no existing path near %s", pair.label, pair.path))
			continue
		}
		free, err := diskFreeBytes(checkPath)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("disk check %s: %v", pair.label, err))
			continue
		}
		freeGB := float64(free) / (1024 * 1024 * 1024)
		fs["disk_free_gb_"+pair.label] = round2(freeGB)
		if freeGB < 15 {
			warnings = append(warnings, fmt.Sprintf(
				"Low disk space for %s: %.1f GB free (recommend >= 15 GB)", pair.label, freeGB,
			))
		}
	}

	meta := filepath.Join(vmDir, "win11-arm64.iso.meta.json")
	if raw, err := os.ReadFile(meta); err == nil {
		var doc any
		if err := json.Unmarshal(raw, &doc); err != nil {
			warnings = append(warnings, "iso meta unreadable: "+err.Error())
		} else {
			fs["iso_meta"] = doc
		}
	} else {
		warnings = append(warnings, "No repack ISO meta — run create-vm or repack before from-scratch apply")
	}

	if agent, err := provision.ResolveFenpodAgentBinary(); err == nil && agent != "" {
		if sum, herr := fileSHA256(agent); herr == nil {
			fs["agent_binary"] = map[string]any{"path": agent, "sha256": sum}
		} else {
			fs["agent_binary"] = map[string]any{"path": agent}
			warnings = append(warnings, "agent sha256: "+herr.Error())
		}
	} else {
		warnings = append(warnings, "fenpod-agent binary not built — run packages/fenpod-agent/scripts/build.sh")
	}

	provName := env.ProvisioningISOFilename()
	prov := filepath.Join(vmDir, provName)
	exists := false
	if st, err := os.Stat(prov); err == nil && !st.IsDir() {
		exists = true
	}
	fs["provisioning_iso"] = map[string]any{"path": prov, "exists": exists}

	if opts.Project != nil {
		cp := filepath.Join(opts.Project.WorkspaceRoot, ".fenpod", "guest-apply-checkpoint.json")
		_, err := os.Stat(cp)
		fs["guest_checkpoint"] = map[string]any{"exists": err == nil, "path": cp}
		durable := DurableSkipPath(opts.Project)
		_, derr := os.Stat(durable)
		fs["guest_durable_ok"] = map[string]any{"exists": derr == nil, "path": durable}
	}

	if runtime.GOOS == "darwin" || runtime.GOOS == "linux" {
		sevenZ := ""
		for _, name := range []string{"7z", "7zz"} {
			if p, err := exec.LookPath(name); err == nil {
				sevenZ = p
				break
			}
		}
		fs["p7zip"] = map[string]any{"path": sevenZ, "found": sevenZ != "", "required": true}
		if sevenZ == "" {
			hint := "brew install p7zip"
			if runtime.GOOS == "linux" {
				hint = "install p7zip-full (Debian/Ubuntu) or p7zip (Fedora/Arch)"
			}
			warnings = append(warnings,
				"REQUIRED: 7z/7zz not on PATH — "+hint+" (Windows ISO extract fallback)",
			)
		}
	}

	if len(warnings) > 0 {
		fs["warnings"] = warnings
	}
	return fs
}

func existingAncestorDir(path string) string {
	cur := path
	for {
		if st, err := os.Stat(cur); err == nil && st.IsDir() {
			return cur
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return ""
		}
		cur = parent
	}
}

func round2(v float64) float64 {
	return float64(int(v*100+0.5)) / 100
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

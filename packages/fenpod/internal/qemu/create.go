package qemu

import (
	"fmt"
	"os"
	"path/filepath"
)

type CreateResult struct {
	VMDir   string
	Disk    string
	PidFile string
	Started bool
	Message string
}

// CreateAndLaunchVM creates qcow2 + launch-spec and starts install-boot QEMU.
// Never deletes a VM that already has launch-spec.json (no from-scratch wipe).
// Incomplete disk-without-spec may be cleared only when AllowRetryIncomplete is true.
func CreateAndLaunchVM(spec CreateVmSpec, allowRetryIncomplete bool) (CreateResult, error) {
	if err := ValidateCreateSpec(spec); err != nil {
		return CreateResult{}, err
	}
	vmDir, err := VMDir(spec.VMName)
	if err != nil {
		return CreateResult{}, err
	}
	disk := DiskPath(vmDir, spec.VMName)
	pidFile := PidFilePath(vmDir)
	specPath := LaunchSpecPath(vmDir)

	diskExists := false
	if st, err := os.Stat(disk); err == nil && !st.IsDir() {
		diskExists = true
	}
	specExists := false
	if st, err := os.Stat(specPath); err == nil && !st.IsDir() {
		specExists = true
	}

	if diskExists && specExists {
		return CreateResult{}, fmt.Errorf(
			"VM %q already exists at %s — refuse overwrite (no destroy). Use `fenpod automate --skip-create` or StartExistingVM",
			spec.VMName, vmDir,
		)
	}
	if diskExists && !specExists {
		if !allowRetryIncomplete {
			return CreateResult{}, fmt.Errorf(
				"incomplete VM %q (disk without launch-spec) at %s — pass --retry-incomplete to clear files and recreate, or remove the dir manually",
				spec.VMName, vmDir,
			)
		}
		if err := clearIncompleteVMDir(vmDir); err != nil {
			return CreateResult{}, err
		}
		diskExists = false
	}

	if !diskExists {
		if err := CreateQcow2Disk(disk, spec.diskGB()); err != nil {
			return CreateResult{}, err
		}
	}
	if err := WriteLaunchSpec(vmDir, spec); err != nil {
		return CreateResult{}, err
	}
	// Fresh guest generation so host durable-ok from a prior reincarnation cannot skip packages.
	if _, err := MintGuestGen(vmDir); err != nil {
		return CreateResult{}, fmt.Errorf("mint guest-gen: %w", err)
	}

	argv, err := BuildQEMUArgv(spec, disk, pidFile, nil)
	if err != nil {
		return CreateResult{VMDir: vmDir, Disk: disk, PidFile: pidFile}, err
	}
	if err := SpawnQEMU(argv, pidFile, 0); err != nil {
		return CreateResult{VMDir: vmDir, Disk: disk, PidFile: pidFile}, err
	}
	return CreateResult{
		VMDir:   vmDir,
		Disk:    disk,
		PidFile: pidFile,
		Started: true,
		Message: fmt.Sprintf("QEMU VM %s started (install boot); wait with fenpod automate --skip-create", spec.VMName),
	}, nil
}

func clearIncompleteVMDir(vmDir string) error {
	entries, err := os.ReadDir(vmDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if err := os.Remove(filepath.Join(vmDir, e.Name())); err != nil {
			return err
		}
	}
	return nil
}

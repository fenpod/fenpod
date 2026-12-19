package repack

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod/internal/paths"
)

var LookPath = exec.LookPath

var RunCommand = func(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		detail := strings.TrimSpace(string(out))
		if detail == "" {
			detail = err.Error()
		}
		return fmt.Errorf("%s failed: %s", name, detail)
	}
	return nil
}

func requireXorriso() (string, error) {
	path, err := LookPath("xorriso")
	if err != nil || path == "" {
		return "", fmt.Errorf(
			"xorriso not found on PATH (required for QEMU install ISO repack). " +
				"Install with: brew install xorriso (macOS) or sudo apt install xorriso (Debian/Ubuntu)",
		)
	}
	return path, nil
}

// XorrisoArgv builds the El Torito / EFI noprompt argv for an install stick.
func XorrisoArgv(isoRoot, outputISO, volumeID string) ([]string, error) {
	xorriso, err := requireXorriso()
	if err != nil {
		return nil, err
	}
	if !fileExists(filepath.Join(isoRoot, EFINopromptRel)) {
		return nil, fmt.Errorf(
			"Windows ISO missing %s — is this a UEFI Windows 11 install image?",
			EFINopromptRel,
		)
	}
	if volumeID == "" {
		volumeID = VolumeID()
	}
	cmd := []string{
		xorriso, "-as", "mkisofs",
		"-iso-level", "3",
		"-J", "-joliet-long", "-R",
		"-V", volumeID,
	}
	if fileExists(filepath.Join(isoRoot, EtfsbootRel)) {
		cmd = append(cmd,
			"-b", EtfsbootRel,
			"-no-emul-boot",
			"-boot-load-size", "8",
			"-boot-info-table",
		)
	}
	cmd = append(cmd,
		"-eltorito-alt-boot",
		"-e", EFINopromptRel,
		"-no-emul-boot",
		"-o", outputISO,
		isoRoot,
	)
	return cmd, nil
}

// BuildRepackedISO runs xorriso and checks minimum size.
func BuildRepackedISO(isoRoot, outputISO string) error {
	if err := paths.MkdirAll(filepath.Dir(outputISO), 0o755); err != nil {
		return err
	}
	_ = os.Remove(outputISO)
	argv, err := XorrisoArgv(isoRoot, outputISO, VolumeID())
	if err != nil {
		return err
	}
	if err := RunCommand(argv[0], argv[1:]...); err != nil {
		return fmt.Errorf("xorriso failed: %w", err)
	}
	st, err := os.Stat(outputISO)
	if err != nil || st.Size() < MinRepackedISOBytes {
		return fmt.Errorf("repack produced no usable ISO at %s", outputISO)
	}
	return nil
}

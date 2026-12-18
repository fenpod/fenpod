package repack

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
	"github.com/fenpod/fenpod/packages/fenpod/internal/unattend"
)

// VerifyRepackStagingTree fail-closes before xorriso.
func VerifyRepackStagingTree(isoRoot string) error {
	if err := EnsureNopromptEFIBootImage(isoRoot); err != nil {
		return err
	}
	unattended := filepath.Join(isoRoot, AutounattendRoot)
	st, err := os.Stat(unattended)
	if err != nil || st.Size() < 32 {
		return fmt.Errorf("repack staging missing %s at ISO root", AutounattendRoot)
	}
	raw, err := os.ReadFile(unattended)
	if err != nil {
		return err
	}
	if err := ValidateAutounattendXML(string(raw), unattended); err != nil {
		return err
	}
	if !fileExists(filepath.Join(isoRoot, EFINopromptRel)) {
		return fmt.Errorf("repack staging missing %s (UEFI noprompt boot image)", EFINopromptRel)
	}
	if !fileExists(filepath.Join(isoRoot, ViostorInfRel())) {
		return fmt.Errorf("repack staging missing %s — WinPE cannot see the virtio install disk", ViostorInfRel())
	}
	marker := filepath.Join(isoRoot, env.ProvisioningMarker())
	if fileExists(marker) && !fileExists(filepath.Join(isoRoot, "SetupComplete.cmd")) {
		return fmt.Errorf("repack staging has provisioning marker but missing SetupComplete.cmd at ISO root")
	}
	return AssertEmbeddedStageScript(isoRoot)
}

// VerifyMinimalRepackStagingTree fail-closes for attended-minimal ISOs.
func VerifyMinimalRepackStagingTree(isoRoot string) error {
	if err := EnsureNopromptEFIBootImage(isoRoot); err != nil {
		return err
	}
	unattended := filepath.Join(isoRoot, AutounattendRoot)
	st, err := os.Stat(unattended)
	if err != nil || st.Size() < 32 {
		return fmt.Errorf("attended repack missing %s (Win11 requirement bypasses)", AutounattendRoot)
	}
	raw, err := os.ReadFile(unattended)
	if err != nil {
		return err
	}
	if err := unattend.AssertAttendedBypassAutounattend(string(raw)); err != nil {
		return err
	}
	if !fileExists(filepath.Join(isoRoot, EFINopromptRel)) {
		return fmt.Errorf("repack staging missing %s (UEFI noprompt boot image)", EFINopromptRel)
	}
	if !fileExists(filepath.Join(isoRoot, ViostorInfRel())) {
		return fmt.Errorf("repack staging missing %s — WinPE cannot see the virtio install disk", ViostorInfRel())
	}
	guest := filepath.Join(isoRoot, VirtioGuestDirName, ViostorInfRel())
	if !fileExists(guest) {
		return fmt.Errorf("attended repack missing virtio guest tree at %s/", VirtioGuestDirName)
	}
	marker := filepath.Join(isoRoot, env.ProvisioningMarker())
	if fileExists(marker) && !fileExists(filepath.Join(isoRoot, "SetupComplete.cmd")) {
		return fmt.Errorf("attended repack has provisioning marker but missing SetupComplete.cmd")
	}
	return nil
}

// AssertEmbeddedStageScript rejects known-broken provisioning scripts.
func AssertEmbeddedStageScript(isoRoot string) error {
	marker := filepath.Join(isoRoot, env.ProvisioningMarker())
	if !fileExists(marker) {
		return nil
	}
	stage := filepath.Join(isoRoot, StagePs1Filename)
	stageCmd := filepath.Join(isoRoot, StageCmdFilename)
	if !fileExists(stage) || !fileExists(stageCmd) {
		return fmt.Errorf(
			"repack staging has provisioning marker but missing %s or %s at ISO root",
			StageCmdFilename, StagePs1Filename,
		)
	}
	text, err := os.ReadFile(stage)
	if err != nil {
		return err
	}
	s := string(text)
	if strings.Contains(s, "SetupComplete.cmd ->") {
		return fmt.Errorf(
			"%s on the install ISO still contains the broken '->' string (delete fenpod-*-install-*.iso cache and retry)",
			StagePs1Filename,
		)
	}
	if !strings.Contains(s, `("Installed SetupComplete.cmd at "`) {
		return fmt.Errorf("%s does not match the expected Fenpod staging script", StagePs1Filename)
	}
	return nil
}

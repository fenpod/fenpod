package repack

import (
	"fmt"
	"os"
	"path/filepath"
)

// Options configures EnsureRepackedInstallISO.
type Options struct {
	SourceISO           string
	AutounattendXML     string
	CacheDir            string
	VirtioISO           string
	DriverTree          string
	ProvisioningStaging string
	Force               bool
}

// Result is the outcome of a repack (cache hit or rebuild).
type Result struct {
	ISOPath     string   `json:"iso_path"`
	Fingerprint string   `json:"fingerprint"`
	Cached      bool     `json:"cached"`
	Removed     []string `json:"removed_superseded,omitempty"`
	Metadata    Metadata `json:"metadata"`
}

// EnsureRepackedInstallISO builds or reuses a fingerprint-cached Autounattend install ISO.
func EnsureRepackedInstallISO(opts Options) (*Result, error) {
	if opts.SourceISO == "" || !fileExists(opts.SourceISO) {
		return nil, fmt.Errorf("Windows ISO not found: %s", opts.SourceISO)
	}
	if IsRepackedInstallISOPath(opts.SourceISO) {
		return nil, fmt.Errorf(
			"source ISO must be the retail Windows ISO, not a repacked cache: %s",
			opts.SourceISO,
		)
	}
	if opts.AutounattendXML == "" || !fileExists(opts.AutounattendXML) {
		return nil, fmt.Errorf("Autounattend XML not found: %s", opts.AutounattendXML)
	}
	if opts.CacheDir == "" {
		return nil, fmt.Errorf("cache dir required")
	}
	if err := os.MkdirAll(opts.CacheDir, 0o755); err != nil {
		return nil, err
	}

	tree := opts.DriverTree
	if tree == "" {
		virtioPath := opts.VirtioISO
		if virtioPath == "" {
			var err error
			virtioPath, err = EnsureVirtioISO("", opts.CacheDir)
			if err != nil {
				return nil, err
			}
			if virtioPath == "" {
				return nil, fmt.Errorf(
					"virtio-win.iso is required for QEMU install repack " +
						"(pass --virtio-iso / --driver-tree, or enable FENPOD_QEMU_VIRTIO_WIN auto-download)",
				)
			}
		}
		guestTree := filepath.Join(opts.CacheDir, "virtio-win-driver-tree")
		var err error
		tree, err = EnsureDriverTreeFromVirtioISO(virtioPath, guestTree)
		if err != nil {
			return nil, err
		}
	}

	fp, err := Fingerprint(opts.SourceISO, opts.AutounattendXML, tree, opts.ProvisioningStaging)
	if err != nil {
		return nil, err
	}
	output := CachePath(opts.CacheDir, fp, false)
	srcAbs, _ := filepath.Abs(opts.SourceISO)
	xmlAbs, _ := filepath.Abs(opts.AutounattendXML)
	meta := Metadata{
		Fingerprint:          fp,
		SourceISO:            srcAbs,
		Autounattend:         xmlAbs,
		NopromptEFI:          EFINopromptRel,
		ProvisioningEmbedded: opts.ProvisioningStaging != "" && dirExists(opts.ProvisioningStaging),
	}

	if !opts.Force && metadataMatches(output, meta) {
		if st, err := os.Stat(output); err == nil && st.Size() > MinRepackedISOBytes {
			if err := verifyRepackedISOArchive(output); err == nil {
				return &Result{ISOPath: output, Fingerprint: fp, Cached: true, Metadata: meta}, nil
			}
			invalidateCache(output)
		}
	}

	if _, err := requireXorriso(); err != nil {
		return nil, err
	}

	removeStaleRepackDirs(opts.CacheDir, staleRepackAge)
	work, err := os.MkdirTemp(opts.CacheDir, "fenpod-iso-repack-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)

	isoRoot := filepath.Join(work, "iso")
	outISO := filepath.Join(work, "out.iso")

	if err := ExtractISOTree(opts.SourceISO, isoRoot); err != nil {
		return nil, err
	}
	MakeTreeWritable(isoRoot)
	if err := copyFile(opts.AutounattendXML, filepath.Join(isoRoot, AutounattendRoot)); err != nil {
		return nil, err
	}
	if opts.ProvisioningStaging != "" && dirExists(opts.ProvisioningStaging) {
		if err := CopyProvisioningStagingToISORoot(isoRoot, opts.ProvisioningStaging); err != nil {
			return nil, err
		}
	}
	if err := CopyDriverTree(tree, isoRoot); err != nil {
		return nil, err
	}
	guestInf := filepath.Join(isoRoot, VirtioGuestDirName, ViostorInfRel())
	if !fileExists(guestInf) {
		_ = CopyVirtioGuestTree(tree, isoRoot)
	}
	if err := VerifyRepackStagingTree(isoRoot); err != nil {
		return nil, err
	}
	if err := BuildRepackedISO(isoRoot, outISO); err != nil {
		return nil, err
	}
	if err := verifyRepackedISOArchive(outISO); err != nil {
		return nil, err
	}
	_ = os.Remove(output)
	if err := os.Rename(outISO, output); err != nil {
		// cross-device fallback
		if err2 := copyFile(outISO, output); err2 != nil {
			return nil, err
		}
		_ = os.Remove(outISO)
	}
	if err := writeMetadata(output, meta); err != nil {
		return nil, err
	}
	removed, _ := PruneSuperseded(output, false)
	return &Result{
		ISOPath: output, Fingerprint: fp, Cached: false, Removed: removed, Metadata: meta,
	}, nil
}

func dirExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

func verifyRepackedISOArchive(isoPath string) error {
	st, err := os.Stat(isoPath)
	if err != nil || st.Size() < MinRepackedISOBytes {
		return fmt.Errorf("repacked install ISO missing or too small: %s", isoPath)
	}
	bsdtar, err := LookPath("bsdtar")
	if err != nil {
		return nil
	}
	listing, err := captureStdout(bsdtar, "-tf", isoPath)
	if err != nil {
		return fmt.Errorf("could not verify repacked ISO %s: %w", filepath.Base(isoPath), err)
	}
	for _, rel := range []string{AutounattendRoot, filepath.ToSlash(ViostorInfRel())} {
		if !isoArchiveListsPath(listing, rel) {
			return fmt.Errorf("repacked ISO %s missing %s — rebuild required", filepath.Base(isoPath), rel)
		}
	}
	return nil
}

package hostcheck

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod/internal/hostdetect"
	"github.com/fenpod/fenpod/packages/fenpod/internal/imagedl"
	"github.com/fenpod/fenpod/packages/fenpod/internal/paths"
	"github.com/fenpod/fenpod/packages/fenpod/internal/provision"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu"
)

type Check struct {
	ID      string `json:"id"`
	OK      bool   `json:"ok"`
	Detail  string `json:"detail,omitempty"`
	Skipped bool   `json:"skipped,omitempty"`
}

type Report struct {
	OK             bool     `json:"ok"`
	Implementation string   `json:"implementation"`
	HarnessRoot    string   `json:"harness_root,omitempty"`
	HostOS         string   `json:"host_os"`
	HostArch       string   `json:"host_arch"`
	Checks         []Check  `json:"checks"`
	NextSteps      []string `json:"next_steps"`
	Errors         []string `json:"errors,omitempty"`
}

type Options struct {
	SkipQEMU        bool
	HarnessRoot     string
	LookPath        func(string) (string, error)
	QEMUVersionLine string // test inject; empty = probe qemu-system-* --version
	FirmwareExists  func(string) bool
	Strict          bool
}

const (
	qemuMinVersion       = "7.2"
	qemuMinVersionDarwin = "8.2"
)

func look(opts Options, name string) (string, error) {
	if opts.LookPath != nil {
		return opts.LookPath(name)
	}
	return exec.LookPath(name)
}

func envSkipQEMU() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("FENPOD_SKIP_QEMU_CHECK")))
	return v == "1" || v == "true" || v == "yes"
}

// Run performs offline host prerequisite checks (setup-host / doctor shared core).
func Run(opts Options) Report {
	rep := Report{
		Implementation: "go",
		HostOS:         runtime.GOOS,
		HostArch:       imagedl.HostArch(),
		OK:             true,
	}
	skipQEMU := opts.SkipQEMU || envSkipQEMU()

	root := opts.HarnessRoot
	if root == "" {
		if r, err := paths.ResolveHarnessRoot(""); err == nil {
			root = r
		}
	}
	rep.HarnessRoot = root

	add := func(c Check) {
		rep.Checks = append(rep.Checks, c)
		if !c.OK && !c.Skipped {
			rep.OK = false
			if c.Detail != "" {
				rep.Errors = append(rep.Errors, c.ID+": "+c.Detail)
			} else {
				rep.Errors = append(rep.Errors, c.ID+" failed")
			}
		}
	}

	if root == "" {
		add(Check{ID: "harness_root", OK: false, Detail: "could not locate harness (set FENPOD_HARNESS_ROOT)"})
	} else {
		add(Check{ID: "harness_root", OK: true, Detail: root})
		manifest := filepath.Join(root, paths.WindowsVMRelpath(), paths.ImageManifestJSONName)
		if st, err := os.Stat(manifest); err == nil && !st.IsDir() {
			add(Check{ID: "image_manifest", OK: true, Detail: manifest})
		} else {
			add(Check{ID: "image_manifest", OK: false, Detail: "missing " + manifest})
		}
		catalog := filepath.Join(root, paths.WindowsVMRelpath(), paths.CatalogJSONName)
		if st, err := os.Stat(catalog); err == nil && !st.IsDir() {
			add(Check{ID: "catalog", OK: true, Detail: catalog})
		} else {
			add(Check{ID: "catalog", OK: false, Detail: "missing " + catalog + " (run fenpod update if needed)"})
		}
	}

	if skipQEMU {
		add(Check{ID: "qemu", OK: true, Skipped: true, Detail: "skipped (--skip-qemu-check or FENPOD_SKIP_QEMU_CHECK)"})
	} else {
		aarch, e1 := look(opts, "qemu-system-aarch64")
		x86, e2 := look(opts, "qemu-system-x86_64")
		if e1 == nil || e2 == nil {
			detail := ""
			if e1 == nil {
				detail = aarch
			} else {
				detail = x86
			}
			ver := opts.QEMUVersionLine
			if ver == "" {
				ver = hostdetect.Detect("qemu", nil, "", hostdetect.Options{LookPath: opts.LookPath}).Version
			}
			min := qemuMinVersion
			if runtime.GOOS == "darwin" && runtime.GOARCH == "arm64" {
				min = qemuMinVersionDarwin
			}
			if ver != "" {
				detail = ver
			}
			if ver != "" && !hostdetect.MeetsMinVersion(min, ver) {
				add(Check{ID: "qemu", OK: false, Detail: fmt.Sprintf("%s — need QEMU %s+ (Darwin ARM HVF / Linux KVM install path)", detail, min)})
			} else {
				add(Check{ID: "qemu", OK: true, Detail: detail})
			}
		} else {
			add(Check{ID: "qemu", OK: false, Detail: "qemu-system-aarch64/x86_64 not on PATH (brew install qemu)"})
		}
		fwExists := opts.FirmwareExists
		if fwExists == nil {
			fwExists = func(p string) bool {
				st, err := os.Stat(p)
				return err == nil && !st.IsDir()
			}
		}
		if runtime.GOOS == "linux" && runtime.GOARCH == "amd64" {
			found4m := false
			for _, p := range qemu.LinuxAmd64FirmwareCandidates {
				if strings.Contains(p, "OVMF_CODE_4M.fd") && fwExists(p) {
					found4m = true
					add(Check{ID: "ovmf_4m", OK: true, Detail: p})
					break
				}
			}
			if !found4m {
				add(Check{ID: "ovmf_4m", OK: true, Detail: "warn: OVMF_CODE_4M.fd not found (Ubuntu 24.04+ dropped 2MiB OVMF; `sudo apt install ovmf`)"})
			}
		}
		if _, err := look(opts, "qemu-img"); err == nil {
			add(Check{ID: "qemu_img", OK: true, Detail: "qemu-img"})
		} else {
			add(Check{ID: "qemu_img", OK: false, Detail: "qemu-img not on PATH"})
		}
	}

	isoTool := ""
	for _, cand := range []string{"xorriso", "mkisofs", "genisoimage", "hdiutil"} {
		if p, err := look(opts, cand); err == nil {
			isoTool = p
			break
		}
	}
	if isoTool != "" {
		add(Check{ID: "iso_tool", OK: true, Detail: isoTool})
	} else {
		add(Check{ID: "iso_tool", OK: false, Detail: "need xorriso/mkisofs/hdiutil for provisioning ISO"})
	}

	// p7zip (7z/7zz) is required for from-scratch ISO extract reliability:
	// Darwin prefers hdiutil but headless often fails ("Device not configured");
	// Linux prefers bsdtar but UDF Windows ISOs often need 7z.
	if runtime.GOOS == "darwin" || runtime.GOOS == "linux" {
		sevenZ := ""
		for _, cand := range []string{"7z", "7zz"} {
			if p, err := look(opts, cand); err == nil {
				sevenZ = p
				break
			}
		}
		if sevenZ != "" {
			add(Check{ID: "p7zip", OK: true, Detail: sevenZ})
		} else {
			hint := "brew install p7zip"
			if runtime.GOOS == "linux" {
				hint = "install p7zip-full (Debian/Ubuntu) or p7zip (Fedora/Arch)"
			}
			add(Check{ID: "p7zip", OK: false, Detail: "7z/7zz not on PATH — " + hint + " (required for Windows ISO extract fallback)"})
		}
	}

	if bin, err := provision.ResolveFenpodAgentBinary(); err == nil {
		add(Check{ID: "fenpod_agent", OK: true, Detail: bin})
	} else if opts.Strict {
		add(Check{ID: "fenpod_agent", OK: false, Detail: err.Error()})
	} else {
		add(Check{ID: "fenpod_agent", OK: true, Detail: "warn: " + err.Error()})
	}

	if listing, err := imagedl.ListManifestImages(""); err == nil {
		rec := 0
		for _, img := range listing.Images {
			if img.RecommendedOnHost != nil && *img.RecommendedOnHost {
				rec++
			}
		}
		add(Check{ID: "manifest_images", OK: true, Detail: fmt.Sprintf("%d images (%d recommended on %s)", len(listing.Images), rec, rep.HostArch)})
	}

	rep.NextSteps = []string{
		"fenpod image list",
		"fenpod image resolve <id>   # then download if URL is direct",
		"fenpod create-vm --windows-iso <repacked.iso> --install-iso-repacked",
		"fenpod automate --skip-create   # boot existing VM",
		"On Sentinel (bot protection): fenpod image download <id> --manual, or fenpod image local use for an ISO you downloaded",
	}
	if runtime.GOOS == "darwin" {
		rep.NextSteps = append([]string{
			"fenpod setup-host --install   # brew install missing qemu/xorriso/p7zip",
			"fenpod host install qemu --dry-run",
		}, rep.NextSteps...)
	}
	return rep
}

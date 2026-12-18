package imagedl

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// VerifyReport is the machine-readable result of image verify.
type VerifyReport struct {
	OK             bool   `json:"ok"`
	Implementation string `json:"implementation"`
	ImageID        string `json:"image_id,omitempty"`
	Path           string `json:"path"`
	SizeBytes      int64  `json:"size_bytes,omitempty"`
	BuildMajor     int    `json:"build_major,omitempty"`
	SHA256OK       bool   `json:"sha256_ok"`
	SHA256Expected string `json:"sha256_expected,omitempty"`
	SHA256Actual   string `json:"sha256_actual,omitempty"`
	Message        string `json:"message,omitempty"`
}

// VerifyLocalISO checks size/build/optional SHA-256 against the manifest entry.
func VerifyLocalISO(imageID, isoPath, manifestPath string) (VerifyReport, error) {
	rep := VerifyReport{Implementation: "go", ImageID: imageID}
	if isoPath == "" {
		if p, err := ResolveSelectedLocalISO(imageID); err == nil {
			isoPath = p
		} else {
			r, err2 := ResolveImage(imageID, manifestPath)
			if err2 == nil && r.LocalPath != "" {
				isoPath = r.LocalPath
			}
		}
	}
	if isoPath == "" {
		return rep, fmt.Errorf("no local ISO found — pass --iso or add one under iso-drop/")
	}
	abs, err := filepath.Abs(isoPath)
	if err != nil {
		return rep, err
	}
	st, err := os.Stat(abs)
	if err != nil || st.IsDir() {
		return rep, fmt.Errorf("ISO not found: %s", abs)
	}
	rep.Path = abs
	rep.SizeBytes = st.Size()
	if n, ok := ParseWindowsISOBuildMajor(filepath.Base(abs)); ok {
		rep.BuildMajor = n
	}

	entry, err := LoadManifestEntry(manifestPath, imageID)
	if err != nil {
		return rep, err
	}
	img := parseImage(entry, HostArch())
	expect := strings.TrimSpace(img.SHA256)
	rep.SHA256Expected = expect
	if expect != "" && img.VerifySHA256 {
		got, err := FileSHA256(abs)
		if err != nil {
			return rep, err
		}
		rep.SHA256Actual = got
		if got != strings.ToLower(expect) {
			rep.OK = false
			rep.Message = fmt.Sprintf("sha256 mismatch: got %s want %s", got, expect)
			return rep, fmt.Errorf("%s", rep.Message)
		}
		rep.SHA256OK = true
	} else if expect == "" {
		rep.Message = "sha256 not pinned in manifest — size/build only"
	} else {
		rep.Message = "verify_sha256 disabled in manifest"
	}
	if img.ContentLengthBytes > 0 && st.Size() != img.ContentLengthBytes {
		rep.Message = strings.TrimSpace(rep.Message + fmt.Sprintf(
			" size note: file=%d manifest=%d", st.Size(), img.ContentLengthBytes,
		))
	}
	rep.OK = true
	if rep.Message == "" {
		rep.Message = "ISO verified"
	}
	return rep, nil
}

package unattend

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
)

const DefaultImageIndex = 3

var (
	lineIndexRE = regexp.MustCompile(`(?i)^\s*(\d+)\s*[-–:.\)]\s*(.+?)\s*$`)
	indexKeyRE  = regexp.MustCompile(`(?i)^\s*(?:Image\s+)?Index:\s*(\d+)\s*$`)
	nameKeyRE   = regexp.MustCompile(`(?i)^\s*(?:Image\s+)?Name:\s*(.+?)\s*$`)
	winClientRE = regexp.MustCompile(`(?i)windows\s*(10|11)\b`)
	homeRE      = regexp.MustCompile(`(?i)\bhome\b`)
	proRE       = regexp.MustCompile(`(?i)\bpro\b|professionnel|professional\b`)
	proWordRE   = regexp.MustCompile(`(?i)\bpro\b`)
	homeSLRE    = regexp.MustCompile(`(?i)home single language\b`)
	proFRRE     = regexp.MustCompile(`(?i)professionnel\b`)
	homeFRRE    = regexp.MustCompile(`(?i)\bhome\b|maison\b`)
	profRE      = regexp.MustCompile(`(?i)\bprofessional\b`)
)

// EditionRow is one WIM image index + display name.
type EditionRow struct {
	Index int    `json:"index"`
	Name  string `json:"name"`
}

// ResolveIndexResult is the outcome of image resolve-index.
type ResolveIndexResult struct {
	OK             bool         `json:"ok"`
	Implementation string       `json:"implementation"`
	ISO            string       `json:"iso"`
	WimPath        string       `json:"wim_path,omitempty"`
	Index          int          `json:"index"`
	Editions       []EditionRow `json:"editions,omitempty"`
	Source         string       `json:"source"` // wimlib|env|fallback
	Message        string       `json:"message,omitempty"`
}

// LookPathFn / RunCmdFn are injectable for tests.
var (
	LookPathFn = exec.LookPath
	RunCmdFn   = func(name string, args ...string) (string, error) {
		cmd := exec.Command(name, args...)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
)

// ParseIndexedLines parses simple "N - Name" listing lines.
func ParseIndexedLines(text string) []EditionRow {
	var rows []EditionRow
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		m := lineIndexRE.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		n, err := strconv.Atoi(m[1])
		if err != nil {
			continue
		}
		rows = append(rows, EditionRow{Index: n, Name: strings.TrimSpace(m[2])})
	}
	return rows
}

// ParseWimlibInfoText parses wimlib-imagex / wiminfo stdout into edition rows.
func ParseWimlibInfoText(text string) []EditionRow {
	var rows []EditionRow
	var cur *EditionRow
	flush := func() {
		if cur != nil && cur.Index > 0 {
			if cur.Name == "" {
				cur.Name = fmt.Sprintf("WIM index %d", cur.Index)
			}
			rows = append(rows, *cur)
		}
		cur = nil
	}
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if m := indexKeyRE.FindStringSubmatch(line); m != nil {
			flush()
			n, _ := strconv.Atoi(m[1])
			cur = &EditionRow{Index: n}
			continue
		}
		if cur == nil {
			continue
		}
		if m := nameKeyRE.FindStringSubmatch(line); m != nil {
			cur.Name = strings.TrimSpace(m[1])
		}
	}
	flush()
	return rows
}

func IsWindowsClientProEdition(name string) bool {
	low := strings.ToLower(name)
	if !winClientRE.MatchString(low) {
		return false
	}
	if homeRE.MatchString(low) && !proRE.MatchString(low) {
		return false
	}
	if homeSLRE.MatchString(low) && !strings.Contains(low, "pro") {
		return false
	}
	if proWordRE.MatchString(low) {
		return true
	}
	if proFRRE.MatchString(low) && !homeFRRE.MatchString(low) {
		return true
	}
	if profRE.MatchString(low) && strings.Contains(low, "windows") {
		return true
	}
	return false
}

func IsServerStandardEdition(name string) bool {
	low := strings.ToLower(name)
	if !strings.Contains(low, "windows server") {
		return false
	}
	if strings.Contains(low, "standard") && !strings.Contains(low, "datacenter") {
		return true
	}
	return strings.Contains(low, "standard")
}

func IsServerDatacenterOnly(name string) bool {
	low := strings.ToLower(name)
	return strings.Contains(low, "windows server") &&
		strings.Contains(low, "datacenter") &&
		!strings.Contains(low, "standard")
}

// ChooseIndex picks Pro / Server Standard when possible; else DefaultImageIndex.
func ChooseIndex(rows []EditionRow) int {
	if len(rows) == 0 {
		return 0
	}
	for _, r := range rows {
		if IsWindowsClientProEdition(r.Name) {
			return r.Index
		}
	}
	for _, r := range rows {
		if IsServerStandardEdition(r.Name) {
			return r.Index
		}
	}
	for _, r := range rows {
		low := strings.ToLower(r.Name)
		if strings.Contains(low, "windows server") && !IsServerDatacenterOnly(r.Name) {
			return r.Index
		}
	}
	for _, r := range rows {
		if strings.Contains(strings.ToLower(r.Name), "windows server") {
			return r.Index
		}
	}
	return DefaultImageIndex
}

func findWimlib() string {
	for _, name := range []string{"wimlib-imagex", "wiminfo"} {
		if p, err := LookPathFn(name); err == nil {
			return p
		}
	}
	return ""
}

func findInstallWimNear(iso string) string {
	// Extracted layout: <tree>/sources/install.wim next to or under iso path.
	cands := []string{
		filepath.Join(filepath.Dir(iso), "sources", "install.wim"),
		filepath.Join(filepath.Dir(iso), "sources", "install.esd"),
		filepath.Join(filepath.Dir(iso), "SOURCES", "install.wim"),
	}
	// If iso itself is a directory (extracted tree).
	st, err := os.Stat(iso)
	if err == nil && st.IsDir() {
		cands = append([]string{
			filepath.Join(iso, "sources", "install.wim"),
			filepath.Join(iso, "sources", "install.esd"),
		}, cands...)
	}
	for _, p := range cands {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

func probeWimlibRows(wimPath string) []EditionRow {
	tool := findWimlib()
	if tool == "" || wimPath == "" {
		return nil
	}
	out, err := RunCmdFn(tool, "info", wimPath)
	if err != nil {
		// wiminfo may not take "info" subcommand
		base := filepath.Base(tool)
		if base == "wiminfo" {
			out, err = RunCmdFn(tool, wimPath)
		}
		if err != nil {
			return nil
		}
	}
	return ParseWimlibInfoText(out)
}

// extractInstallWimFromISO pulls sources/install.wim into destDir when 7z/bsdtar can read the ISO.
func extractInstallWimFromISO(iso, destDir string) (string, error) {
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return "", err
	}
	dest := filepath.Join(destDir, "install.wim")
	if st, err := os.Stat(dest); err == nil && !st.IsDir() && st.Size() > 0 {
		return dest, nil
	}
	// Prefer 7z for single-file extract from ISO.
	if z, err := LookPathFn("7z"); err == nil {
		_, err := RunCmdFn(z, "e", "-y", "-o"+destDir, iso, "sources/install.wim")
		if err == nil {
			if st, e := os.Stat(dest); e == nil && !st.IsDir() {
				return dest, nil
			}
			// case variants
			for _, name := range []string{"install.wim", "INSTALL.WIM", "install.esd"} {
				p := filepath.Join(destDir, name)
				if st, e := os.Stat(p); e == nil && !st.IsDir() {
					return p, nil
				}
			}
		}
	}
	if bt, err := LookPathFn("bsdtar"); err == nil {
		_, err := RunCmdFn(bt, "-xf", iso, "-C", destDir, "sources/install.wim")
		if err == nil {
			p := filepath.Join(destDir, "sources", "install.wim")
			if st, e := os.Stat(p); e == nil && !st.IsDir() {
				return p, nil
			}
			if st, e := os.Stat(dest); e == nil && !st.IsDir() {
				return dest, nil
			}
		}
	}
	return "", fmt.Errorf("could not extract sources/install.wim from ISO (need 7z or bsdtar + wimlib)")
}

func envImageIndex() (int, bool) {
	raw := strings.TrimSpace(os.Getenv("WINDOWS_IMAGE_INDEX"))
	if raw == "" {
		return 0, false
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

// ResolveImageIndex picks the Autounattend image index for an ISO or extracted tree.
func ResolveImageIndex(iso string) (ResolveIndexResult, error) {
	res := ResolveIndexResult{Implementation: "go", OK: true}
	if strings.TrimSpace(iso) == "" {
		return res, fmt.Errorf("ISO path required")
	}
	abs, err := filepath.Abs(iso)
	if err != nil {
		return res, err
	}
	res.ISO = abs

	if n, ok := envImageIndex(); ok {
		res.Index = n
		res.Source = "env"
		res.Message = "WINDOWS_IMAGE_INDEX override"
		return res, nil
	}
	if env.Truthy("SKIP_UNATTENDED_IMAGE_DETECT") {
		res.Index = DefaultImageIndex
		res.Source = "skip"
		res.Message = "FENPOD_SKIP_UNATTENDED_IMAGE_DETECT — using fallback index without ISO edition detect"
		return res, nil
	}

	wim := findInstallWimNear(abs)
	if wim == "" && strings.EqualFold(filepath.Ext(abs), ".iso") {
		tmp := filepath.Join(wimScratchBase(), fmt.Sprintf("fenpod-wim-%d", time.Now().UnixNano()))
		extracted, err := extractInstallWimFromISO(abs, tmp)
		if err == nil {
			wim = extracted
			defer os.RemoveAll(tmp)
		}
	}
	res.WimPath = wim
	rows := probeWimlibRows(wim)
	res.Editions = rows
	if idx := ChooseIndex(rows); idx > 0 && len(rows) > 0 {
		res.Index = idx
		res.Source = "wimlib"
		res.Message = fmt.Sprintf("chose index %d from %d edition(s)", idx, len(rows))
		return res, nil
	}

	res.Index = DefaultImageIndex
	res.Source = "fallback"
	res.Message = fmt.Sprintf(
		"could not read editions from install.wim (mount/extract ISO or install wimlib); "+
			"using fallback image index %d — set WINDOWS_IMAGE_INDEX to override",
		DefaultImageIndex,
	)
	return res, nil
}

// wimScratchBase is where install.wim is extracted (several GB) to read its editions.
// It avoids os.TempDir(): on many Linux systems /tmp is a small RAM-backed tmpfs and
// the extraction fills it. Order: FENPOD_SCRATCH_DIR, the user cache dir, os.TempDir().
func wimScratchBase() string {
	if d := strings.TrimSpace(os.Getenv("FENPOD_SCRATCH_DIR")); d != "" {
		return d
	}
	if c, err := os.UserCacheDir(); err == nil && c != "" {
		d := filepath.Join(c, "fenpod", "scratch")
		if err := os.MkdirAll(d, 0o755); err == nil {
			return d
		}
	}
	return os.TempDir()
}

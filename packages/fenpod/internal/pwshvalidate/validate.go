// Package pwshvalidate checks repo guest scripts (.ps1/.cmd): UTF-8 without BOM,
// ASCII-only, and a pwsh language-parser check for .ps1 (scripts are never executed).
package pwshvalidate

import (
	"bytes"
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

//go:embed Parse-CheckFile.ps1
var parseHelper []byte

// Issue is one validation failure.
type Issue struct {
	Path   string
	Kind   string // ascii, bom, parse, missing, pwsh
	Detail string
}

var skipDirs = map[string]bool{".venv": true, "node_modules": true, ".git": true, "__pycache__": true, "cache": true}

// Roots are the guest-script trees validated by --all.
func Roots(repoRoot string) []string {
	return []string{
		filepath.Join(repoRoot, "packages", "windows-vm"),
		filepath.Join(repoRoot, "packages", "sumex-ref-env"),
		filepath.Join(repoRoot, "projects"),
	}
}

func isShellArtifact(name string) bool {
	low := strings.ToLower(name)
	return strings.HasSuffix(low, ".ps1") || strings.HasSuffix(low, ".cmd")
}

// RepoArtifacts lists every .ps1/.cmd under Roots (sorted, deduplicated).
func RepoArtifacts(repoRoot string) ([]string, error) {
	seen := map[string]bool{}
	for _, root := range Roots(repoRoot) {
		if st, err := os.Stat(root); err != nil || !st.IsDir() {
			continue
		}
		err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if skipDirs[d.Name()] {
					return filepath.SkipDir
				}
				return nil
			}
			if isShellArtifact(d.Name()) {
				abs, _ := filepath.Abs(p)
				seen[abs] = true
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	out := make([]string, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	sort.Strings(out)
	return out, nil
}

// GitPaths lists changed .ps1/.cmd files (staged, or vs against).
func GitPaths(repoRoot string, staged bool, against string) []string {
	args := []string{"-C", repoRoot, "diff", "--name-only", "--diff-filter=ACMR"}
	if staged {
		args = append(args, "--cached")
	} else {
		args = append(args, against)
	}
	out, err := exec.Command("git", args...).Output()
	if err != nil {
		return nil
	}
	var paths []string
	for _, line := range strings.Split(string(out), "\n") {
		rel := strings.TrimSpace(line)
		if rel != "" && isShellArtifact(rel) {
			paths = append(paths, filepath.Join(repoRoot, rel))
		}
	}
	return paths
}

// ASCIIIssues reports a BOM, invalid UTF-8, or non-ASCII characters.
func ASCIIIssues(path string, raw []byte) []Issue {
	var issues []Issue
	if bytes.HasPrefix(raw, []byte{0xEF, 0xBB, 0xBF}) {
		issues = append(issues, Issue{path, "bom", "UTF-8 BOM present — save as UTF-8 without BOM"})
		raw = raw[3:]
	}
	if !utf8.Valid(raw) {
		return append(issues, Issue{path, "ascii", "file is not valid UTF-8"})
	}
	bad := map[rune]bool{}
	for _, r := range string(raw) {
		if r > 127 {
			bad[r] = true
		}
	}
	if len(bad) > 0 {
		chars := make([]string, 0, len(bad))
		for r := range bad {
			chars = append(chars, fmt.Sprintf("'%c'", r))
		}
		sort.Strings(chars)
		issues = append(issues, Issue{path, "ascii", fmt.Sprintf("non-ASCII characters [%s] — use '-' not em dashes/arrows", strings.Join(chars, ", "))})
	}
	return issues
}

var parseLineRE = regexp.MustCompile(`^\d+:\d+:`)

// Validator holds the pwsh executable and parse helper for one run.
type Validator struct {
	Pwsh         string // empty: parse checks skipped (or reported when RequireParse)
	RequireParse bool
	helperPath   string
}

// New finds pwsh on PATH. RequireParse is true in CI or with FENPOD_REQUIRE_PWSH.
func New() *Validator {
	v := &Validator{RequireParse: RequirePwsh()}
	if p, err := exec.LookPath("pwsh"); err == nil {
		v.Pwsh = p
	}
	return v
}

// RequirePwsh mirrors the Python rule: CI=1/true/yes or FENPOD_REQUIRE_PWSH set.
func RequirePwsh() bool {
	switch strings.ToLower(os.Getenv("CI")) {
	case "1", "true", "yes":
		return true
	}
	return os.Getenv("FENPOD_REQUIRE_PWSH") != ""
}

// Close removes the temporary parse helper.
func (v *Validator) Close() {
	if v.helperPath != "" {
		_ = os.RemoveAll(filepath.Dir(v.helperPath))
	}
}

func (v *Validator) helper() (string, error) {
	if v.helperPath != "" {
		return v.helperPath, nil
	}
	dir, err := os.MkdirTemp("", "fenpod-pwsh-parse-")
	if err != nil {
		return "", err
	}
	p := filepath.Join(dir, "Parse-CheckFile.ps1")
	if err := os.WriteFile(p, parseHelper, 0o600); err != nil {
		return "", err
	}
	v.helperPath = p
	return p, nil
}

// ParseErrors runs the pwsh language parser on path (never executes it).
func (v *Validator) ParseErrors(path string) ([]string, error) {
	h, err := v.helper()
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(v.Pwsh, "-NoProfile", "-File", h, path)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	runErr := cmd.Run()
	if runErr == nil {
		return nil, nil
	}
	var lines []string
	for _, ln := range strings.Split(stdout.String(), "\n") {
		if ln = strings.TrimSpace(ln); ln != "" && parseLineRE.MatchString(ln) {
			lines = append(lines, ln)
		}
	}
	if len(lines) > 0 {
		return lines, nil
	}
	if detail := strings.TrimSpace(stderr.String() + stdout.String()); detail != "" {
		return []string{strings.SplitN(detail, "\n", 2)[0]}, nil
	}
	return []string{"pwsh parse check failed with no output"}, nil
}

// File validates one file: ASCII first, then a parse check for .ps1.
func (v *Validator) File(path string) []Issue {
	raw, err := os.ReadFile(path)
	if err != nil {
		return []Issue{{path, "missing", "file not found"}}
	}
	if issues := ASCIIIssues(path, raw); len(issues) > 0 {
		return issues
	}
	if !strings.EqualFold(filepath.Ext(path), ".ps1") {
		return nil
	}
	if v.Pwsh == "" {
		if v.RequireParse {
			return []Issue{{path, "pwsh", "pwsh not on PATH — install PowerShell 7+ to parse-check"}}
		}
		return nil
	}
	lines, err := v.ParseErrors(path)
	if err != nil {
		return []Issue{{path, "parse", err.Error()}}
	}
	var issues []Issue
	for _, ln := range lines {
		issues = append(issues, Issue{path, "parse", ln})
	}
	return issues
}

// Files validates a deduplicated, sorted set of paths.
func (v *Validator) Files(paths []string) []Issue {
	set := map[string]bool{}
	for _, p := range paths {
		if abs, err := filepath.Abs(p); err == nil {
			set[abs] = true
		}
	}
	sorted := make([]string, 0, len(set))
	for p := range set {
		sorted = append(sorted, p)
	}
	sort.Strings(sorted)
	var issues []Issue
	for _, p := range sorted {
		issues = append(issues, v.File(p)...)
	}
	return issues
}

// Format renders issues as "FAIL <path> [kind] detail" lines, paths relative to repoRoot.
func Format(issues []Issue, repoRoot string) string {
	lines := make([]string, 0, len(issues))
	for _, it := range issues {
		display := it.Path
		if rel, err := filepath.Rel(repoRoot, it.Path); err == nil && !strings.HasPrefix(rel, "..") {
			display = rel
		}
		lines = append(lines, fmt.Sprintf("FAIL %s [%s] %s", display, it.Kind, it.Detail))
	}
	return strings.Join(lines, "\n")
}

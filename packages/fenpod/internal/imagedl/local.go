package imagedl

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/paths"
)

type LocalISO struct {
	Path     string    `json:"path"`
	Name     string    `json:"name"`
	Size     int64     `json:"size"`
	ModTime  time.Time `json:"mod_time"`
	Repacked bool      `json:"repacked"`
}

type ListResult struct {
	OK             bool       `json:"ok"`
	Implementation string     `json:"implementation"`
	Roots          []string   `json:"roots"`
	ISOs           []LocalISO `json:"isos"`
	Message        string     `json:"message,omitempty"`
}

// ListLocalISOs scans common Fenpod cache dirs for *.iso (download scaffold; no network).
func ListLocalISOs(extraRoots ...string) ListResult {
	var roots []string
	if home, err := os.UserHomeDir(); err == nil {
		roots = append(roots, filepath.Join(home, ".fenpod", "cache"))
		roots = append(roots, filepath.Join(home, ".fenpod", "qemu"))
	}
	if hr, err := paths.ResolveHarnessRoot(""); err == nil {
		roots = append(roots, filepath.Join(hr, paths.WindowsVMRelpath(), "cache"))
		roots = append(roots, filepath.Join(hr, paths.WindowsVMRelpath(), "iso-drop"))
	}
	for _, r := range extraRoots {
		if strings.TrimSpace(r) != "" {
			roots = append(roots, r)
		}
	}
	seen := map[string]bool{}
	var isos []LocalISO
	for _, root := range roots {
		// A release install links these folders to a place that survives
		// upgrades; WalkDir does not descend into a root that is a link.
		if resolved, err := filepath.EvalSymlinks(root); err == nil {
			root = resolved
		}
		_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil || d == nil || d.IsDir() {
				return nil
			}
			if !strings.EqualFold(filepath.Ext(path), ".iso") {
				return nil
			}
			abs, _ := filepath.Abs(path)
			if seen[abs] {
				return nil
			}
			seen[abs] = true
			info, err := d.Info()
			if err != nil {
				return nil
			}
			name := filepath.Base(path)
			repacked := strings.Contains(strings.ToLower(name), "repack") ||
				strings.HasPrefix(strings.ToLower(name), "fenpod-arm64-install") ||
				strings.HasPrefix(strings.ToLower(name), "fenpod-amd64-install")
			isos = append(isos, LocalISO{
				Path: abs, Name: name, Size: info.Size(), ModTime: info.ModTime(), Repacked: repacked,
			})
			return nil
		})
	}
	sort.Slice(isos, func(i, j int) bool {
		return isos[i].ModTime.After(isos[j].ModTime)
	})
	msg := "local ISO scan only — pair with `fenpod image list` / `image resolve <id>` for manifest-driven paths"
	return ListResult{
		OK: true, Implementation: "go", Roots: roots, ISOs: isos, Message: msg,
	}
}

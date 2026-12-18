package imagedl

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// isoMatchesArch reports whether an ISO filename advertises goarch.
func isoMatchesArch(name, goarch string) bool {
	n := strings.ToLower(name)
	if goarch == "arm64" {
		return strings.Contains(n, "arm64") || strings.Contains(n, "a64")
	}
	return strings.Contains(n, "x64") || strings.Contains(n, "amd64")
}

// PickISODropISO returns the best *.iso directly under dir for goarch: filenames that
// name the architecture first, then the newest. Errors when dir has no ISO.
func PickISODropISO(dir, goarch string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	type cand struct {
		path   string
		prefer int
		mod    int64
	}
	var cands []cand
	for _, e := range entries {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".iso") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		prefer := 1
		if isoMatchesArch(e.Name(), goarch) {
			prefer = 0
		}
		abs, _ := filepath.Abs(filepath.Join(dir, e.Name()))
		if real, err := filepath.EvalSymlinks(abs); err == nil {
			abs = real
		}
		cands = append(cands, cand{abs, prefer, info.ModTime().UnixNano()})
	}
	if len(cands) == 0 {
		return "", fmt.Errorf("no *.iso in %s", dir)
	}
	sort.SliceStable(cands, func(i, j int) bool {
		if cands[i].prefer != cands[j].prefer {
			return cands[i].prefer < cands[j].prefer
		}
		return cands[i].mod > cands[j].mod
	})
	return cands[0].path, nil
}

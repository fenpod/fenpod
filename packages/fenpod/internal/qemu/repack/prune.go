package repack

import (
	"os"
	"path/filepath"
	"strings"
)

// PruneSuperseded removes older same-kind repacked ISOs next to keep (and their meta sidecars).
func PruneSuperseded(keep string, attendedMinimal bool) ([]string, error) {
	keepAbs, err := filepath.Abs(keep)
	if err != nil {
		keepAbs = keep
	}
	dir := filepath.Dir(keepAbs)
	attendedPrefix := CacheBasenameAttended() + "-"
	prefix := CacheBasename() + "-"
	if attendedMinimal {
		prefix = attendedPrefix
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var removed []string
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(strings.ToLower(name), ".iso") {
			continue
		}
		if !strings.HasPrefix(name, prefix) {
			continue
		}
		if !attendedMinimal && strings.HasPrefix(name, attendedPrefix) {
			continue
		}
		path := filepath.Join(dir, name)
		abs, _ := filepath.Abs(path)
		if abs == keepAbs {
			continue
		}
		invalidateCache(path)
		removed = append(removed, path)
	}
	return removed, nil
}

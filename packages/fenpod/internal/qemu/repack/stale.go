package repack

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

// staleRepackAge: a repack work folder older than this belongs to a run that was
// killed before its deferred clean-up (a repack takes minutes, not hours).
const staleRepackAge = 6 * time.Hour

// removeStaleRepackDirs deletes fenpod-iso-repack-* work folders left in cacheDir
// by interrupted runs. Each holds an unpacked ISO and its output (~18 GB).
func removeStaleRepackDirs(cacheDir string, olderThan time.Duration) {
	entries, err := os.ReadDir(cacheDir)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-olderThan)
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), "fenpod-iso-repack-") {
			continue
		}
		info, err := e.Info()
		if err != nil || info.ModTime().After(cutoff) {
			continue
		}
		_ = os.RemoveAll(filepath.Join(cacheDir, e.Name()))
	}
}

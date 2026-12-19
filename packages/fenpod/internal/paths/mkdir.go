package paths

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// MkdirAll is os.MkdirAll that also repairs dangling symlinks on the way.
//
// The installer turns the download and cache folders of a runtime into links to
// $FENPOD_HOME/data. If the user deletes that data folder, the links dangle and
// os.MkdirAll fails with "file exists". Here the missing link target is created
// instead, so downloads keep working.
func MkdirAll(dir string, perm fs.FileMode) error {
	err := os.MkdirAll(dir, perm)
	if err == nil {
		return nil
	}
	if !repairDanglingLinks(dir, perm, 0) {
		return err
	}
	return os.MkdirAll(dir, perm)
}

// repairDanglingLinks creates the target of every dangling symlink in dir or its
// parents. It reports whether it created anything.
func repairDanglingLinks(dir string, perm fs.FileMode, depth int) bool {
	if depth > 8 {
		return false
	}
	repaired := false
	for p := filepath.Clean(dir); ; p = filepath.Dir(p) {
		fi, err := os.Lstat(p)
		if err == nil && fi.Mode()&fs.ModeSymlink != 0 {
			if _, serr := os.Stat(p); errors.Is(serr, fs.ErrNotExist) {
				if target, rerr := os.Readlink(p); rerr == nil {
					if !filepath.IsAbs(target) {
						target = filepath.Join(filepath.Dir(p), target)
					}
					if os.MkdirAll(target, perm) == nil || repairDanglingLinks(target, perm, depth+1) && os.MkdirAll(target, perm) == nil {
						repaired = true
					}
				}
			}
		}
		if parent := filepath.Dir(p); parent == p {
			return repaired
		}
	}
}

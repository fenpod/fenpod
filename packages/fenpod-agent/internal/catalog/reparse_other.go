//go:build !windows

package catalog

import "os"

// isReparsePoint reports whether path itself is a symbolic link.
func isReparsePoint(path string) (bool, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return false, err
	}
	return fi.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0, nil
}

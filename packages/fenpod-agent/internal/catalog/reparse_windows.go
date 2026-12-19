//go:build windows

package catalog

import (
	"os"
	"syscall"
)

// isReparsePoint reports whether path itself (not its target) is a junction,
// symbolic link or other reparse point.
func isReparsePoint(path string) (bool, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return false, err
	}
	if d, ok := fi.Sys().(*syscall.Win32FileAttributeData); ok {
		return d.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0, nil
	}
	return fi.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0, nil
}

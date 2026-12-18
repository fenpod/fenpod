package fsutil

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ResolveWorkdirPath maps path under workdir. Relative paths are joined into workdir;
// absolute paths must already lie inside workdir (after clean).
func ResolveWorkdirPath(workdir, path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", fmt.Errorf("empty path")
	}
	workdir = filepath.Clean(workdir)
	if filepath.IsAbs(path) {
		abs := filepath.Clean(path)
		if err := assertUnderWorkdir(workdir, abs); err != nil {
			return "", err
		}
		return abs, nil
	}
	rel := filepath.FromSlash(strings.TrimPrefix(path, "/"))
	if rel == "" || rel == "." {
		return "", fmt.Errorf("empty path")
	}
	if strings.Contains(rel, "..") {
		return "", fmt.Errorf("path traversal denied")
	}
	abs := filepath.Clean(filepath.Join(workdir, rel))
	if err := assertUnderWorkdir(workdir, abs); err != nil {
		return "", err
	}
	return abs, nil
}

func assertUnderWorkdir(workdir, abs string) error {
	relTo, err := filepath.Rel(workdir, abs)
	if err != nil {
		return err
	}
	if relTo == ".." || strings.HasPrefix(relTo, ".."+string(os.PathSeparator)) {
		return fmt.Errorf("path outside workdir")
	}
	return nil
}

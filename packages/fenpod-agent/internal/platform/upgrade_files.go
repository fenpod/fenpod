package platform

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/fsutil"
)

func installUpgradeBinary(source, dest string) error {
	source = strings.TrimSpace(source)
	dest = strings.TrimSpace(dest)
	if source == "" || dest == "" {
		return fmt.Errorf("source and dest paths required")
	}
	if _, err := os.Stat(source); err != nil {
		return fmt.Errorf("source binary: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return fmt.Errorf("mkdir install dir: %w", err)
	}
	if err := fsutil.CopyFile(source, dest); err != nil {
		return fmt.Errorf("copy upgrade binary: %w", err)
	}
	return nil
}

package setup

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/paths"
)

type setupCompleteLogger struct {
	logPath        string
	unattendedPath string
}

func newSetupCompleteLogger(provisioningRoot string) *setupCompleteLogger {
	root := strings.TrimSpace(provisioningRoot)
	if root == "" {
		root = `C:\Provisioning\fenpod`
	}
	return &setupCompleteLogger{
		logPath:        filepath.Join(root, "setupcomplete.log"),
		unattendedPath: filepath.Join(os.Getenv("ProgramData"), "fenpod", "logs", "unattended-install.log"),
	}
}

func (l *setupCompleteLogger) Write(msg string) {
	line := time.Now().UTC().Format(time.RFC3339Nano) + " " + msg
	_ = appendLine(l.logPath, line)
	shared := time.Now().UTC().Format(time.RFC3339Nano) + " [SetupComplete] " + msg
	_ = appendLine(l.unattendedPath, shared)
}

func appendLine(path, line string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = fmt.Fprintln(f, line)
	return err
}

func logTailContainsOK(path string) bool {
	raw, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	lines := strings.Split(string(raw), "\n")
	start := 0
	if len(lines) > 30 {
		start = len(lines) - 30
	}
	for _, ln := range lines[start:] {
		if strings.Contains(ln, paths.SetupCompleteOK) {
			return true
		}
	}
	return false
}

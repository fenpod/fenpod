package catalog

import "github.com/fenpod/fenpod/packages/fenpod-agent/internal/installlog"

// AppendInstallLog appends a timestamped line to logPath (best-effort stdout when empty).
func AppendInstallLog(logPath, message string) error {
	return installlog.Append(logPath, message)
}

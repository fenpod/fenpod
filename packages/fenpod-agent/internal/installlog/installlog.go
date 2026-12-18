package installlog

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Append writes a timestamped line to logPath (stdout when logPath is empty).
func Append(logPath, message string) error {
	line := fmt.Sprintf("%s %s\n", time.Now().UTC().Format(time.RFC3339Nano), message)
	if logPath == "" {
		fmt.Print(line)
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString(line)
	return err
}

package observability

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var uiLogMu sync.Mutex

// AppendUILog appends a line to .cache/fenpod/ui.log (observability-first rule).
func AppendUILog(harnessRoot, line string) {
	path := ResolveUILogPath(harnessRoot)
	if path == "" || strings.TrimSpace(line) == "" {
		return
	}
	uiLogMu.Lock()
	defer uiLogMu.Unlock()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	stamp := time.Now().UTC().Format("2006-01-02T15:04:05Z")
	entry := fmt.Sprintf("%s %s\n", stamp, strings.TrimRight(line, "\n"))
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	_, _ = f.WriteString(entry)
	_ = f.Close()
}

// AppendUILogLines writes multiple lines to ui.log.
func AppendUILogLines(harnessRoot string, lines []string) {
	for _, line := range lines {
		AppendUILog(harnessRoot, line)
	}
}

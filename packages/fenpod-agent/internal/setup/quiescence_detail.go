package setup

import (
	"os"
	"strings"
	"time"
)

const (
	servicingLogTailBytes = 96 * 1024
	servicingDetailMax    = 4
	servicingLineMaxRunes = 180
)

// interestingServicingLine reports whether a CBS/DISM log line is worth surfacing
// while the host is waiting on TiWorker / TrustedInstaller / DISM.
func interestingServicingLine(line string) bool {
	lower := strings.ToLower(line)
	if strings.TrimSpace(lower) == "" {
		return false
	}
	// Skip pure noise that dominates CBS tails.
	for _, skip := range []string{
		"appl: evaluating",
		"session: ",
		"loaded servicing stack",
		"sqm:",
		"wcp.dll",
	} {
		if strings.Contains(lower, skip) {
			return false
		}
	}
	for _, keep := range []string{
		"installing",
		"uninstalling",
		"progress",
		"executing",
		"starting",
		"completed",
		"failed",
		"error",
		"enable",
		"disable",
		"package_",
		"feature",
		"cbs    ",
		"dism",
		"processing",
		"applying",
	} {
		if strings.Contains(lower, keep) {
			return true
		}
	}
	return false
}

func truncateRunes(s string, max int) string {
	s = strings.TrimSpace(s)
	if max <= 0 || len(s) <= max {
		return s
	}
	// Byte-safe-ish truncation for ASCII-heavy Windows logs.
	if max < 4 {
		return s[:max]
	}
	return s[:max-3] + "..."
}

// filterServicingLogLines keeps the last max interesting lines from a log blob.
func filterServicingLogLines(raw string, max int) []string {
	if max <= 0 {
		return nil
	}
	lines := strings.Split(raw, "\n")
	var interesting []string
	for _, ln := range lines {
		ln = strings.TrimRight(ln, "\r")
		if !interestingServicingLine(ln) {
			continue
		}
		interesting = append(interesting, truncateRunes(ln, servicingLineMaxRunes))
	}
	if len(interesting) == 0 {
		return nil
	}
	if len(interesting) > max {
		interesting = interesting[len(interesting)-max:]
	}
	return interesting
}

func tailFileBytes(path string, maxBytes int) (string, error) {
	// CBS/DISM logs are frequently locked during Windows Update; bound the open+read
	// so a stuck handle cannot wedge the quiescence sampler (and /v1/info).
	type result struct {
		body string
		err  error
	}
	ch := make(chan result, 1)
	go func() {
		f, err := os.Open(path)
		if err != nil {
			ch <- result{"", err}
			return
		}
		defer f.Close()
		st, err := f.Stat()
		if err != nil {
			ch <- result{"", err}
			return
		}
		size := st.Size()
		start := int64(0)
		if size > int64(maxBytes) {
			start = size - int64(maxBytes)
		}
		if _, err := f.Seek(start, 0); err != nil {
			ch <- result{"", err}
			return
		}
		buf := make([]byte, size-start)
		n, err := f.Read(buf)
		if err != nil && n == 0 {
			ch <- result{"", err}
			return
		}
		ch <- result{string(buf[:n]), nil}
	}()
	select {
	case r := <-ch:
		return r.body, r.err
	case <-time.After(2 * time.Second):
		return "", os.ErrDeadlineExceeded
	}
}

func servicingDetailFromLog(path, prefix string, max int) []string {
	raw, err := tailFileBytes(path, servicingLogTailBytes)
	if err != nil || strings.TrimSpace(raw) == "" {
		return nil
	}
	lines := filterServicingLogLines(raw, max)
	out := make([]string, 0, len(lines))
	for _, ln := range lines {
		out = append(out, prefix+ln)
	}
	return out
}

func busySuggestsServicing(busy []string) bool {
	for _, b := range busy {
		lower := strings.ToLower(b)
		if strings.Contains(lower, "tiworker") ||
			strings.Contains(lower, "trustedinstaller") ||
			strings.Contains(lower, "dism") ||
			strings.Contains(lower, "servicing") ||
			strings.Contains(lower, "windows update") ||
			strings.Contains(lower, "windows installer") {
			return true
		}
	}
	return false
}

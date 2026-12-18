// Package installerlog copies the latest vendor-log line onto the agent
// activity the tray already polls. It does not start or judge installers.
package installerlog

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/observability"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/paths"
)

const (
	pollInterval = 2 * time.Second
	tailBytes    = 8192
	lineMax      = 180
)

// vsPatterns are the Visual Studio bootstrapper, installer, and resume logs.
// They are UTF-16 and live in the process temp directory (C:\Windows\Temp for SYSTEM).
var vsPatterns = []string{
	"dd_bootstrapper_*.log", "dd_installer_*.log", "dd_setup_*.log",
	"msi-*.log", "chocolatey.log", "WinGet*.log", "git-install.log", "dotnet-*.log",
}

// msiLogs is where verbose msiexec logs are written. Tests point it at a temp dir.
var msiLogs = filepath.Join(paths.ProgramDataAgent, "logs")

// watchSeq lets an older poller exit without clearing a tail a newer poller owns.
var watchSeq atomic.Uint64

// Watch polls vendor logs until ctx is cancelled, then clears the activity tail.
func Watch(ctx context.Context) {
	id := watchSeq.Add(1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		since := time.Now().Add(-time.Second)
		ticker := time.NewTicker(pollInterval)
		defer ticker.Stop()
		for {
			if watchSeq.Load() != id {
				return
			}
			if line, mod := currentLine(since); line != "" {
				observability.Default().SetLogTailAt(line, mod)
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	go func() {
		<-ctx.Done()
		<-done
		if watchSeq.Load() == id {
			observability.Default().ClearLogTail()
		}
	}()
}

// MSILogFile is the verbose msiexec log for one package, under the agent log dir.
func MSILogFile(msiPath string) (string, error) {
	dir := msiLogs
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	base := strings.TrimSuffix(filepath.Base(msiPath), filepath.Ext(msiPath))
	base = strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\\', '/', ':':
			return '-'
		default:
			return r
		}
	}, base)
	if base == "" {
		base = "package"
	}
	return filepath.Join(dir, "msi-"+base+".log"), nil
}

// AppendMSILog adds /l*v unless the caller already asked msiexec for a log.
func AppendMSILog(args []string, msiPath string) ([]string, error) {
	for _, a := range args {
		if strings.HasPrefix(strings.ToLower(a), "/l") {
			return args, nil
		}
	}
	logPath, err := MSILogFile(msiPath)
	if err != nil {
		return args, err
	}
	return append(append([]string{}, args...), "/l*v", logPath), nil
}

func currentLine(since time.Time) (string, time.Time) {
	line, mod, _ := NewestLine(logDirs(), vsPatterns, since)
	return line, mod
}

func logDirs() []string {
	dirs := []string{os.TempDir(), msiLogs, `C:\ProgramData\chocolatey\logs`}
	for _, root := range []string{os.Getenv("SystemRoot"), os.Getenv("WINDIR")} {
		if root == "" {
			continue
		}
		dirs = append(dirs, filepath.Join(root, "Temp"))
	}
	if t := os.TempDir(); t != "" {
		dirs = append(dirs, filepath.Join(t, "WinGet"))
	}
	if la := os.Getenv("LOCALAPPDATA"); la != "" {
		dirs = append(dirs, filepath.Join(la, "Packages", "Microsoft.DesktopAppInstaller_8wekyb3d8bbwe", "LocalState", "DiagOutputDir"))
	}
	return dirs
}

// TextLog is a UTF-8 log path under the agent log dir for installers that accept /LOG.
func TextLog(name string) (string, error) {
	if err := os.MkdirAll(msiLogs, 0o755); err != nil {
		return "", err
	}
	return filepath.Join(msiLogs, name), nil
}

// Stream copies process output and publishes its latest meaningful line.
// Writes are also copied to dst when dst is non-nil (the service log).
func Stream(dst io.Writer) io.Writer {
	return &lineStream{dst: dst}
}

type lineStream struct {
	dst     io.Writer
	mu      sync.Mutex
	buf     []byte
	last    time.Time
	pending string
	flush   *time.Timer
}

func (s *lineStream) Write(p []byte) (int, error) {
	if s.dst != nil {
		_, _ = s.dst.Write(p)
	}
	s.mu.Lock()
	s.buf = append(s.buf, p...)
	if len(s.buf) > tailBytes {
		s.buf = append([]byte(nil), s.buf[len(s.buf)-tailBytes:]...)
	}
	line := LastMeaningfulLine(decodeLog(s.buf, false))
	now := time.Now()
	due := s.last.IsZero() || now.Sub(s.last) >= 300*time.Millisecond
	if due {
		s.last = now
		s.pending = ""
		if s.flush != nil {
			s.flush.Stop()
			s.flush = nil
		}
	} else if line != "" {
		s.pending = line
		if s.flush == nil {
			s.flush = time.AfterFunc(300*time.Millisecond, s.flushPending)
		}
	}
	s.mu.Unlock()
	if due && line != "" {
		observability.Default().SetLogTailAt(line, now)
	}
	return len(p), nil
}

func (s *lineStream) flushPending() {
	s.mu.Lock()
	line := s.pending
	s.pending = ""
	s.flush = nil
	s.last = time.Now()
	s.mu.Unlock()
	if line != "" {
		observability.Default().SetLogTailAt(line, time.Now())
	}
}

type logHit struct {
	path string
	mod  time.Time
}

// NewestLine is the last meaningful line of the newest readable log matching a
// pattern whose mtime is at or after since. A locked or empty newest file falls
// through to the next one.
func NewestLine(dirs, patterns []string, since time.Time) (string, time.Time, error) {
	var hits []logHit
	seen := map[string]bool{}
	for _, dir := range dirs {
		for _, pattern := range patterns {
			matches, err := filepath.Glob(filepath.Join(dir, pattern))
			if err != nil {
				return "", time.Time{}, err
			}
			for _, match := range matches {
				if seen[match] {
					continue
				}
				st, err := os.Stat(match)
				if err != nil || st.IsDir() || st.ModTime().Before(since) {
					continue
				}
				seen[match] = true
				hits = append(hits, logHit{path: match, mod: st.ModTime()})
			}
		}
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i].mod.After(hits[j].mod) })
	var firstErr error
	for _, hit := range hits {
		line, err := TailLine(hit.path)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if line != "" {
			return line, hit.mod, nil
		}
	}
	if len(hits) == 0 {
		return "", time.Time{}, nil
	}
	return "", time.Time{}, firstErr
}

// TailLine reads the end of path and returns its last non-empty line.
func TailLine(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return "", err
	}
	off := int64(0)
	if st.Size() > tailBytes {
		off = st.Size() - tailBytes
	}
	if off%2 != 0 {
		off-- // keep a UTF-16 tail on a code-unit boundary
	}
	buf := make([]byte, st.Size()-off)
	n, err := f.ReadAt(buf, off)
	if err != nil && err != io.EOF {
		return "", err
	}
	return LastMeaningfulLine(decodeLog(buf[:n], off > 0)), nil
}

// decodeLog turns a vendor log chunk into text. Visual Studio and msiexec logs
// are UTF-16 LE, with or without a BOM. A mid-file read drops the first partial line.
func decodeLog(buf []byte, dropPartial bool) string {
	if len(buf) >= 2 && buf[0] == 0xFF && buf[1] == 0xFE {
		buf = buf[2:]
	} else if !looksUTF16(buf) {
		text := string(buf)
		if dropPartial {
			if i := strings.IndexByte(text, '\n'); i >= 0 {
				text = text[i+1:]
			}
		}
		return text
	}
	if len(buf)%2 != 0 {
		buf = buf[:len(buf)-1]
	}
	u := make([]uint16, len(buf)/2)
	for i := range u {
		u[i] = uint16(buf[i*2]) | uint16(buf[i*2+1])<<8
	}
	text := string(utf16.Decode(u))
	if dropPartial {
		if i := strings.IndexByte(text, '\n'); i >= 0 {
			text = text[i+1:]
		}
	}
	return text
}

func looksUTF16(buf []byte) bool {
	if len(buf) < 4 || utf8.Valid(buf) && !bytesLookUTF16(buf) {
		return false
	}
	return bytesLookUTF16(buf)
}

func bytesLookUTF16(buf []byte) bool {
	nuls := 0
	for i := 1; i < len(buf); i += 2 {
		if buf[i] == 0 {
			nuls++
		}
	}
	return nuls > len(buf)/4
}

// LastMeaningfulLine is the last line that contains a letter, trimmed and capped.
// Separator rows in vendor logs (dashes, blank lines) are skipped.
func LastMeaningfulLine(text string) string {
	text = strings.ReplaceAll(text, "\x00", "")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	lines := strings.Split(text, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if !hasLetter(line) {
			continue
		}
		return trimLine(line, lineMax)
	}
	return ""
}

func trimLine(line string, max int) string {
	if len(line) <= max || max < 4 {
		return line
	}
	cut := max - 3
	for cut > 0 && !utf8.RuneStart(line[cut]) {
		cut--
	}
	return line[:cut] + "..."
}

func hasLetter(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) {
			return true
		}
	}
	return false
}

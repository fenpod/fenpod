package installerlog

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/observability"
)

func TestLastMeaningfulLine(t *testing.T) {
	if got := LastMeaningfulLine("a\n\n  hello  \r\n"); got != "hello" {
		t.Fatalf("got %q", got)
	}
	if got := LastMeaningfulLine("====\nInstalling package\n----\n"); got != "Installing package" {
		t.Fatalf("separator got %q", got)
	}
	if got := LastMeaningfulLine("   \n"); got != "" {
		t.Fatalf("blank got %q", got)
	}
	long := strings.Repeat("x", lineMax+40)
	got := LastMeaningfulLine(long)
	if len(got) != lineMax || !strings.HasSuffix(got, "...") {
		t.Fatalf("truncated %d %q", len(got), got[:20])
	}
}

func TestNewestLineSkipsOlderLogs(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "dd_bootstrapper_1.log")
	if err := os.WriteFile(old, []byte("stale line\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-time.Hour)
	if err := os.Chtimes(old, past, past); err != nil {
		t.Fatal(err)
	}
	neu := filepath.Join(dir, "dd_installer_2.log")
	if err := os.WriteFile(neu, []byte("noise\ninstalling package\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, _, err := NewestLine([]string{dir}, []string{"dd_bootstrapper_*.log", "dd_installer_*.log"}, time.Now().Add(-time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if got != "installing package" {
		t.Fatalf("got %q", got)
	}
}

func TestDecodeLogUTF16WithoutBOM(t *testing.T) {
	raw := make([]byte, 0)
	for _, r := range "Copying files\n" {
		raw = append(raw, byte(r), 0)
	}
	if got := LastMeaningfulLine(decodeLog(raw, false)); got != "Copying files" {
		t.Fatalf("got %q", got)
	}
}

func TestNewestLineUTF16AndEmptyNewest(t *testing.T) {
	dir := t.TempDir()
	empty := filepath.Join(dir, "dd_bootstrapper_new.log")
	if err := os.WriteFile(empty, []byte("\r\n----\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	older := filepath.Join(dir, "dd_installer_old.log")
	// UTF-16 LE BOM + "Installing workload\n"
	body := []byte{0xFF, 0xFE}
	for _, r := range "Installing workload\n" {
		body = append(body, byte(r), 0)
	}
	if err := os.WriteFile(older, body, 0o644); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-2 * time.Second)
	if err := os.Chtimes(older, past, past); err != nil {
		t.Fatal(err)
	}
	got, _, err := NewestLine([]string{dir}, []string{"dd_bootstrapper_*.log", "dd_installer_*.log"}, time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if got != "Installing workload" {
		t.Fatalf("got %q", got)
	}
}

func TestStreamPublishesLastLine(t *testing.T) {
	prev := observability.Default()
	tr := observability.NewTracker(4)
	observability.SetDefault(tr)
	t.Cleanup(func() { observability.SetDefault(prev) })
	end := tr.Begin("task", "install", "")
	defer end()
	w := Stream(io.Discard)
	if _, err := io.WriteString(w, "noise\nInstalling package\n"); err != nil {
		t.Fatal(err)
	}
	if got := tr.Current().LogTail; got != "Installing package" {
		t.Fatalf("tail=%q", got)
	}
}

func TestStreamFlushesTheTrailingLine(t *testing.T) {
	prev := observability.Default()
	tr := observability.NewTracker(4)
	observability.SetDefault(tr)
	t.Cleanup(func() { observability.SetDefault(prev) })
	end := tr.Begin("task", "install", "")
	defer end()
	w := Stream(io.Discard)
	if _, err := io.WriteString(w, "first line\n"); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(w, "second line\n"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(time.Second)
	for tr.Current().LogTail != "second line" && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if got := tr.Current().LogTail; got != "second line" {
		t.Fatalf("tail=%q", got)
	}
}

func TestAppendMSILog(t *testing.T) {
	prev := msiLogs
	msiLogs = t.TempDir()
	t.Cleanup(func() { msiLogs = prev })
	dir := msiLogs
	args, err := AppendMSILog([]string{"/package", "pkg.msi", "/quiet"}, filepath.Join(dir, "Node.msi"))
	if err != nil {
		t.Fatal(err)
	}
	if len(args) < 2 || args[len(args)-2] != "/l*v" || !strings.HasPrefix(filepath.Base(args[len(args)-1]), "msi-Node") {
		t.Fatalf("args=%v", args)
	}
	again, err := AppendMSILog(args, filepath.Join(dir, "Node.msi"))
	if err != nil {
		t.Fatal(err)
	}
	if len(again) != len(args) {
		t.Fatalf("duplicated log args: %v", again)
	}
}

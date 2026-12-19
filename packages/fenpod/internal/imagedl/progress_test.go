package imagedl

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestProgressLine(t *testing.T) {
	got := progressLine("virtio-win.iso", 412<<20, 877<<20, 3.5*(1<<20))
	want := "download virtio-win.iso: 412 MB of 877 MB (46%), 3.5 MB/s, about 2 min left"
	if got != want {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
	if got := progressLine("x.iso", 5<<30, 0, 0); got != "download x.iso: 5.00 GB" {
		t.Fatalf("unknown total: %q", got)
	}
}

func TestProgressWriterPrintsEveryIntervalAndCountsResumeOffset(t *testing.T) {
	var out bytes.Buffer
	clock := time.Unix(1000, 0)
	p := newProgressWriter(&out, "/cache/win.iso", 100<<20, 300<<20)
	p.now = func() time.Time { return clock }
	p.interval = 10 * time.Second

	chunk := make([]byte, 10<<20)
	_, _ = p.Write(chunk) // t=0: starts the clock, no line yet
	clock = clock.Add(5 * time.Second)
	_, _ = p.Write(chunk)
	if out.Len() != 0 {
		t.Fatalf("printed before the interval: %q", out.String())
	}
	clock = clock.Add(5 * time.Second)
	_, _ = p.Write(chunk)
	line := strings.TrimSpace(out.String())
	// 100 MB already on disk + 30 MB now = 130 MB of 300 MB.
	if !strings.HasPrefix(line, "download win.iso: 130 MB of 300 MB (43%), 3.0 MB/s") {
		t.Fatalf("line = %q", line)
	}
	p.done()
	if !strings.Contains(out.String(), "download win.iso: done, 130 MB in 10s") {
		t.Fatalf("closing line missing: %q", out.String())
	}
}

func TestProgressWriterSilentForSmallOrDisabled(t *testing.T) {
	if newProgressWriter(nil, "a", 0, 1<<30) != nil {
		t.Fatal("nil writer must disable progress")
	}
	var out bytes.Buffer
	if newProgressWriter(&out, "a", 0, 1<<20) != nil {
		t.Fatal("small downloads must not report progress")
	}
	var p *progressWriter
	if n, err := p.Write([]byte("abc")); n != 3 || err != nil {
		t.Fatalf("nil progress writer must be a no-op: %d %v", n, err)
	}
	p.done()
}

func TestProgressWriterNoClosingLineWhenNothingPrinted(t *testing.T) {
	var out bytes.Buffer
	p := newProgressWriter(&out, "fast.iso", 0, 64<<20)
	_, _ = p.Write(make([]byte, 64<<20))
	p.done()
	if out.Len() != 0 {
		t.Fatalf("a download shorter than one interval must stay silent: %q", out.String())
	}
}

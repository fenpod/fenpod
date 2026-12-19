package imagedl

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// ProgressOut receives download progress lines. nil turns them off.
// Downloads smaller than progressMinBytes, or shorter than the first interval,
// print nothing.
var ProgressOut io.Writer = os.Stderr

// ProgressInterval is the time between two progress lines.
var ProgressInterval = 10 * time.Second

const progressMinBytes = 32 << 20

// progressWriter counts bytes copied through it and prints a line from time to time.
type progressWriter struct {
	out      io.Writer
	name     string
	offset   int64 // bytes already on disk before this request (resume)
	total    int64 // full size, 0 when the server did not say
	interval time.Duration
	now      func() time.Time

	mu       sync.Mutex
	written  int64
	start    time.Time
	last     time.Time
	lastSeen int64
	printed  bool
}

func newProgressWriter(out io.Writer, dest string, offset, total int64) *progressWriter {
	if out == nil || (total > 0 && total < progressMinBytes) {
		return nil
	}
	return &progressWriter{
		out: out, name: filepath.Base(dest), offset: offset, total: total,
		interval: ProgressInterval, now: time.Now,
	}
}

func (p *progressWriter) Write(b []byte) (int, error) {
	if p == nil {
		return len(b), nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	t := p.now()
	if p.start.IsZero() {
		p.start, p.last = t, t
	}
	p.written += int64(len(b))
	if t.Sub(p.last) >= p.interval {
		p.print(t)
	}
	return len(b), nil
}

// done prints the closing line when at least one progress line was shown.
func (p *progressWriter) done() {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.printed {
		return
	}
	elapsed := p.now().Sub(p.start)
	fmt.Fprintf(p.out, "download %s: done, %s in %s\n", p.name, humanBytes(p.offset+p.written), elapsed.Round(time.Second))
}

func (p *progressWriter) print(t time.Time) {
	have := p.offset + p.written
	rate := float64(p.written-p.lastSeen) / t.Sub(p.last).Seconds()
	p.last, p.lastSeen, p.printed = t, p.written, true
	fmt.Fprintln(p.out, progressLine(p.name, have, p.total, rate))
}

// progressLine formats one line; total 0 means the size is unknown.
func progressLine(name string, have, total int64, bytesPerSec float64) string {
	line := fmt.Sprintf("download %s: %s", name, humanBytes(have))
	if total > 0 {
		line += fmt.Sprintf(" of %s (%d%%)", humanBytes(total), have*100/total)
	}
	if bytesPerSec > 0 {
		line += fmt.Sprintf(", %s/s", humanBytes(int64(bytesPerSec)))
		if total > have {
			left := time.Duration(float64(total-have)/bytesPerSec) * time.Second
			line += ", about " + humanDuration(left) + " left"
		}
	}
	return line
}

func humanBytes(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.2f GB", float64(n)/(1<<30))
	case n >= 10<<20:
		return fmt.Sprintf("%.0f MB", float64(n)/(1<<20))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f kB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

func humanDuration(d time.Duration) string {
	switch {
	case d >= time.Hour:
		return fmt.Sprintf("%d h %d min", int(d.Hours()), int(d.Minutes())%60)
	case d >= time.Minute:
		return fmt.Sprintf("%d min", int(d.Round(time.Minute).Minutes()))
	default:
		return fmt.Sprintf("%d s", int(d.Seconds()))
	}
}

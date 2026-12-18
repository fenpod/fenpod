package tui

import (
	"bufio"
	"os"
	"strings"

	coreprogress "github.com/fenpod/fenpod/packages/fenpod-core/progress"
)

// TailProgressJSONL reads the last maxN valid guest→host progress events.
func TailProgressJSONL(path string, maxN int) ([]coreprogress.Event, error) {
	if maxN <= 0 {
		maxN = 20
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var all []coreprogress.Event
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		ev, err := coreprogress.ParseEvent([]byte(line))
		if err != nil {
			continue
		}
		all = append(all, ev)
	}
	if err := sc.Err(); err != nil {
		return all, err
	}
	if len(all) > maxN {
		all = all[len(all)-maxN:]
	}
	return all, nil
}

func RenderProgressTail(events []coreprogress.Event) string {
	if len(events) == 0 {
		return "progress: (no events)"
	}
	var b strings.Builder
	b.WriteString("progress tail:\n")
	for _, ev := range events {
		pkg := ev.PackageID
		if pkg == "" {
			pkg = ev.Phase
		}
		b.WriteString("  ")
		b.WriteString(string(ev.Status))
		b.WriteString("  ")
		b.WriteString(pkg)
		if ev.Message != "" {
			b.WriteString("  ")
			b.WriteString(ev.Message)
		}
		b.WriteByte('\n')
	}
	return strings.TrimRight(b.String(), "\n")
}

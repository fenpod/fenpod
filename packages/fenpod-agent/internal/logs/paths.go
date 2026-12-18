package logs

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/paths"
)

type Entry struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
}

// EntryView adds UI metadata.
type EntryView struct {
	Entry
	Exists bool
	Bytes  int64
}

func List(workdir string) []Entry {
	workdir = filepath.Clean(workdir)
	entries := []Entry{
		{ID: "agent", Name: "Agent log", Path: filepath.Join(workdir, "logs", "agent.log")},
		{ID: "bootstrap", Name: "Bootstrap log", Path: filepath.Join(workdir, "logs", "bootstrap.log")},
		{ID: "upgrade", Name: "Agent upgrade log", Path: filepath.Join(workdir, "logs", "upgrade.log")},
		{ID: "task-history", Name: "Async task history", Path: filepath.Join(workdir, "logs", "task-history.jsonl")},
		{ID: "progress", Name: "Progress (human)", Path: filepath.Join(workdir, "logs", "progress.log")},
		{ID: "progress-errors", Name: "Progress HTTP errors", Path: filepath.Join(workdir, "logs", "progress-errors.log")},
		{ID: "guest-jsonl", Name: "Guest→host JSONL (agent)", Path: filepath.Join(workdir, "progress", "guest-to-host.jsonl")},
		{ID: "catalog-plan", Name: "Guest catalog plan log", Path: filepath.Join(paths.LegacyFenpodRoot, "logs", "install-catalog-plan.log")},
		{ID: "catalog-plan-initial", Name: "Initial catalog plan log", Path: paths.LegacyCatalogInitialLog},
		{ID: "legacy-progress", Name: "Progress (legacy fenpod)", Path: filepath.Join(paths.LegacyFenpodRoot, "logs", "fenpod-progress.log")},
		{ID: "legacy-jsonl", Name: "Guest→host JSONL (legacy)", Path: filepath.Join(paths.LegacyFenpodRoot, "progress", "guest-to-host.jsonl")},
		{ID: "setupcomplete", Name: "SetupComplete log", Path: paths.SetupCompleteLog},
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].ID < entries[j].ID })
	return entries
}

func Resolve(workdir, id string) (string, error) {
	id = strings.TrimSpace(id)
	for _, e := range List(workdir) {
		if e.ID == id {
			return e.Path, nil
		}
	}
	return "", fmt.Errorf("unknown log id: %s", id)
}

func Tail(path string, maxBytes int64) (string, error) {
	if maxBytes <= 0 {
		maxBytes = 64 * 1024
	}
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	if info.Size() == 0 {
		return "", nil
	}
	start := int64(0)
	if info.Size() > maxBytes {
		start = info.Size() - maxBytes
	}
	if _, err := f.Seek(start, io.SeekStart); err != nil {
		return "", err
	}
	buf, err := io.ReadAll(f)
	if err != nil {
		return "", err
	}
	text := string(buf)
	if start > 0 {
		text = "…(truncated)\n" + text
	}
	return text, nil
}

func ListViews(workdir string) []EntryView {
	entries := List(workdir)
	out := make([]EntryView, 0, len(entries))
	for _, e := range entries {
		view := EntryView{Entry: e}
		if st, err := os.Stat(e.Path); err == nil && !st.IsDir() {
			view.Exists = true
			view.Bytes = st.Size()
		}
		out = append(out, view)
	}
	return out
}

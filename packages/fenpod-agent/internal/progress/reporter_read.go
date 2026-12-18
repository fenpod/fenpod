package progress

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/paths"
	coreprogress "github.com/fenpod/fenpod/packages/fenpod-core/progress"
)

// DeployProgress is the host→guest deploy snapshot (alias of fenpod-core).
type DeployProgress = coreprogress.DeployProgress

func (r *Reporter) ReadHostInstruction() (*Event, error) {
	raw, err := r.fetchHostToGuest()
	if err != nil || raw == nil {
		return nil, err
	}
	if coreprogress.IsDeployProgressJSON(raw) {
		// Deploy snapshots are not legacy Event instructions.
		return nil, nil
	}
	var ev Event
	if err := json.Unmarshal(raw, &ev); err != nil {
		return nil, err
	}
	return &ev, nil
}

// ReadDeployProgress GETs host-to-guest.json and decodes a DeployProgress snapshot.
// Returns nil,nil when missing, not found, or the payload is a legacy Event.
func (r *Reporter) ReadDeployProgress() (*DeployProgress, error) {
	raw, err := r.fetchHostToGuest()
	if err != nil || raw == nil {
		return nil, err
	}
	if !coreprogress.IsDeployProgressJSON(raw) {
		return nil, nil
	}
	dp, err := coreprogress.ParseDeployProgress(raw)
	if err != nil {
		return nil, err
	}
	return &dp, nil
}

func (r *Reporter) fetchHostToGuest() ([]byte, error) {
	if r == nil || r.hostGetURL == "" {
		return nil, nil
	}
	resp, err := r.client.Get(r.hostGetURL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("host-to-guest GET %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return io.ReadAll(resp.Body)
}

func (r *Reporter) RecentLocalEvents(maxLines int) ([]Event, error) {
	if maxLines <= 0 {
		maxLines = 50
	}
	path := r.jsonlPaths[0]
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	out := make([]Event, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var ev Event
		if json.Unmarshal([]byte(line), &ev) == nil {
			out = append(out, ev)
		}
	}
	return out, nil
}

// ReadRecentFromWorkdir reads guest progress JSONL from agent and legacy paths.
func ReadRecentFromWorkdir(workdir string, maxLines int) ([]Event, error) {
	if maxLines <= 0 {
		maxLines = 100
	}
	workdir = strings.TrimSpace(workdir)
	pathsToTry := []string{
		filepath.Join(workdir, "progress", "guest-to-host.jsonl"),
		filepath.Join(paths.LegacyFenpodRoot, "progress", "guest-to-host.jsonl"),
	}
	var best []Event
	for _, path := range pathsToTry {
		r := &Reporter{jsonlPaths: []string{path}}
		evs, err := r.RecentLocalEvents(maxLines)
		if err != nil {
			return nil, err
		}
		if len(evs) > len(best) {
			best = evs
		}
	}
	return best, nil
}

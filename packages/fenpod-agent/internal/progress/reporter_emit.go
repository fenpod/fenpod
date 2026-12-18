package progress

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/paths"
)

func (r *Reporter) nextSeq() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.seq <= 0 {
		r.seq = readNextSeq(r.jsonlPaths[0], r.runID)
	}
	seq := r.seq
	r.seq++
	return seq
}

func readNextSeq(jsonlPath, runID string) int {
	seq := 1
	b, err := os.ReadFile(jsonlPath)
	if err != nil {
		return seq
	}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var ev Event
		if json.Unmarshal([]byte(line), &ev) != nil {
			continue
		}
		if ev.RunID == runID && ev.Seq >= seq {
			seq = ev.Seq + 1
		}
	}
	return seq
}

func looksLikeProgressJSON(line string) bool {
	if !strings.HasPrefix(line, "{") {
		return false
	}
	return strings.Contains(line, `"run_id"`) && strings.Contains(line, `"status"`)
}

func (r *Reporter) emit(ev Event) error {
	if !r.Enabled() {
		return nil
	}
	r.emitMu.Lock()
	if r.emitting {
		r.emitMu.Unlock()
		return nil
	}
	key := fmt.Sprintf("%s|%s|%s|%s|%d", ev.RunID, ev.Status, ev.Message, ev.PackageID, ev.Step)
	if key == r.lastKey {
		r.emitMu.Unlock()
		return nil
	}
	r.emitting = true
	r.lastKey = key
	r.emitMu.Unlock()
	defer func() {
		r.emitMu.Lock()
		r.emitting = false
		r.emitMu.Unlock()
	}()

	line, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	line = append(line, '\n')
	for _, p := range r.jsonlPaths {
		if err := appendFile(p, line); err != nil {
			return err
		}
	}
	r.writeHuman(ev)
	if err := r.postHTTP(line[:len(line)-1]); err != nil {
		r.writeError(fmt.Sprintf("%s POST failed: %v", r.postURL, err))
	}
	return nil
}

func appendFile(path string, line []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(line)
	return err
}

func (r *Reporter) writeHuman(ev Event) {
	seqTag := ""
	if ev.Seq > 0 {
		seqTag = fmt.Sprintf(" seq=%d", ev.Seq)
	}
	line := fmt.Sprintf("%s [%s]%s [%d/%d] %s %s\n", ev.TS, ev.Status, seqTag, ev.Step, ev.Total, ev.PackageID, ev.Message)
	_ = appendFile(r.humanLog, []byte(line))
	legacyHuman := filepath.Join(paths.LegacyFenpodRoot, "logs", "fenpod-progress.log")
	_ = appendFile(legacyHuman, []byte(line))
}

func (r *Reporter) writeError(msg string) {
	line := fmt.Sprintf("%s %s\n", time.Now().UTC().Format(time.RFC3339Nano), msg)
	_ = appendFile(r.errorLog, []byte(line))
	legacyErr := filepath.Join(paths.LegacyFenpodRoot, "logs", "fenpod-progress-errors.log")
	_ = appendFile(legacyErr, []byte(line))
}

func (r *Reporter) postHTTP(body []byte) error {
	if r.postURL == "" {
		return nil
	}
	req, err := http.NewRequest(http.MethodPost, r.postURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := r.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("status %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	return nil
}

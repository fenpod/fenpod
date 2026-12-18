package tasks

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/observability"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/progress"
)

type guestScriptPayload struct {
	ScriptPath string            `json:"script_path"`
	Argv       []string          `json:"argv,omitempty"`
	Env        map[string]string `json:"env,omitempty"`
}

// lineTee passes everything through to w and hands each complete line to onLine as it
// is written, so a script's output can be acted on while the script is still running.
type lineTee struct {
	w       io.Writer
	onLine  func(string)
	pending bytes.Buffer
}

func (t *lineTee) Write(p []byte) (int, error) {
	n, err := t.w.Write(p)
	t.pending.Write(p[:n])
	for {
		i := bytes.IndexByte(t.pending.Bytes(), '\n')
		if i < 0 {
			break
		}
		line := string(bytes.TrimRight(t.pending.Next(i+1), "\r\n"))
		t.onLine(line)
	}
	return n, err
}

// guestScriptProgress reacts to `::progress percent=N message="..."` lines a guest script
// prints: the step shows up in the agent's activity (tray, status page) and, when the host
// supplied progress identifiers in env, is forwarded to the host progress channel.
func guestScriptProgress(ctx *Context, env map[string]string) func(string) {
	var cfg progress.Config
	if ctx != nil {
		cfg = ctx.ProgressCfg
	}
	rep := progress.NewReporter(cfg, env)
	return func(line string) {
		_, message, ok := progress.ParseMarker(line)
		if !ok || message == "" {
			return
		}
		observability.Default().SetStep(message)
		// The script's percentage is progress within this one catalog step; the host's
		// step/total counters describe the whole run and are left as they are.
		_ = rep.Send(progress.StatusRunning, message)
	}
}

func handleGuestScript(ctx *Context, payload json.RawMessage) (TaskResult, error) {
	var req guestScriptPayload
	if err := decodePayload(payload, &req); err != nil {
		return SyncFail(400, err.Error()), nil
	}
	if strings.TrimSpace(req.ScriptPath) == "" {
		return SyncFail(400, "script_path required"), nil
	}
	scriptPath, err := resolveTaskPath(ctx, req.ScriptPath)
	if err != nil {
		return SyncFail(400, err.Error()), nil
	}
	code, stdout, stderr, err := platformRunGuestScript(ctx, scriptPath, req.Argv, req.Env)
	if err != nil {
		return SyncFail(code, err.Error()), nil
	}
	if code != 0 {
		msg := strings.TrimSpace(stderr)
		if msg == "" {
			msg = strings.TrimSpace(stdout)
		}
		if msg == "" {
			msg = "guest script failed"
		}
		return SyncFail(code, msg), nil
	}
	return SyncOK(map[string]any{"ok": true, "stdout": stdout, "script_path": scriptPath}), nil
}

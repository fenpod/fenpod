package inventory

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/agent"
)

type Options struct {
	Client      *agent.Client
	VMDir       string
	MaxPrograms int
	NoWinget    bool
	NoChoco     bool
	NoFeatures  bool
	IncludeAppx bool
	Timeout     time.Duration
}

type Result struct {
	OK      bool           `json:"ok"`
	Backend string         `json:"backend"`
	Data    map[string]any `json:"data,omitempty"`
	Error   string         `json:"error,omitempty"`
}

// Collect runs fenpod.software-inventory via the agent task API.
func Collect(opts Options) Result {
	client := opts.Client
	if client == nil {
		if opts.VMDir == "" {
			return Result{OK: false, Error: "vm dir or agent client required"}
		}
		c, err := agent.ClientForVMDir(opts.VMDir)
		if err != nil {
			return Result{OK: false, Error: err.Error()}
		}
		client = &c
	}
	max := opts.MaxPrograms
	if max <= 0 {
		max = 600
	}
	if max < 50 {
		max = 50
	}
	if max > 2000 {
		max = 2000
	}
	payload := map[string]any{"max_programs": max}
	if opts.IncludeAppx {
		payload["include_appx"] = true
	}
	if opts.NoFeatures {
		payload["include_features"] = false
	}
	if opts.NoWinget {
		payload["include_winget"] = false
	}
	if opts.NoChoco {
		payload["include_choco"] = false
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 300 * time.Second
	}
	run := client.RunTask("fenpod.software-inventory", payload, timeout)
	if !run.OK {
		msg := run.Error
		if msg == "" {
			msg = run.Stderr
		}
		if msg == "" {
			msg = "agent software inventory failed"
		}
		return Result{OK: false, Backend: "agent", Error: msg}
	}
	data := run.Data
	if data == nil {
		data = map[string]any{}
		if run.Stdout != "" {
			var parsed map[string]any
			if json.Unmarshal([]byte(run.Stdout), &parsed) == nil {
				data = parsed
			} else {
				data["stdout"] = run.Stdout
			}
		}
	}
	return Result{OK: true, Backend: "agent", Data: data}
}

func FormatSummary(res Result) string {
	if !res.OK {
		return fmt.Sprintf("guest-inventory failed: %s", res.Error)
	}
	n := 0
	if progs, ok := res.Data["programs"].([]any); ok {
		n = len(progs)
	} else if progs, ok := res.Data["installed_programs"].([]any); ok {
		n = len(progs)
	}
	return fmt.Sprintf("guest-inventory ok (backend=%s programs≈%d)", res.Backend, n)
}

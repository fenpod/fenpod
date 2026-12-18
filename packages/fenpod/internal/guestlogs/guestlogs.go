package guestlogs

import (
	"fmt"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod/internal/agent"
	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
	"github.com/fenpod/fenpod/packages/fenpod/internal/workloadhints"
)

const (
	logRoot       = `C:\ProgramData\fenpod\logs`
	progressJSONL = `C:\ProgramData\fenpod\progress\guest-to-host.jsonl`
)

func provisioningSetupLog() string {
	return env.ProvisioningGuestRootWin() + `\setupcomplete.log`
}

type Options struct {
	Client  *agent.Client
	VMDir   string
	LogName string
	Lines   int
	All     bool
	List    bool
}

type Result struct {
	OK      bool     `json:"ok"`
	Backend string   `json:"backend"`
	Paths   []string `json:"paths,omitempty"`
	Text    string   `json:"text,omitempty"`
	Errors  []string `json:"errors,omitempty"`
}

func DefaultLogPaths(logName string, all bool) []string {
	agentRoot := `C:\ProgramData\FenpodAgent\logs`
	if all {
		paths := []string{
			agentRoot + `\agent.log`,
			agentRoot + `\bootstrap.log`,
			agentRoot + `\early-serve.log`,
			logRoot + `\guest-url-catalog.log`,
			logRoot + `\install-catalog-plan.log`,
			logRoot + `\fenpod-progress.log`,
			logRoot + `\setupcomplete.log`,
			progressJSONL,
			provisioningSetupLog(),
		}
		for _, name := range workloadhints.DiagnosticLogs() {
			paths = append(paths, logRoot+`\`+name)
		}
		return paths
	}
	if logName == "" {
		logName = "agent.log"
	}
	// Well-known short names resolve under the agent workdir logs.
	switch logName {
	case "agent.log", "bootstrap.log", "early-serve.log", "agent", "bootstrap", "early-serve":
		base := logName
		if !strings.HasSuffix(base, ".log") {
			base += ".log"
		}
		return []string{agentRoot + `\` + base}
	}
	return []string{logRoot + `\` + logName}
}

func ListKnownLogs() []string {
	return DefaultLogPaths("", true)
}

func TailText(text string, lines int) string {
	if lines <= 0 {
		lines = 40
	}
	rows := strings.Split(text, "\n")
	if len(rows) <= lines {
		return text
	}
	return strings.Join(rows[len(rows)-lines:], "\n")
}

// Fetch reads guest log tails via the agent file API (PowerShell harness fallback removed).
func Fetch(opts Options) Result {
	lines := opts.Lines
	if lines <= 0 {
		lines = 40
	}
	if opts.List {
		return Result{OK: true, Backend: "list", Paths: ListKnownLogs(), Text: strings.Join(ListKnownLogs(), "\n")}
	}
	client := opts.Client
	if client == nil {
		if opts.VMDir == "" {
			return Result{OK: false, Errors: []string{"vm dir or agent client required"}}
		}
		c, err := agent.ClientForVMDir(opts.VMDir)
		if err != nil {
			return Result{OK: false, Errors: []string{err.Error()}}
		}
		client = &c
	}
	paths := DefaultLogPaths(opts.LogName, opts.All)
	var chunks []string
	var errs []string
	for _, p := range paths {
		body, err := client.ReadFile(p)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", p, err))
			continue
		}
		if strings.TrimSpace(body) == "" {
			continue
		}
		chunks = append(chunks, "=== "+p+" ===\n"+TailText(body, lines))
	}
	if len(chunks) == 0 {
		msg := "No guest log content found via agent file API"
		if len(errs) > 0 {
			return Result{OK: false, Backend: "agent", Paths: paths, Errors: append([]string{msg}, errs...)}
		}
		return Result{OK: false, Backend: "agent", Paths: paths, Errors: []string{msg}}
	}
	return Result{OK: true, Backend: "agent", Paths: paths, Text: strings.Join(chunks, "\n\n")}
}

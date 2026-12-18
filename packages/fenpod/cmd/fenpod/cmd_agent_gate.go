package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/fenpod/fenpod/packages/fenpod/internal/agentgate"
	"github.com/fenpod/fenpod/packages/fenpod/internal/paths"
)

const agentGateUsage = `usage: fenpod agent-gate-checklist [--vm-name NAME] [--project DIR] [--from-scratch]
  §18.2 agent gate checklist (G1-G15 + G4b); writes evidence JSON under
  AGENT_GATE_EVIDENCE_DIR (default <repo>/.cache/fenpod/agent-gate-evidence).
  Env: VM_NAME, FENPOD_PROJECT_DIR, FENPOD_AGENT_HOST, FENPOD_AGENT_HOST_PORT, FENPOD_AGENT_TOKEN,
       FENPOD_GATE_FROM_SCRATCH. Exits 1 when any check fails.`

// cmdAgentGateChecklist is the Go port of scripts/agent_gate_checklist.py.
func cmdAgentGateChecklist(args []string) error {
	code, err := runAgentGateChecklist(args, os.Stdout, os.Stderr)
	if err != nil {
		return err
	}
	if code != 0 {
		os.Exit(code)
	}
	return nil
}

func runAgentGateChecklist(args []string, stdout, stderr io.Writer) (int, error) {
	fs := flag.NewFlagSet("agent-gate-checklist", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprintln(stderr, agentGateUsage) }
	vmName := fs.String("vm-name", os.Getenv("VM_NAME"), "QEMU VM name (default $VM_NAME)")
	projectDir := fs.String("project", "", "project workspace (default $FENPOD_PROJECT_DIR); used for guest progress evidence")
	fromScratch := fs.Bool("from-scratch", false, "Stamp last-scratch-green.json as a QEMU from-scratch sign-off")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0, nil
		}
		return 0, err
	}
	if fs.NArg() > 0 {
		return 0, fmt.Errorf("unexpected arguments: %v\n%s", fs.Args(), agentGateUsage)
	}

	repoRoot, err := paths.ResolveHarnessRoot("")
	if err != nil {
		wd, _ := os.Getwd()
		repoRoot = findRepoRoot(wd)
		fmt.Fprintf(stderr, "WARN %v; using %s as repo root\n", err, repoRoot)
	}
	opts, err := agentgate.OptionsFromEnv(*vmName, *fromScratch, repoRoot, repoRoot, *projectDir)
	if err != nil {
		return 0, err
	}
	opts.Stdout = stdout
	opts.Stderr = stderr
	res, err := agentgate.Run(opts)
	if err != nil {
		return 0, err
	}
	return res.ExitCode, nil
}

package agent

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/artifact"
	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
	"github.com/fenpod/fenpod/packages/fenpod/internal/paths"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/handoff"
)

type Harness struct {
	Root             string
	VMDir            string
	Workdir          string
	Token            string
	AgentPort        int
	ArtifactPort     int
	SetupCompleteLog string
	AgentBaseURL     string
	proc             *exec.Cmd
	artifact         *artifact.Server
}

func freePort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port, nil
}

func BuildHostAgent(out string) error {
	root, err := paths.ResolveHarnessRoot("")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	cmd := exec.Command("go", "build", "-o", out, "./cmd/fenpod-agent")
	cmd.Dir = filepath.Join(root, "packages", "fenpod-agent")
	cmd.Env = os.Environ()
	outb, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("go build fenpod-agent: %w: %s", err, outb)
	}
	return nil
}

func StartHarness(tmpDir, agentBin string, reporterInterval time.Duration) (*Harness, error) {
	root := filepath.Join(tmpDir, "agent-harness")
	vmDir := filepath.Join(root, "vm")
	workdir := filepath.Join(root, "workdir")
	progressDir := filepath.Join(vmDir, "artifact-progress")
	for _, d := range []string{vmDir, workdir, progressDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return nil, err
		}
	}
	tokBytes := make([]byte, 16)
	if _, err := rand.Read(tokBytes); err != nil {
		return nil, err
	}
	token := "test-" + hex.EncodeToString(tokBytes)
	agentPort, err := freePort()
	if err != nil {
		return nil, err
	}
	artifactPort, err := freePort()
	if err != nil {
		return nil, err
	}
	setupLog := filepath.Join(root, "setupcomplete.log")
	if err := os.WriteFile(filepath.Join(workdir, "token.txt"), []byte(token+"\n"), 0o644); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(vmDir, ".fenpod"), 0o755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(vmDir, ".fenpod", "agent-token.txt"), []byte(token+"\n"), 0o644); err != nil {
		return nil, err
	}
	harnessRoot, err := paths.ResolveHarnessRoot("")
	if err != nil {
		return nil, err
	}
	launch := map[string]any{
		"vm_name":     "agent-harness",
		"windows_iso": filepath.Join(root, "fake.iso"),
		"vm_user":     "fenpod",
		"vm_password": "fenpod",
		"vm_hostname": "FENPOD",
		"repo_root":   harnessRoot,
		"nat_rules": []map[string]any{
			{
				"name":       env.AgentNATRuleName(),
				"host_port":  agentPort,
				"guest_port": 8080,
				"protocol":   "tcp",
			},
		},
	}
	raw, err := json.MarshalIndent(launch, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(vmDir, "launch-spec.json"), append(raw, '\n'), 0o644); err != nil {
		return nil, err
	}
	artifactBase := "http://127.0.0.1:" + strconv.Itoa(artifactPort)
	cfg := map[string]any{
		"profile":          "setup",
		"listen":           "127.0.0.1:" + strconv.Itoa(agentPort),
		"workdir":          workdir,
		"tokenFile":        filepath.Join(workdir, "token.txt"),
		"artifactHttpBase": artifactBase,
		"progressUrl":      artifactBase + "/fenpod/progress/guest-to-host",
		"logLevel":         "error",
	}
	cfgRaw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return nil, err
	}
	cfgPath := filepath.Join(root, "config.json")
	if err := os.WriteFile(cfgPath, append(cfgRaw, '\n'), 0o644); err != nil {
		return nil, err
	}
	art, err := artifact.NewServer(artifactPort, artifact.Roots{HarnessRoot: harnessRoot, ProgressDir: progressDir})
	if err != nil {
		return nil, err
	}
	art.Start()
	bin := agentBin
	if bin == "" {
		bin = filepath.Join(tmpDir, "fenpod-agent-test")
		if err := BuildHostAgent(bin); err != nil {
			art.Stop()
			return nil, err
		}
	}
	cmd := exec.Command(bin, "serve", "--config", cfgPath)
	cmd.Dir = root
	cmd.Env = append(os.Environ(),
		"FENPOD_AGENT_SETUPCOMPLETE_LOG="+setupLog,
		"FENPOD_AGENT_SETUP_REPORTER_INTERVAL="+fmt.Sprintf("%g", reporterInterval.Seconds()),
	)
	logFile, err := os.Create(filepath.Join(root, "agent.log"))
	if err != nil {
		art.Stop()
		return nil, err
	}
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		art.Stop()
		return nil, err
	}
	h := &Harness{
		Root:             root,
		VMDir:            vmDir,
		Workdir:          workdir,
		Token:            token,
		AgentPort:        agentPort,
		ArtifactPort:     artifactPort,
		SetupCompleteLog: setupLog,
		AgentBaseURL:     "http://127.0.0.1:" + strconv.Itoa(agentPort),
		proc:             cmd,
		artifact:         art,
	}
	if err := h.WaitHealth(15 * time.Second); err != nil {
		h.Stop()
		return nil, err
	}
	return h, nil
}

func (h *Harness) Client() Client {
	return Client{BaseURL: h.AgentBaseURL, Token: h.Token, Timeout: 5 * time.Second}
}

func (h *Harness) WaitHealth(timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	client := h.Client()
	for time.Now().Before(deadline) {
		if client.Health(time.Second) {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return fmt.Errorf("fenpod-agent health check timed out")
}

func (h *Harness) WriteBootstrapReady() error {
	if err := os.WriteFile(filepath.Join(h.Workdir, "ready.json"), []byte("{\"ready\": true}\n"), 0o644); err != nil {
		return err
	}
	return os.WriteFile(h.SetupCompleteLog, []byte("fenpod-setupcomplete start\nfenpod-setupcomplete ok\n"), 0o644)
}

func (h *Harness) WaitReady(timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	client := h.Client()
	for time.Now().Before(deadline) {
		ok, _ := client.ReadyDetail(time.Second)
		if ok {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return fmt.Errorf("/v1/ready did not succeed")
}

func (h *Harness) WaitHandoffPush(timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if handoff.GuestHandoffSafePushed(h.VMDir) {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	path := filepath.Join(h.VMDir, "artifact-progress", "install-handoff-guest.jsonl")
	tail := "(missing)"
	if raw, err := os.ReadFile(path); err == nil {
		tail = string(raw)
	}
	return fmt.Errorf("handoff-safe not pushed; tail=%q", tail)
}

func (h *Harness) Stop() {
	if h.proc != nil && h.proc.Process != nil {
		_ = h.proc.Process.Signal(syscall.SIGTERM)
		done := make(chan struct{})
		go func() {
			_ = h.proc.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			_ = h.proc.Process.Kill()
			<-done
		}
		h.proc = nil
	}
	if h.artifact != nil {
		h.artifact.Stop()
		h.artifact = nil
	}
}

package agent

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/handoff"
)

var testAgentBin string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "fenpod-agent-harness")
	if err != nil {
		os.Exit(m.Run())
	}
	bin := filepath.Join(dir, "fenpod-agent-test")
	if err := BuildHostAgent(bin); err == nil {
		testAgentBin = bin
	}
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

func startTestHarness(t *testing.T) *Harness {
	t.Helper()
	if testAgentBin == "" {
		t.Skip("go build fenpod-agent failed")
	}
	h, err := StartHarness(t.TempDir(), testAgentBin, 250*time.Millisecond)
	if err != nil {
		t.Fatalf("agent harness: %v", err)
	}
	t.Cleanup(h.Stop)
	return h
}

func TestRealAgentReadyGating(t *testing.T) {
	h := startTestHarness(t)
	client := h.Client()
	ok, detail := client.ReadyDetail(2 * time.Second)
	if ok {
		t.Fatal("expected not ready before bootstrap")
	}
	if !strings.Contains(detail, "setupPhase") && detail == "" {
		t.Fatalf("expected detail, got %q", detail)
	}
	if err := h.WriteBootstrapReady(); err != nil {
		t.Fatal(err)
	}
	if err := h.WaitReady(10 * time.Second); err != nil {
		t.Fatal(err)
	}
	info := client.Info(2 * time.Second)
	if info == nil {
		t.Fatal("info")
	}
	if info.SetupPhase != "ready" || !info.HandoffSafe {
		t.Fatalf("%+v", info)
	}
}

func TestReporterPushesHandoffSafe(t *testing.T) {
	h := startTestHarness(t)
	if err := h.WriteBootstrapReady(); err != nil {
		t.Fatal(err)
	}
	if err := h.WaitReady(10 * time.Second); err != nil {
		t.Fatal(err)
	}
	if err := h.WaitHandoffPush(10 * time.Second); err != nil {
		t.Fatal(err)
	}
	ev := handoff.LatestGuestHandoffEvent(h.VMDir)
	if ev == nil || ev.Event != "handoff-safe" || ev.SetupPhase != "ready" {
		t.Fatalf("%+v", ev)
	}
	ready, via := handoff.ProbeInstallHandoffReady(h.VMDir)
	if !ready || via != "guest-push" {
		t.Fatalf("%v %s", ready, via)
	}
}

func TestProbeInstallHandoffViaAgent(t *testing.T) {
	h := startTestHarness(t)
	if err := h.WriteBootstrapReady(); err != nil {
		t.Fatal(err)
	}
	if err := h.WaitReady(10 * time.Second); err != nil {
		t.Fatal(err)
	}
	if err := h.WaitHandoffPush(10 * time.Second); err != nil {
		t.Fatal(err)
	}
	if !GuestReady(h.VMDir, 5*time.Second) {
		t.Fatal("agent_guest_ready")
	}
	ready, via := handoff.ProbeInstallHandoffReady(h.VMDir)
	if !ready || via != "guest-push" {
		t.Fatalf("%v %s", ready, via)
	}
}

func TestProgressJSONLWritten(t *testing.T) {
	h := startTestHarness(t)
	if err := h.WriteBootstrapReady(); err != nil {
		t.Fatal(err)
	}
	if err := h.WaitReady(10 * time.Second); err != nil {
		t.Fatal(err)
	}
	if err := h.WaitHandoffPush(10 * time.Second); err != nil {
		t.Fatal(err)
	}
	progress := filepath.Join(h.VMDir, "artifact-progress", "guest-to-host.jsonl")
	raw, err := os.ReadFile(progress)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, ln := range strings.Split(string(raw), "\n") {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		var row map[string]any
		if err := json.Unmarshal([]byte(ln), &row); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(strings.ToLower(fmt.Sprint(row["message"])), "handoff") {
			found = true
		}
	}
	if !found {
		t.Fatalf("no handoff progress line: %s", raw)
	}
	if _, err := os.Stat(handoff.GuestHandoffJSONLPath(h.VMDir)); err != nil {
		t.Fatal(err)
	}
}

package setup_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/setup"
)

func TestSetupCompleteLogEnvOverride(t *testing.T) {
	dir := t.TempDir()
	setupLog := filepath.Join(dir, "setupcomplete.log")
	if err := os.WriteFile(setupLog, []byte("fenpod-setupcomplete ok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FENPOD_AGENT_SETUPCOMPLETE_LOG", setupLog)

	work := filepath.Join(dir, "work")
	if err := os.MkdirAll(work, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "ready.json"), []byte(`{"ready":true}`), 0o644); err != nil {
		t.Fatal(err)
	}

	st := setup.Inspect(setup.Options{Workdir: work, Profile: "setup"})
	if !st.SetupCompleteOK {
		t.Fatalf("SetupCompleteOK=false")
	}
	if st.SetupPhase != setup.PhaseReady {
		t.Fatalf("phase=%q want ready", st.SetupPhase)
	}
	if !st.HandoffSafe {
		t.Fatalf("expected handoff safe")
	}
}

func TestPostHandoffEventToArtifactServer(t *testing.T) {
	var got []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/fenpod/install-handoff/guest-to-host" {
			http.NotFound(w, r)
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		got = body
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	st := setup.Status{
		SetupPhase:         setup.PhaseReady,
		InstallHandoffHint: "safe",
		HandoffSafe:        true,
	}
	if err := setup.PostHandoffEvent(srv.URL, "handoff-safe", st, "vm-test"); err != nil {
		t.Fatal(err)
	}
	if len(got) == 0 {
		t.Fatal("no body captured")
	}
	var payload map[string]any
	if err := json.Unmarshal(got, &payload); err != nil {
		t.Fatal(err)
	}
	if payload["event"] != "handoff-safe" {
		t.Fatalf("event=%v", payload["event"])
	}
	if payload["setupPhase"] != setup.PhaseReady {
		t.Fatalf("setupPhase=%v", payload["setupPhase"])
	}
}

func TestReporterPushesHandoffSafe(t *testing.T) {
	dir := t.TempDir()
	progressDir := filepath.Join(dir, "progress")
	if err := os.MkdirAll(progressDir, 0o755); err != nil {
		t.Fatal(err)
	}
	handoffPath := filepath.Join(progressDir, "install-handoff-guest.jsonl")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/fenpod/install-handoff/guest-to-host":
			body, err := io.ReadAll(r.Body)
			if err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			f, err := os.OpenFile(handoffPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
			if err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			_, _ = f.Write(append(body, '\n'))
			_ = f.Close()
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"ok":true}`))
		case "/fenpod/progress/guest-to-host":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"ok":true}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	work := filepath.Join(dir, "work")
	if err := os.MkdirAll(work, 0o755); err != nil {
		t.Fatal(err)
	}
	setupLog := filepath.Join(dir, "setupcomplete.log")
	if err := os.WriteFile(setupLog, []byte("fenpod-setupcomplete ok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "ready.json"), []byte(`{"ready":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FENPOD_AGENT_SETUPCOMPLETE_LOG", setupLog)

	rep := setup.NewReporter(
		setup.Options{Workdir: work, Profile: "setup"},
		srv.URL,
		srv.URL+"/fenpod/progress/guest-to-host",
		"vm-test",
		50*time.Millisecond,
	)
	rep.Start()
	defer rep.Stop()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if b, err := os.ReadFile(handoffPath); err == nil && strings.Contains(string(b), "handoff-safe") {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("handoff-safe not written")
}

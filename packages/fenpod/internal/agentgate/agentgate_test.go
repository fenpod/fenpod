package agentgate

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/paths"
)

const testToken = "gate-test-token"

// fakeAgent is a minimal fenpod-agent stand-in. Fields tweak behavior per test.
type fakeAgent struct {
	mu          sync.Mutex
	files       map[string]string
	jobPolls    int
	healthCode  int
	planCode    int
	planBody    string
	jobStatuses []string // returned in order; last repeats
	uiJobsBody  string
	calls       []string
}

func newFakeAgent() *fakeAgent {
	return &fakeAgent{
		files:       map[string]string{},
		healthCode:  200,
		planCode:    202,
		planBody:    `{"jobId":"job-42","status":"queued"}`,
		jobStatuses: []string{"running", "running", "completed"},
		uiJobsBody:  "<html>job job-42 completed</html>",
	}
}

func (f *fakeAgent) handler(t *testing.T) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.calls = append(f.calls, r.Method+" "+r.URL.Path)
		path := r.URL.Path
		switch path {
		case "/v1/health":
			w.WriteHeader(f.healthCode)
			_, _ = io.WriteString(w, `{"ok":true}`)
			return
		case "/v1/info":
			_, _ = io.WriteString(w, `{"version":"1.2.3"}`)
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+testToken {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		body, _ := io.ReadAll(r.Body)
		switch {
		case path == "/ui/":
			_, _ = io.WriteString(w, "<html>ui</html>")
		case path == "/v1/ready":
			_, _ = io.WriteString(w, `{"ready":true,"handoffSafe":true}`)
		case path == "/v1/tasks/windows.service-status":
			_, _ = io.WriteString(w, `{"ok":true,"data":{"status":"Running"}}`)
		case path == "/v1/tasks/artifact.fetch":
			if strings.Contains(string(body), "missing") {
				w.WriteHeader(http.StatusBadGateway)
				_, _ = io.WriteString(w, `{"ok":false,"error":"HTTP 404 from artifact server"}`)
				return
			}
			_, _ = io.WriteString(w, `{"ok": true}`)
		case path == "/v1/tasks/windows.registry-set":
			_, _ = io.WriteString(w, `{"ok":true,"data":{"written":true}}`)
		case path == "/v1/tasks/fenpod.catalog-plan":
			w.WriteHeader(f.planCode)
			_, _ = io.WriteString(w, f.planBody)
		case path == "/v1/tasks/fenpod.guest-provision-check":
			_, _ = io.WriteString(w, `{"ok":true}`)
		case strings.HasPrefix(path, "/v1/jobs/"):
			idx := f.jobPolls
			if idx >= len(f.jobStatuses) {
				idx = len(f.jobStatuses) - 1
			}
			f.jobPolls++
			_ = json.NewEncoder(w).Encode(map[string]any{"jobId": strings.TrimPrefix(path, "/v1/jobs/"), "status": f.jobStatuses[idx]})
		case strings.HasPrefix(path, "/ui/jobs"):
			_, _ = io.WriteString(w, f.uiJobsBody)
		case strings.HasPrefix(path, "/v1/files/"):
			key := strings.TrimPrefix(path, "/v1/files/")
			switch r.Method {
			case http.MethodPut:
				f.files[key] = string(body)
				w.WriteHeader(http.StatusNoContent)
			case http.MethodGet:
				switch {
				case key == "C:/Provisioning/fenpod/fenpod-agent.exe":
					_, _ = io.WriteString(w, "MZ")
				case key == "C:/ProgramData/FenpodAgent/ready.json":
					_, _ = io.WriteString(w, `{ "ready": true }`)
				case strings.HasSuffix(key, "FenpodAgent/logs/agent.log"):
					_, _ = io.WriteString(w, "agent started\nlistening on :8080\n")
				default:
					if v, ok := f.files[key]; ok {
						_, _ = io.WriteString(w, v)
						return
					}
					http.NotFound(w, r)
				}
			default:
				http.Error(w, "method", http.StatusMethodNotAllowed)
			}
		default:
			t.Logf("fake agent: unhandled %s %s", r.Method, path)
			http.NotFound(w, r)
		}
	})
}

type fixture struct {
	repo, evidence, vmDir string
	stdout, stderr        bytes.Buffer
}

func newFixture(t *testing.T, staging bool) *fixture {
	t.Helper()
	t.Setenv("FENPOD_GUEST_DIAGNOSTICS", "")
	t.Setenv("FENPOD_GUEST_LOG_TAIL_LINES", "")
	root := t.TempDir()
	fx := &fixture{
		repo:     filepath.Join(root, "repo"),
		evidence: filepath.Join(root, "evidence"),
		vmDir:    filepath.Join(root, "vm"),
	}
	if staging {
		dir := filepath.Join(fx.repo, paths.WindowsVMRelpath(), "cache", "provisioning-iso-staging")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		for _, n := range []string{"fenpod-agent.exe", "config.json", "token.txt"} {
			if err := os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	return fx
}

func (fx *fixture) writeProgressJSONL(t *testing.T) {
	t.Helper()
	dir := filepath.Join(fx.vmDir, "artifact-progress")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "guest-to-host.jsonl"), []byte(`{"seq":1,"status":"running"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (fx *fixture) options(baseURL, token string) Options {
	return Options{
		VMName:       "gate-vm",
		VMDir:        fx.vmDir,
		BaseURL:      baseURL,
		Token:        token,
		RepoRoot:     fx.repo,
		EvidenceDir:  fx.evidence,
		Stdout:       &fx.stdout,
		Stderr:       &fx.stderr,
		PollInterval: time.Millisecond,
		Now:          func() time.Time { return time.Date(2026, 11, 17, 9, 30, 5, 0, time.UTC) },
		EnsureArtifactHTTP: func(Options) (func(), error) {
			return nil, nil
		},
	}
}

func statuses(res Result) map[string]Check {
	m := map[string]Check{}
	for _, c := range res.Checks {
		m[c.ID] = c
	}
	return m
}

func TestAllGreenWritesScratchGreen(t *testing.T) {
	fx := newFixture(t, true)
	fx.writeProgressJSONL(t)
	fa := newFakeAgent()
	srv := httptest.NewServer(fa.handler(t))
	defer srv.Close()

	opts := fx.options(srv.URL, testToken)
	opts.FromScratch = true
	res, err := Run(opts)
	if err != nil {
		t.Fatal(err)
	}
	if res.ExitCode != 0 {
		t.Fatalf("exit=%d stdout:\n%s", res.ExitCode, fx.stdout.String())
	}
	wantIDs := []string{"G1", "G4", "G4b", "G2", "G3", "G5", "G6", "G7", "G10", "G11", "G9", "G12", "G13", "G8", "G14", "G15"}
	if len(res.Checks) != len(wantIDs) {
		t.Fatalf("checks=%v", res.Checks)
	}
	for i, c := range res.Checks {
		if c.ID != wantIDs[i] || c.Status != "pass" {
			t.Fatalf("check %d = %+v, want %s pass", i, c, wantIDs[i])
		}
	}
	if res.Summary != (Summary{Pass: 16}) {
		t.Fatalf("summary=%+v", res.Summary)
	}
	out := fx.stdout.String()
	for _, want := range []string{
		"PASS G4: GET /v1/health -> 200\n",
		"PASS G15: wrote last-scratch-green.json (scratch G1-G14 green)\n",
		"Evidence written: " + filepath.Join(fx.evidence, "gate-20261117T093005Z.json") + "\n",
		"Summary: {'pass': 16, 'fail': 0, 'manual_or_skip': 0}\n",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("stdout missing %q:\n%s", want, out)
		}
	}
	var green map[string]any
	raw, err := os.ReadFile(filepath.Join(fx.evidence, "last-scratch-green.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &green); err != nil {
		t.Fatal(err)
	}
	if green["from_scratch"] != true || green["gate_json"] != "gate-20261117T093005Z.json" || green["vm_name"] != "gate-vm" ||
		green["note"] != "Agent gate G1-G14 green after QEMU --from-scratch." {
		t.Fatalf("last-scratch-green=%v", green)
	}
	for _, name := range []string{"info-20261117T093005Z.json", "registry-task-20261117T093005Z.json"} {
		if _, err := os.Stat(filepath.Join(fx.evidence, name)); err != nil {
			t.Fatalf("missing evidence %s: %v", name, err)
		}
	}
	var gate struct {
		Stamp   string  `json:"stamp"`
		BaseURL string  `json:"base_url"`
		Summary Summary `json:"summary"`
		Checks  []Check `json:"checks"`
	}
	raw, _ = os.ReadFile(res.EvidencePath)
	if err := json.Unmarshal(raw, &gate); err != nil {
		t.Fatal(err)
	}
	if gate.BaseURL != srv.URL || len(gate.Checks) != 16 || gate.Summary.Pass != 16 {
		t.Fatalf("gate json=%+v", gate)
	}
}

func TestNoTokenRecordsSkips(t *testing.T) {
	fx := newFixture(t, true)
	fa := newFakeAgent()
	srv := httptest.NewServer(fa.handler(t))
	defer srv.Close()

	res, err := Run(fx.options(srv.URL, ""))
	if err != nil {
		t.Fatal(err)
	}
	st := statuses(res)
	for _, id := range []string{"G2", "G3", "G5", "G6", "G7", "G8", "G9", "G10", "G11", "G12", "G13", "G14"} {
		if st[id].Status != "skip" || st[id].Detail != "no agent token" {
			t.Fatalf("%s = %+v", id, st[id])
		}
	}
	if st["G4"].Status != "pass" || st["G4b"].Status != "pass" {
		t.Fatalf("G4/G4b = %+v %+v", st["G4"], st["G4b"])
	}
	// Skips are not passes, so G15 fails (Python parity) and the run exits 1.
	if st["G15"].Status != "fail" || res.ExitCode != 1 {
		t.Fatalf("G15=%+v exit=%d", st["G15"], res.ExitCode)
	}
	if res.Summary != (Summary{Pass: 3, Fail: 1, ManualOrSkip: 12}) {
		t.Fatalf("summary=%+v", res.Summary)
	}
	if !strings.Contains(fx.stdout.String(), "SKIP G2: no agent token\n") {
		t.Fatalf("stdout:\n%s", fx.stdout.String())
	}
	if _, err := os.Stat(filepath.Join(fx.evidence, "last-scratch-green.json")); !os.IsNotExist(err) {
		t.Fatalf("last-scratch-green.json should not exist: %v", err)
	}
	for _, c := range fa.calls {
		if !strings.HasPrefix(c, "GET /v1/health") && !strings.HasPrefix(c, "GET /v1/info") {
			t.Fatalf("unexpected agent call without token: %s", c)
		}
	}
}

func TestFailingEndpointExitsOne(t *testing.T) {
	fx := newFixture(t, true)
	fx.writeProgressJSONL(t)
	fa := newFakeAgent()
	fa.healthCode = 503
	srv := httptest.NewServer(fa.handler(t))
	defer srv.Close()

	res, err := Run(fx.options(srv.URL, testToken))
	if err != nil {
		t.Fatal(err)
	}
	st := statuses(res)
	if st["G4"].Status != "fail" || st["G4"].Detail != "GET /v1/health -> 503" {
		t.Fatalf("G4=%+v", st["G4"])
	}
	if st["G15"].Status != "fail" || res.ExitCode != 1 || res.Summary.Fail != 2 {
		t.Fatalf("G15=%+v exit=%d summary=%+v", st["G15"], res.ExitCode, res.Summary)
	}
	if !strings.Contains(fx.stdout.String(), "FAIL G4: GET /v1/health -> 503\n") {
		t.Fatalf("stdout:\n%s", fx.stdout.String())
	}
}

func TestPreviousScratchGreenKeepsG15(t *testing.T) {
	fx := newFixture(t, false) // G1 manual -> core not green
	fx.writeProgressJSONL(t)
	if err := os.MkdirAll(fx.evidence, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fx.evidence, "last-scratch-green.json"), []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(newFakeAgent().handler(t))
	defer srv.Close()
	res, err := Run(fx.options(srv.URL, testToken))
	if err != nil {
		t.Fatal(err)
	}
	st := statuses(res)
	if st["G1"].Status != "manual" || !strings.Contains(st["G1"].Detail, "staging missing ['fenpod-agent.exe', 'config.json', 'token.txt']") {
		t.Fatalf("G1=%+v", st["G1"])
	}
	if st["G15"].Status != "pass" || st["G15"].Detail != "last-scratch-green present (last-scratch-green.json)" {
		t.Fatalf("G15=%+v", st["G15"])
	}
	if res.ExitCode != 0 || res.Summary.ManualOrSkip != 1 {
		t.Fatalf("exit=%d summary=%+v", res.ExitCode, res.Summary)
	}
}

func TestCatalogPlanJobPolling(t *testing.T) {
	cases := []struct {
		name     string
		mutate   func(*fakeAgent)
		g11, g9  string
		g11Want  string
		minPolls int
	}{
		{
			name:     "async completes after polling",
			mutate:   func(*fakeAgent) {},
			g11:      "pass",
			g9:       "pass",
			g11Want:  "catalog-plan empty steps job=job-42 status=completed",
			minPolls: 3,
		},
		{
			name:     "async job fails",
			mutate:   func(f *fakeAgent) { f.jobStatuses = []string{"running", "failed"} },
			g11:      "fail",
			g9:       "fail",
			g11Want:  "catalog-plan empty steps job=job-42 status=failed",
			minPolls: 2,
		},
		{
			name:    "never finishes",
			mutate:  func(f *fakeAgent) { f.jobStatuses = []string{"running"} },
			g11:     "fail",
			g9:      "fail",
			g11Want: "catalog-plan empty steps job=job-42 status=running",
			// PollAttempts is 60.
			minPolls: 60,
		},
		{
			name:    "sync without jobId",
			mutate:  func(f *fakeAgent) { f.planCode = 200; f.planBody = `{"ok":true}` },
			g11:     "pass",
			g9:      "fail",
			g11Want: "catalog-plan sync/async ok (200)",
		},
		{
			name:    "ui/jobs fallback lacks job",
			mutate:  func(f *fakeAgent) { f.uiJobsBody = "" },
			g11:     "pass",
			g9:      "fail",
			g11Want: "catalog-plan empty steps job=job-42 status=completed",
		},
		{
			name:    "catalog-plan rejected",
			mutate:  func(f *fakeAgent) { f.planCode = 500; f.planBody = "boom" },
			g11:     "fail",
			g9:      "fail",
			g11Want: "catalog-plan -> 500",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fx := newFixture(t, true)
			fx.writeProgressJSONL(t)
			fa := newFakeAgent()
			tc.mutate(fa)
			srv := httptest.NewServer(fa.handler(t))
			defer srv.Close()
			res, err := Run(fx.options(srv.URL, testToken))
			if err != nil {
				t.Fatal(err)
			}
			st := statuses(res)
			if st["G11"].Status != tc.g11 || st["G11"].Detail != tc.g11Want {
				t.Fatalf("G11=%+v", st["G11"])
			}
			if st["G9"].Status != tc.g9 {
				t.Fatalf("G9=%+v", st["G9"])
			}
			if fa.jobPolls < tc.minPolls {
				t.Fatalf("jobPolls=%d want >= %d", fa.jobPolls, tc.minPolls)
			}
			if tc.minPolls > 0 && tc.minPolls < 60 && fa.jobPolls != tc.minPolls {
				t.Fatalf("polling did not stop at terminal status: polls=%d", fa.jobPolls)
			}
		})
	}
}

func TestG8AcceptsPythonAccessLog(t *testing.T) {
	fx := newFixture(t, true)
	if err := os.MkdirAll(fx.vmDir, 0o755); err != nil {
		t.Fatal(err)
	}
	logLine := `10.0.2.15 - - [17/Nov/2026 09:30:05] "POST /fenpod/progress/guest-to-host HTTP/1.1" 200 -` + "\n"
	if err := os.WriteFile(filepath.Join(fx.vmDir, "artifact-http.log"), []byte(logLine), 0o644); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(newFakeAgent().handler(t))
	defer srv.Close()
	res, err := Run(fx.options(srv.URL, testToken))
	if err != nil {
		t.Fatal(err)
	}
	if g8 := statuses(res)["G8"]; g8.Status != "pass" || !strings.Contains(g8.Detail, "artifact-http.log has POST /fenpod/progress 200") {
		t.Fatalf("G8=%+v", g8)
	}
}

func TestG8AcceptsWorkspaceProgress(t *testing.T) {
	fx := newFixture(t, true)
	ws := t.TempDir()
	prog := filepath.Join(ws, ".fenpod", "progress")
	if err := os.MkdirAll(prog, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(prog, "guest-to-host.jsonl"), []byte(`{"event":"step"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(newFakeAgent().handler(t))
	defer srv.Close()
	o := fx.options(srv.URL, testToken)
	o.Workspace = ws
	res, err := Run(o)
	if err != nil {
		t.Fatal(err)
	}
	if g8 := statuses(res)["G8"]; g8.Status != "pass" || !strings.Contains(g8.Detail, prog) {
		t.Fatalf("G8=%+v", g8)
	}
}

func TestG8AndG14FailWithoutEvidence(t *testing.T) {
	fx := newFixture(t, true)
	fa := newFakeAgent()
	h := fa.handler(t)
	// No guest log content: every agent.log read 404s.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/logs/") {
			http.NotFound(w, r)
			return
		}
		h.ServeHTTP(w, r)
	}))
	defer srv.Close()
	res, err := Run(fx.options(srv.URL, testToken))
	if err != nil {
		t.Fatal(err)
	}
	st := statuses(res)
	if st["G8"].Status != "fail" || st["G8"].Detail != "No progress POSTs in artifact-http.log — run project up --apply-guest" {
		t.Fatalf("G8=%+v", st["G8"])
	}
	if st["G14"].Status != "fail" || st["G14"].Detail != "induced fetch HTTP 502; /ui/=True log_tail=False" {
		t.Fatalf("G14=%+v", st["G14"])
	}
	if res.ExitCode != 1 {
		t.Fatalf("exit=%d", res.ExitCode)
	}
}

func TestEnsureArtifactHTTPWarningDoesNotAbort(t *testing.T) {
	fx := newFixture(t, true)
	fx.writeProgressJSONL(t)
	srv := httptest.NewServer(newFakeAgent().handler(t))
	defer srv.Close()
	opts := fx.options(srv.URL, testToken)
	stopped := false
	opts.EnsureArtifactHTTP = func(Options) (func(), error) {
		return func() { stopped = true }, io.ErrUnexpectedEOF
	}
	res, err := Run(opts)
	if err != nil {
		t.Fatal(err)
	}
	if res.ExitCode != 0 || !stopped || !strings.Contains(fx.stderr.String(), "WARN artifact HTTP not started for VM gate-vm") {
		t.Fatalf("exit=%d stopped=%v stderr=%s", res.ExitCode, stopped, fx.stderr.String())
	}
}

func TestOptionsFromEnv(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	vmDir := filepath.Join(home, ".fenpod", "qemu", "vm1", ".fenpod")
	if err := os.MkdirAll(vmDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(vmDir, "agent-token.txt"), []byte("file-token\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FENPOD_AGENT_TOKEN", "")
	t.Setenv("FENPOD_AGENT_HOST", "10.1.2.3")
	t.Setenv("FENPOD_AGENT_HOST_PORT", "19090")
	t.Setenv("FENPOD_GATE_FROM_SCRATCH", " Yes ")
	t.Setenv("AGENT_GATE_EVIDENCE_DIR", "")
	t.Setenv("FENPOD_PROJECT_DIR", "/ws/proj")
	o, err := OptionsFromEnv("vm1", false, "/repo", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if o.BaseURL != "http://10.1.2.3:19090" || o.Token != "file-token" || !o.FromScratch ||
		o.EvidenceDir != filepath.Join("/repo", ".cache", "fenpod", "agent-gate-evidence") ||
		o.VMDir != filepath.Join(home, ".fenpod", "qemu", "vm1") || o.HarnessRoot != "/repo" || o.Workspace != "/ws/proj" {
		t.Fatalf("opts=%+v", o)
	}
	t.Setenv("FENPOD_AGENT_TOKEN", " env-token ")
	t.Setenv("AGENT_GATE_EVIDENCE_DIR", "/ev")
	o, err = OptionsFromEnv("", false, "/repo", "", "/explicit")
	if err != nil {
		t.Fatal(err)
	}
	if o.Token != "env-token" || o.VMDir != "" || o.EvidenceDir != "/ev" || o.Workspace != "/explicit" {
		t.Fatalf("opts=%+v", o)
	}
}

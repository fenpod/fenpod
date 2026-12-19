// Package agentgate implements the §18.2 agent gate checklist (G1–G15 + G4b) and
// writes evidence JSON. Go port of scripts/agent_gate_checklist.py.
package agentgate

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/fenpod/fenpod/packages/fenpod/internal/agent"
	"github.com/fenpod/fenpod/packages/fenpod/internal/artifact"
	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
	"github.com/fenpod/fenpod/packages/fenpod/internal/observability"
	"github.com/fenpod/fenpod/packages/fenpod/internal/paths"
)

// DefaultRequestTimeout matches the Python _req default (20 s).
const DefaultRequestTimeout = 20 * time.Second

// Check is one recorded gate result.
type Check struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}

// Summary counts check outcomes (Python dict key order preserved via struct order).
type Summary struct {
	Pass         int `json:"pass"`
	Fail         int `json:"fail"`
	ManualOrSkip int `json:"manual_or_skip"`
}

// String mirrors Python's repr of the summary dict.
func (s Summary) String() string {
	return fmt.Sprintf("{'pass': %d, 'fail': %d, 'manual_or_skip': %d}", s.Pass, s.Fail, s.ManualOrSkip)
}

// Options configures one checklist run. Use OptionsFromEnv for CLI defaults.
type Options struct {
	VMName      string
	VMDir       string // resolved ~/.fenpod/qemu/<vm>; "" when no --vm-name
	Workspace   string // project workspace (--project / FENPOD_PROJECT_DIR); "" when unknown
	FromScratch bool
	BaseURL     string // http://host:port of the guest agent
	Token       string
	RepoRoot    string // for G1 provisioning paths
	HarnessRoot string // for G14 failure report (defaults to RepoRoot)
	EvidenceDir string

	Stdout io.Writer
	Stderr io.Writer

	RequestTimeout time.Duration
	PollInterval   time.Duration // catalog-plan job polling (default 0.5 s)
	PollAttempts   int           // default 60
	Now            func() time.Time

	// EnsureArtifactHTTP is invoked once when VMName is set (Python
	// ensure_artifact_http_for_vm). A returned error is reported as a warning only.
	// The returned stop func (may be nil) runs when the checklist finishes.
	EnsureArtifactHTTP func(o Options) (stop func(), err error)
}

// Result is the outcome of Run.
type Result struct {
	Stamp        string
	Checks       []Check
	Summary      Summary
	EvidencePath string
	ExitCode     int
}

// OptionsFromEnv builds Options using the same env vars as the Python script:
// VM_NAME (caller handles flag default), FENPOD_AGENT_HOST, FENPOD_AGENT_HOST_PORT,
// FENPOD_AGENT_TOKEN, FENPOD_GATE_FROM_SCRATCH, AGENT_GATE_EVIDENCE_DIR.
// The agent token is only read (never created).
func OptionsFromEnv(vmName string, fromScratch bool, repoRoot, harnessRoot, workspace string) (Options, error) {
	fs := strings.ToLower(strings.TrimSpace(os.Getenv("FENPOD_GATE_FROM_SCRATCH")))
	if fs == "1" || fs == "true" || fs == "yes" {
		fromScratch = true
	}
	host := envOr("FENPOD_AGENT_HOST", "127.0.0.1")
	port := envOr("FENPOD_AGENT_HOST_PORT", "18080")
	if harnessRoot == "" {
		harnessRoot = repoRoot
	}
	evidence := os.Getenv("AGENT_GATE_EVIDENCE_DIR")
	if evidence == "" {
		evidence = filepath.Join(repoRoot, ".cache", "fenpod", "agent-gate-evidence")
	}
	o := Options{
		VMName:             vmName,
		FromScratch:        fromScratch,
		BaseURL:            "http://" + host + ":" + port,
		Token:              strings.TrimSpace(os.Getenv("FENPOD_AGENT_TOKEN")),
		RepoRoot:           repoRoot,
		HarnessRoot:        harnessRoot,
		EvidenceDir:        evidence,
		EnsureArtifactHTTP: EnsureArtifactHTTPForVM,
	}
	if workspace == "" {
		workspace = strings.TrimSpace(os.Getenv("FENPOD_PROJECT_DIR"))
	}
	if workspace != "" {
		if abs, err := filepath.Abs(workspace); err == nil {
			o.Workspace = abs
		}
	}
	if vmName != "" {
		vmDir, err := paths.QemuVMDir(vmName)
		if err != nil {
			return o, err
		}
		o.VMDir = vmDir
		if o.Token == "" {
			o.Token = agent.LoadTokenFromVMDir(vmDir)
		}
	}
	return o, nil
}

// envOr mirrors os.environ.get(key, default): an unset variable yields the default.
func envOr(key, def string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return def
}

// EnsureArtifactHTTPForVM starts (or reuses) the in-process artifact HTTP server
// with the VM's artifact-progress directory as progress root.
//
// Difference from Python: ensure_artifact_http_for_vm spawned a detached worker that
// outlived the script; the Go server is in-process and stops when the checklist
// returns. That covers G7/G14 (fetches issued during the run). G8 inspects
// evidence written by earlier runs, so it is unaffected.
func EnsureArtifactHTTPForVM(o Options) (func(), error) {
	if !env.ArtifactHTTPEnabled() {
		return nil, nil
	}
	if o.HarnessRoot == "" {
		return nil, fmt.Errorf("harness root unknown")
	}
	roots := artifact.Roots{
		HarnessRoot: o.HarnessRoot,
		ProgressDir: filepath.Join(o.VMDir, "artifact-progress"),
	}
	if o.Workspace != "" {
		// Same roots as guest apply (internal/executor/apply/artifact_http.go).
		roots.WorkspaceRoot = o.Workspace
		roots.ProgressDir = filepath.Join(o.Workspace, ".fenpod", "progress")
	}
	release, res, err := artifact.Acquire(roots)
	if err != nil {
		return nil, err
	}
	fmt.Fprintf(o.Stderr, "Artifact HTTP server listening on :%d (guest: http://%s:%d/health)\n",
		res.Port, env.ArtifactHTTPGuestHost(), res.Port)
	return release, nil
}

type runner struct {
	o      Options
	client *http.Client
	checks []Check
}

func (r *runner) record(id, status, detail string) {
	r.checks = append(r.checks, Check{ID: id, Status: status, Detail: detail})
	fmt.Fprintf(r.o.Stdout, "%s %s: %s\n", strings.ToUpper(status), id, detail)
}

// req mirrors Python _req: returns (body, status); status 0 + error text on transport errors.
func (r *runner) req(method, path string, data *string) (string, int) {
	var body io.Reader
	if data != nil {
		body = bytes.NewReader([]byte(*data))
	}
	request, err := http.NewRequest(method, r.o.BaseURL+path, body)
	if err != nil {
		return err.Error(), 0
	}
	if r.o.Token != "" {
		request.Header.Set("Authorization", "Bearer "+r.o.Token)
	}
	if data != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	resp, err := r.client.Do(request)
	if err != nil {
		return err.Error(), 0
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return strings.ToValidUTF8(string(raw), "\uFFFD"), resp.StatusCode
}

func strp(s string) *string { return &s }

func mustJSON(v any) string {
	raw, _ := json.Marshal(v)
	return string(raw)
}

// headRunes is Python s[:n] (character-based).
func headRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

func compactLower(s string) string {
	return strings.ToLower(strings.ReplaceAll(s, " ", ""))
}

// jsonField returns str(obj.get(key) or "") for a JSON object body; "" otherwise.
func jsonField(text, key string) string {
	var m map[string]any
	if err := json.Unmarshal([]byte(text), &m); err != nil {
		return ""
	}
	switch v := m[key].(type) {
	case string:
		return v
	case float64:
		if v == 0 {
			return ""
		}
		return strconv.FormatFloat(v, 'f', -1, 64)
	case bool:
		if v {
			return "True"
		}
	}
	return ""
}

// jsonTruthy returns bool(obj.get(key)) with Python truthiness.
func jsonTruthy(text, key string) bool {
	var m map[string]any
	if err := json.Unmarshal([]byte(text), &m); err != nil {
		return false
	}
	switch v := m[key].(type) {
	case bool:
		return v
	case float64:
		return v != 0
	case string:
		return v != ""
	case []any:
		return len(v) > 0
	case map[string]any:
		return len(v) > 0
	}
	return false
}

func isFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular()
}

func passIf(ok bool) string {
	if ok {
		return "pass"
	}
	return "fail"
}

func pyBool(b bool) string {
	if b {
		return "True"
	}
	return "False"
}

func checkG1(repoRoot string) (string, string) {
	cache := filepath.Join(repoRoot, paths.WindowsVMRelpath(), "cache")
	staging := filepath.Join(cache, "provisioning-iso-staging")
	needed := []string{"fenpod-agent.exe", "config.json", "token.txt"}
	var missing []string
	for _, n := range needed {
		if !isFile(filepath.Join(staging, n)) {
			missing = append(missing, n)
		}
	}
	if len(missing) == 0 {
		return "pass", "staging has " + strings.Join(needed, ", ")
	}
	// Python's "ISO present and not missing" branch is unreachable here and omitted.
	if isFile(filepath.Join(cache, "fenpod-provisioning.iso")) {
		return "manual", fmt.Sprintf("ISO present but staging missing %s — confirm ISO listing", pyList(missing))
	}
	return "manual", fmt.Sprintf("staging missing %s; no cached provisioning ISO", pyList(missing))
}

// pyList renders a []string like Python's list repr.
func pyList(items []string) string {
	quoted := make([]string, len(items))
	for i, s := range items {
		quoted[i] = "'" + s + "'"
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}

// Run executes the checklist, writes evidence files and returns the result.
// Result.ExitCode is 1 when any check failed (Python main() return value).
func Run(o Options) (Result, error) {
	if o.Stdout == nil {
		o.Stdout = os.Stdout
	}
	if o.Stderr == nil {
		o.Stderr = os.Stderr
	}
	if o.RequestTimeout <= 0 {
		o.RequestTimeout = DefaultRequestTimeout
	}
	if o.PollInterval <= 0 {
		o.PollInterval = 500 * time.Millisecond
	}
	if o.PollAttempts <= 0 {
		o.PollAttempts = 60
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.HarnessRoot == "" {
		o.HarnessRoot = o.RepoRoot
	}
	if o.EvidenceDir == "" {
		return Result{}, fmt.Errorf("evidence directory not set")
	}
	stamp := o.Now().UTC().Format("20060102T150405Z")
	if err := os.MkdirAll(o.EvidenceDir, 0o755); err != nil {
		return Result{}, err
	}

	if o.VMName != "" && o.EnsureArtifactHTTP != nil {
		stop, err := o.EnsureArtifactHTTP(o)
		if err != nil {
			fmt.Fprintf(o.Stderr, "WARN artifact HTTP not started for VM %s: %v (G7/G14 may fail)\n", o.VMName, err)
		}
		if stop != nil {
			defer stop()
		}
	}

	r := &runner{o: o, client: &http.Client{Timeout: o.RequestTimeout}}
	writeEvidence := func(name, text string) {
		if err := os.WriteFile(filepath.Join(o.EvidenceDir, name), []byte(text), 0o644); err != nil {
			fmt.Fprintf(o.Stderr, "WARN could not write %s: %v\n", name, err)
		}
	}

	g1s, g1d := checkG1(o.RepoRoot)
	r.record("G1", g1s, g1d)

	_, code := r.req("GET", "/v1/health", nil)
	r.record("G4", passIf(code == 200), fmt.Sprintf("GET /v1/health -> %d", code))

	text, code := r.req("GET", "/v1/info", nil)
	if code == 200 {
		r.record("G4b", "pass", "/v1/info ok")
		writeEvidence("info-"+stamp+".json", text)
	} else {
		r.record("G4b", "fail", fmt.Sprintf("/v1/info -> %d", code))
	}

	if o.Token != "" {
		r.tokenChecks(stamp, writeEvidence)
	} else {
		for _, id := range []string{"G2", "G3", "G5", "G6", "G7", "G8", "G9", "G10", "G11", "G12", "G13", "G14"} {
			r.record(id, "skip", "no agent token")
		}
	}

	coreFail := false
	for _, c := range r.checks {
		if isCoreID(c.ID) && c.Status != "pass" {
			coreFail = true
			break
		}
	}
	scratchGreen := filepath.Join(o.EvidenceDir, "last-scratch-green.json")
	switch {
	case !coreFail:
		note := "Agent gate G1-G14 green on live VM (not a scratch sign-off)."
		kind := "live"
		if o.FromScratch {
			note = "Agent gate G1-G14 green after QEMU --from-scratch."
			kind = "scratch"
		}
		payload := struct {
			Stamp       string `json:"stamp"`
			VMName      string `json:"vm_name"`
			FromScratch bool   `json:"from_scratch"`
			Note        string `json:"note"`
			GateJSON    string `json:"gate_json"`
		}{stamp, o.VMName, o.FromScratch, note, "gate-" + stamp + ".json"}
		if err := writeJSONFile(scratchGreen, payload); err != nil {
			return Result{}, err
		}
		r.record("G15", "pass", fmt.Sprintf("wrote %s (%s G1-G14 green)", filepath.Base(scratchGreen), kind))
	case isFile(scratchGreen):
		r.record("G15", "pass", fmt.Sprintf("last-scratch-green present (%s)", filepath.Base(scratchGreen)))
	default:
		r.record("G15", "fail", "G1-G14 not all pass; last-scratch-green.json not written")
	}

	var sum Summary
	for _, c := range r.checks {
		switch c.Status {
		case "pass":
			sum.Pass++
		case "fail":
			sum.Fail++
		case "manual", "skip":
			sum.ManualOrSkip++
		}
	}
	out := filepath.Join(o.EvidenceDir, "gate-"+stamp+".json")
	gate := struct {
		Stamp   string  `json:"stamp"`
		BaseURL string  `json:"base_url"`
		VMName  string  `json:"vm_name"`
		Summary Summary `json:"summary"`
		Checks  []Check `json:"checks"`
	}{stamp, o.BaseURL, o.VMName, sum, r.checks}
	if err := writeJSONFile(out, gate); err != nil {
		return Result{}, err
	}
	fmt.Fprintf(o.Stdout, "Evidence written: %s\n", out)
	fmt.Fprintf(o.Stdout, "Summary: %s\n", sum)
	res := Result{Stamp: stamp, Checks: r.checks, Summary: sum, EvidencePath: out}
	if sum.Fail > 0 {
		res.ExitCode = 1
	}
	return res, nil
}

func isCoreID(id string) bool {
	if id == "G4b" {
		return true
	}
	if !strings.HasPrefix(id, "G") {
		return false
	}
	n, err := strconv.Atoi(id[1:])
	return err == nil && n >= 1 && n <= 14
}

func writeJSONFile(path string, v any) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

func (r *runner) tokenChecks(stamp string, writeEvidence func(name, text string)) {
	_, g2 := r.req("GET", "/v1/files/C%3A/Provisioning/fenpod/fenpod-agent.exe", nil)
	r.record("G2", passIf(g2 == 200), fmt.Sprintf("GET C:/Provisioning/fenpod/fenpod-agent.exe -> %d", g2))

	svcText, svcCode := r.req("POST", "/v1/tasks/windows.service-status",
		strp(mustJSON(map[string]any{"payload": map[string]any{"name": "FenpodAgent"}})))
	running := svcCode == 200 && strings.Contains(strings.ToUpper(svcText), "RUNNING")
	r.record("G3", passIf(running), fmt.Sprintf("service-status -> %d %s", svcCode, headRunes(svcText, 120)))

	_, uiCode := r.req("GET", "/ui/", nil)
	r.record("G5", passIf(uiCode == 200), fmt.Sprintf("GET /ui/ -> %d", uiCode))

	fpath := "/v1/files/C%3A/ProgramData/FenpodAgent/gate/gate-" + stamp + ".txt"
	body := "fenpod-gate-" + stamp
	_, putCode := r.req("PUT", fpath, strp(body))
	got, getCode := r.req("GET", fpath, nil)
	if (putCode == 200 || putCode == 201 || putCode == 204) && getCode == 200 && strings.TrimSpace(got) == body {
		r.record("G6", "pass", "file PUT+GET round-trip")
	} else {
		r.record("G6", "fail", fmt.Sprintf("file API put=%d get=%d", putCode, getCode))
	}

	fetchText, fetchCode := r.req("POST", "/v1/tasks/artifact.fetch", strp(mustJSON(map[string]any{
		"payload": map[string]any{
			"url":  artifact.ArtifactHTTPBaseURL() + "/health",
			"dest": `C:\ProgramData\FenpodAgent\gate\artifact-health-` + stamp + ".txt",
		},
	})))
	if fetchCode == 200 && strings.Contains(compactLower(fetchText), `"ok":true`) {
		r.record("G7", "pass", "artifact.fetch from "+artifact.ArtifactHTTPBaseURL()+" ok")
	} else {
		r.record("G7", "fail", fmt.Sprintf("artifact.fetch -> %d %s", fetchCode, headRunes(fetchText, 160)))
	}

	regText, regCode := r.req("POST", "/v1/tasks/windows.registry-set", strp(mustJSON(map[string]any{
		"payload": map[string]any{
			"key":   `HKLM:\SOFTWARE\Fenpod\Gate`,
			"name":  "Check",
			"type":  "dword",
			"value": 1,
		},
	})))
	if regCode == 200 {
		r.record("G10", "pass", "windows.registry-set ok")
		writeEvidence("registry-task-"+stamp+".json", regText)
	} else {
		r.record("G10", "fail", fmt.Sprintf("registry-set -> %d", regCode))
	}

	r.catalogPlanChecks()

	readyText, readyFileCode := r.req("GET", "/v1/files/C%3A/ProgramData/FenpodAgent/ready.json", nil)
	provText, provCode := r.req("POST", "/v1/tasks/fenpod.guest-provision-check", strp("{}"))
	readyOK := readyFileCode == 200 && strings.Contains(compactLower(readyText), `"ready":true`)
	provOK := provCode == 200 && strings.Contains(compactLower(provText), `"ok":true`)
	r.record("G12", passIf(readyOK && provOK), fmt.Sprintf("ready.json=%d provision-check=%d", readyFileCode, provCode))

	readyAPI, readyAPICode := r.req("GET", "/v1/ready", nil)
	handoff := readyAPICode == 200 && jsonTruthy(readyAPI, "handoffSafe")
	r.record("G13", passIf(readyAPICode == 200 && handoff),
		fmt.Sprintf("/v1/ready -> %d handoffSafe=%s", readyAPICode, pyBool(handoff)))

	r.checkG8()
	r.checkG14()
}

func (r *runner) catalogPlanChecks() {
	planText, planCode := r.req("POST", "/v1/tasks/fenpod.catalog-plan", strp(mustJSON(map[string]any{
		"payload": map[string]any{"plan": map[string]any{"version": 1, "role": "guest", "steps": []any{}}},
	})))
	if planCode != 200 && planCode != 202 {
		r.record("G11", "fail", fmt.Sprintf("catalog-plan -> %d", planCode))
		r.record("G9", "fail", "no async job (catalog-plan failed)")
		return
	}
	jobID := jsonField(planText, "jobId")
	if jobID == "" {
		r.record("G11", "pass", fmt.Sprintf("catalog-plan sync/async ok (%d)", planCode))
		r.record("G9", "fail", "catalog-plan did not return jobId")
		return
	}
	status := ""
poll:
	for i := 0; i < r.o.PollAttempts; i++ {
		jtext, jcode := r.req("GET", "/v1/jobs/"+jobID, nil)
		if jcode == 200 {
			status = jsonField(jtext, "status")
			switch strings.ToLower(status) {
			case "complete", "completed", "failed", "error":
				break poll
			}
		}
		time.Sleep(r.o.PollInterval)
	}
	ls := strings.ToLower(status)
	complete := ls == "complete" || ls == "completed"
	shown := status
	if shown == "" {
		shown = "unknown"
	}
	r.record("G11", passIf(complete), fmt.Sprintf("catalog-plan empty steps job=%s status=%s", jobID, shown))

	uiJobs, uiJobsCode := r.req("GET", "/ui/jobs/"+jobID, nil)
	if uiJobs == "" {
		uiJobs, uiJobsCode = r.req("GET", "/ui/jobs", nil)
	}
	g9 := complete && uiJobsCode == 200 && strings.Contains(uiJobs, jobID)
	r.record("G9", passIf(g9), fmt.Sprintf("async job %s status=%s ui/jobs=%d", jobID, status, uiJobsCode))
}

// checkG8 looks for evidence that the guest POSTed progress to artifact HTTP.
//
// Python read <vmDir>/artifact-http.log for "POST /fenpod/progress" and " 200 ".
// The Go artifact server (internal/artifact/server.go) keeps no access log; it
// appends each accepted (HTTP 200) guest progress POST to guest-to-host.jsonl in its
// progress dir: <workspace>/.fenpod/progress during guest apply, or
// <vmDir>/artifact-progress for VM-only runs. Any of these sources is accepted.
func (r *runner) checkG8() {
	if r.o.Workspace != "" {
		jsonl := filepath.Join(r.o.Workspace, ".fenpod", "progress", observability.GuestToHostJSONL)
		if raw, err := os.ReadFile(jsonl); err == nil && strings.TrimSpace(string(raw)) != "" {
			r.record("G8", "pass", fmt.Sprintf("artifact HTTP accepted POST /fenpod/progress (%s)", jsonl))
			return
		}
	}
	if r.o.VMDir != "" {
		logPath := filepath.Join(r.o.VMDir, "artifact-http.log")
		if raw, err := os.ReadFile(logPath); err == nil {
			txt := string(raw)
			if strings.Contains(txt, "POST /fenpod/progress") && strings.Contains(txt, " 200 ") {
				r.record("G8", "pass", fmt.Sprintf("artifact-http.log has POST /fenpod/progress 200 (%s)", logPath))
				return
			}
		}
		jsonl := filepath.Join(r.o.VMDir, "artifact-progress", observability.GuestToHostJSONL)
		if raw, err := os.ReadFile(jsonl); err == nil && strings.TrimSpace(string(raw)) != "" {
			r.record("G8", "pass", fmt.Sprintf("artifact HTTP accepted POST /fenpod/progress (%s)", jsonl))
			return
		}
	}
	r.record("G8", "fail", "No progress POSTs in artifact-http.log — run project up --apply-guest")
}

// checkG14 induces a catalog fetch failure and checks the failure report is actionable.
//
// Differences from Python:
//   - Python only pulled guest logs when <vmDir>/launch-spec.json existed (guestcontrol
//     needed VM credentials). observability.EmitGuestFailureDiagnostics reads logs via
//     the agent file API, so it runs whenever a token is available.
//   - Python's log_tail also passed when the rendered text merely contained
//     "guest log" (which its feedback section headers always did). Here log_tail
//     requires actual guest log content from the agent ("guest-logs" section).
func (r *runner) checkG14() {
	badFetch, badCode := r.req("POST", "/v1/tasks/artifact.fetch", strp(mustJSON(map[string]any{
		"payload": map[string]any{
			"url":  artifact.ArtifactHTTPBaseURL() + "/harness/fenpod-gate-missing.bin",
			"dest": `C:\ProgramData\FenpodAgent\gate\missing.bin`,
		},
	})))
	lines := observability.FormatOperationFailure(observability.FailureReport{
		Headline:             "gate induced catalog fetch failure",
		Errors:               []string{fmt.Sprintf("artifact.fetch HTTP %d: %s", badCode, headRunes(badFetch, 300))},
		HarnessRoot:          r.o.HarnessRoot,
		IncludeGuestLogHints: true,
	})
	client := &agent.Client{BaseURL: r.o.BaseURL, Token: r.o.Token, Timeout: r.o.RequestTimeout}
	fb := observability.EmitGuestFailureDiagnostics("gate G14 induced failure", client, r.o.VMDir, nil, r.o.HarnessRoot)
	lines = append(lines, observability.FormatGuestFeedbackHints(fb)...)
	guestLogs := strings.TrimSpace(fb.Sections["guest-logs"])
	if guestLogs != "" {
		lines = append(lines, "Guest logs:", guestLogs)
	}
	rendered := strings.Join(lines, "\n")
	hasUI := strings.Contains(rendered, "/ui/")
	hasTail := guestLogs != "" && guestLogs != "(file missing)"
	r.record("G14", passIf(hasUI && hasTail),
		fmt.Sprintf("induced fetch HTTP %d; /ui/=%s log_tail=%s", badCode, pyBool(hasUI), pyBool(hasTail)))
}

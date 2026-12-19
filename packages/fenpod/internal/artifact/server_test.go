package artifact

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-core/transfer"
)

func TestHostPathToHTTPURLHarness(t *testing.T) {
	harness := t.TempDir()
	f := filepath.Join(harness, "packages", "windows-vm", "foo.ps1")
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FENPOD_ARTIFACT_HTTP_PORT", "18765")
	t.Setenv("FENPOD_ARTIFACT_HTTP_GUEST_HOST", "10.0.2.2")
	url := HostPathToHTTPURL(f, harness, "")
	want := "http://10.0.2.2:18765/harness/packages/windows-vm/foo.ps1"
	if url != want {
		t.Fatalf("got %q want %q", url, want)
	}
}

func startTestServer(t *testing.T, roots Roots) *Server {
	t.Helper()
	s, err := NewServer(0, roots)
	if err != nil {
		t.Fatal(err)
	}
	s.Start()
	t.Cleanup(s.Stop)
	time.Sleep(20 * time.Millisecond)
	return s
}

func TestHealthEndpoint(t *testing.T) {
	harness := t.TempDir()
	s := startTestServer(t, Roots{HarnessRoot: harness})
	resp, err := http.Get("http://127.0.0.1:" + strconv.Itoa(s.Port()) + "/health")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body["ok"] != true {
		t.Fatalf("%v", body)
	}
}

func TestServeHarnessFile(t *testing.T) {
	harness := t.TempDir()
	f := filepath.Join(harness, "readme.txt")
	if err := os.WriteFile(f, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := startTestServer(t, Roots{HarnessRoot: harness})
	resp, err := http.Get("http://127.0.0.1:" + strconv.Itoa(s.Port()) + "/harness/readme.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	got, _ := io.ReadAll(resp.Body)
	if string(got) != "hello" {
		t.Fatalf("%q", got)
	}
}

func TestServeWorkspaceFile(t *testing.T) {
	harness := t.TempDir()
	ws := t.TempDir()
	f := filepath.Join(ws, ".fenpod", "demoapp-repo.zip")
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f, []byte("zip-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := startTestServer(t, Roots{HarnessRoot: harness, WorkspaceRoot: ws})
	resp, err := http.Get("http://127.0.0.1:" + strconv.Itoa(s.Port()) + "/workspace/.fenpod/demoapp-repo.zip")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d", resp.StatusCode)
	}
	got, _ := io.ReadAll(resp.Body)
	if string(got) != "zip-bytes" {
		t.Fatalf("%q", got)
	}
}

func TestProgressPostValidatesAndReturnsSeq(t *testing.T) {
	progressDir := t.TempDir()
	s := startTestServer(t, Roots{HarnessRoot: t.TempDir(), ProgressDir: progressDir})
	payload := map[string]any{
		"schema": 1, "seq": 3, "run_id": "run-test", "ts": "2026-01-01T00:00:00Z",
		"phase": "guest-catalog", "step": 1, "total": 2, "package_id": "pkg-a",
		"provider": "winget", "status": "running", "message": "downloading",
	}
	raw, _ := json.Marshal(payload)
	resp, err := http.Post("http://127.0.0.1:"+strconv.Itoa(s.Port())+"/fenpod/progress/guest-to-host", "application/json", strings.NewReader(string(raw)+"\n"))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body["ok"] != true || body["seq"] != float64(3) {
		t.Fatalf("%v", body)
	}
	lines, err := os.ReadFile(filepath.Join(progressDir, "guest-to-host.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	trim := strings.TrimSpace(string(lines))
	if strings.Count(trim, "\n") != 0 && trim == "" {
		t.Fatal("empty")
	}
	var row map[string]any
	if err := json.Unmarshal([]byte(strings.Split(trim, "\n")[0]), &row); err != nil {
		t.Fatal(err)
	}
	if row["package_id"] != "pkg-a" {
		t.Fatalf("%v", row)
	}
}

func TestProgressPostRejectsInvalidStatus(t *testing.T) {
	s := startTestServer(t, Roots{HarnessRoot: t.TempDir(), ProgressDir: t.TempDir()})
	payload := `{"schema":1,"seq":1,"run_id":"r","status":"bogus","message":"x"}`
	resp, err := http.Post("http://127.0.0.1:"+strconv.Itoa(s.Port())+"/fenpod/progress/guest-to-host", "application/json", strings.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("%d", resp.StatusCode)
	}
}

func TestProgressPutHostToGuest(t *testing.T) {
	progressDir := t.TempDir()
	s := startTestServer(t, Roots{HarnessRoot: t.TempDir(), ProgressDir: progressDir})
	payload := `{"schema":1,"seq":1,"run_id":"host-run","package_id":"vc-redist","status":"running","message":"starting"}`
	req, err := http.NewRequest(http.MethodPut, "http://127.0.0.1:"+strconv.Itoa(s.Port())+"/fenpod/progress/host-to-guest", strings.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body["ok"] != true {
		t.Fatalf("%v", body)
	}
	onDisk, err := os.ReadFile(filepath.Join(progressDir, "host-to-guest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(onDisk, &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed["run_id"] != "host-run" {
		t.Fatalf("%v", parsed)
	}
}

func TestProgressPutAndGetDeployProgress(t *testing.T) {
	progressDir := t.TempDir()
	s := startTestServer(t, Roots{HarnessRoot: t.TempDir(), ProgressDir: progressDir})
	base := "http://127.0.0.1:" + strconv.Itoa(s.Port())
	payload := `{
		"schema":1,"run_id":"dep-1","operation":"from-scratch","phase":"wait-guest",
		"phase_index":1,"phase_count":6,"overall_percent":28,"task_percent":50,
		"task_status":"waiting","message":"polling ready","updated_at":"2026-10-14T12:00:00Z"
	}`
	req, err := http.NewRequest(http.MethodPut, base+"/fenpod/progress/host-to-guest", strings.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("put %d", resp.StatusCode)
	}
	get, err := http.Get(base + "/fenpod/progress/host-to-guest")
	if err != nil {
		t.Fatal(err)
	}
	defer get.Body.Close()
	if get.StatusCode != http.StatusOK {
		t.Fatalf("get %d", get.StatusCode)
	}
	var got map[string]any
	if err := json.NewDecoder(get.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got["overall_percent"] != float64(28) || got["operation"] != "from-scratch" {
		t.Fatalf("%v", got)
	}
	// Alias path used by agent hostGetURL.
	alias, err := http.Get(base + "/fenpod/progress/host-to-guest.json")
	if err != nil {
		t.Fatal(err)
	}
	defer alias.Body.Close()
	if alias.StatusCode != http.StatusOK {
		t.Fatalf("alias %d", alias.StatusCode)
	}
}

func TestInstallHandoffPost(t *testing.T) {
	progressDir := t.TempDir()
	s := startTestServer(t, Roots{HarnessRoot: t.TempDir(), ProgressDir: progressDir})
	payload := `{"schema":1,"event":"handoff-safe","setupPhase":"ready","hint":"bootstrap complete","ts":"2026-01-01T00:00:00Z"}`
	resp, err := http.Post("http://127.0.0.1:"+strconv.Itoa(s.Port())+"/fenpod/install-handoff/guest-to-host", "application/json", strings.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body["ok"] != true {
		t.Fatalf("%v", body)
	}
	dest := filepath.Join(progressDir, "install-handoff-guest.jsonl")
	raw, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "handoff-safe") {
		t.Fatalf("%s", raw)
	}
}

func TestServeMirrorFile(t *testing.T) {
	// Host /mirror/ is a Fenpod Pro extension; Community artifact server omits it.
	s := startTestServer(t, Roots{HarnessRoot: t.TempDir()})
	resp, err := http.Get("http://127.0.0.1:" + strconv.Itoa(s.Port()) + "/mirror/toolchain/git/Git.exe")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("Community must not serve /mirror/ (status=%d)", resp.StatusCode)
	}
}

func TestServeMirrorFileStreamsLargePayload(t *testing.T) {
	t.Skip("host /mirror/ is Fenpod Pro; covered in ../fenpod-pro")
	cache := t.TempDir()
	t.Setenv("FENPOD_HOST_CACHE_ROOT", cache)
	harness := t.TempDir()
	f := filepath.Join(cache, "mirror", "toolchain", "visual-studio", "layout", "big.bin")
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		t.Fatal(err)
	}
	// Large enough to catch accidental full-buffer ReadFile regressions in CI memory.
	payload := bytes.Repeat([]byte("V"), 4<<20)
	if err := os.WriteFile(f, payload, 0o644); err != nil {
		t.Fatal(err)
	}
	s := startTestServer(t, Roots{HarnessRoot: harness})
	resp, err := http.Get("http://127.0.0.1:" + strconv.Itoa(s.Port()) + "/mirror/toolchain/visual-studio/layout/big.bin")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status=%d", resp.StatusCode)
	}
	got, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body (status=%d cl=%s n=%d): %v", resp.StatusCode, resp.Header.Get("Content-Length"), len(got), err)
	}
	if len(got) != len(payload) {
		t.Fatalf("len=%d want %d", len(got), len(payload))
	}
}

func TestVSLayoutMirrorPutAndFinalize(t *testing.T) {
	t.Skip("host /mirror/ is Fenpod Pro; covered in ../fenpod-pro")
	cache := t.TempDir()
	t.Setenv("FENPOD_HOST_CACHE_ROOT", cache)
	harness := t.TempDir()
	s := startTestServer(t, Roots{HarnessRoot: harness})
	base := "http://127.0.0.1:" + strconv.Itoa(s.Port())

	// PUT outside layout must fail (generic /mirror/ is GET-only).
	req, err := http.NewRequest(http.MethodPut, base+"/mirror/toolchain/git/evil.exe", bytes.NewReader([]byte("nope")))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("put outside layout status=%d want 405", resp.StatusCode)
	}

	put := func(rel, body string) {
		t.Helper()
		url := base + "/mirror/toolchain/visual-studio/layout/" + rel
		req, err := http.NewRequest(http.MethodPut, url, bytes.NewReader([]byte(body)))
		if err != nil {
			t.Fatal(err)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			raw, _ := io.ReadAll(resp.Body)
			t.Fatalf("PUT %s status=%d body=%s", rel, resp.StatusCode, raw)
		}
	}
	put("vs_community.exe", "bootstrapper-bytes")
	put("Packages/foo.vsix", "pkg-bytes")

	headReq, err := http.NewRequest(http.MethodHead, base+"/mirror/toolchain/visual-studio/layout/vs_community.exe", nil)
	if err != nil {
		t.Fatal(err)
	}
	headResp, err := http.DefaultClient.Do(headReq)
	if err != nil {
		t.Fatal(err)
	}
	_ = headResp.Body.Close()
	if headResp.StatusCode != http.StatusOK || headResp.Header.Get("Content-Length") != "18" {
		t.Fatalf("HEAD status=%d cl=%s", headResp.StatusCode, headResp.Header.Get("Content-Length"))
	}

	finResp, err := http.Post(base+"/mirror/toolchain/visual-studio/layout/_finalize", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer finResp.Body.Close()
	if finResp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(finResp.Body)
		t.Fatalf("finalize status=%d body=%s", finResp.StatusCode, raw)
	}
	var fin map[string]any
	if err := json.NewDecoder(finResp.Body).Decode(&fin); err != nil {
		t.Fatal(err)
	}
	if fin["ok"] != true {
		t.Fatalf("finalize=%+v", fin)
	}
	man := filepath.Join(cache, "mirror", "toolchain", "visual-studio", "layout", "layout-files.json")
	if _, err := os.Stat(man); err != nil {
		t.Fatal(err)
	}
}

func TestVSLayoutMirrorRejectsEmptyPut(t *testing.T) {
	t.Skip("host /mirror/ is Fenpod Pro; covered in ../fenpod-pro")
	cache := t.TempDir()
	t.Setenv("FENPOD_HOST_CACHE_ROOT", cache)
	harness := t.TempDir()
	s := startTestServer(t, Roots{HarnessRoot: harness})
	req, err := http.NewRequest(http.MethodPut,
		"http://127.0.0.1:"+strconv.Itoa(s.Port())+"/mirror/toolchain/visual-studio/layout/empty.bin",
		bytes.NewReader(nil))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status=%d want 400", resp.StatusCode)
	}
}

func TestServeFileSetsSHA256ForSmallFiles(t *testing.T) {
	harness := t.TempDir()
	f := filepath.Join(harness, "small.bin")
	payload := []byte("sha-me")
	if err := os.WriteFile(f, payload, 0o644); err != nil {
		t.Fatal(err)
	}
	s := startTestServer(t, Roots{HarnessRoot: harness})
	resp, err := http.Get("http://127.0.0.1:" + strconv.Itoa(s.Port()) + "/harness/small.bin")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	got := resp.Header.Get(transfer.HeaderSHA256)
	if got == "" {
		t.Fatal("missing X-Fenpod-SHA256")
	}
	sum, err := transfer.DigestFile(f)
	if err != nil || got != sum {
		t.Fatalf("header=%s file=%s err=%v", got, sum, err)
	}
}

func TestVSLayoutPutRejectsBadSHA(t *testing.T) {
	t.Skip("host /mirror/ is Fenpod Pro; covered in ../fenpod-pro")
	cache := t.TempDir()
	t.Setenv("FENPOD_HOST_CACHE_ROOT", cache)
	s := startTestServer(t, Roots{HarnessRoot: t.TempDir()})
	body := []byte("layout-bytes")
	req, err := http.NewRequest(http.MethodPut,
		"http://127.0.0.1:"+strconv.Itoa(s.Port())+"/mirror/toolchain/visual-studio/layout/bad.bin",
		bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set(transfer.HeaderSHA256, strings.Repeat("a", 64))
	req.ContentLength = int64(len(body))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status=%d", resp.StatusCode)
	}
}

func TestTransferProbeRoundTrip(t *testing.T) {
	t.Setenv("FENPOD_TRANSFER_PROBE", "1")
	ws := t.TempDir()
	s := startTestServer(t, Roots{HarnessRoot: t.TempDir(), WorkspaceRoot: ws})
	base := "http://127.0.0.1:" + strconv.Itoa(s.Port())
	payload := bytes.Repeat([]byte("P"), 64*1024)
	sum := transfer.HexSHA256(payload)
	req, err := http.NewRequest(http.MethodPut, base+"/probe/blob.bin", bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set(transfer.HeaderSHA256, sum)
	req.ContentLength = int64(len(payload))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT status=%d body=%s", resp.StatusCode, raw)
	}
	get, err := http.Get(base + "/probe/blob.bin")
	if err != nil {
		t.Fatal(err)
	}
	defer get.Body.Close()
	got, err := io.ReadAll(get.Body)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(payload) {
		t.Fatalf("len=%d", len(got))
	}
	if get.Header.Get(transfer.HeaderSHA256) != sum {
		t.Fatalf("sha header=%s want=%s", get.Header.Get(transfer.HeaderSHA256), sum)
	}
}

func TestTransferProbeDisabled(t *testing.T) {
	t.Setenv("FENPOD_TRANSFER_PROBE", "0")
	s := startTestServer(t, Roots{HarnessRoot: t.TempDir(), WorkspaceRoot: t.TempDir()})
	resp, err := http.Get("http://127.0.0.1:" + strconv.Itoa(s.Port()) + "/probe/blob.bin")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status=%d", resp.StatusCode)
	}
}

func TestHostProgressReadsCountsWhatTheGuestRead(t *testing.T) {
	progressDir := t.TempDir()
	s := startTestServer(t, Roots{HarnessRoot: t.TempDir(), ProgressDir: progressDir})
	base := "http://127.0.0.1:" + strconv.Itoa(s.Port())

	started0, answered0, _ := HostProgressReads()
	// Nothing published yet: the read is counted as begun, not as answered.
	resp, err := http.Get(base + "/fenpod/progress/host-to-guest.json")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status %d, want 404 before anything is published", resp.StatusCode)
	}
	started, answered, _ := HostProgressReads()
	if started != started0+1 || answered != answered0 {
		t.Fatalf("after a 404: started %d->%d answered %d->%d", started0, started, answered0, answered)
	}

	if err := os.WriteFile(filepath.Join(progressDir, hostToGuestJSON), []byte(`{"schema":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	resp, err = http.Get(base + "/fenpod/progress/host-to-guest.json")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	started, answered, _ = HostProgressReads()
	if started != started0+2 || answered != started {
		t.Fatalf("after a full read: started=%d answered=%d (began at %d)", started, answered, started0)
	}
}

package agent

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestActiveBusyReasonsIgnoresRebootPending(t *testing.T) {
	in := []string{
		"servicing reboot pending",
		"windows update reboot required",
		"windows servicing (TiWorker) (tiworker.exe)",
		"cpu busy 80%",
	}
	got := ActiveBusyReasons(in)
	if len(got) != 2 {
		t.Fatalf("got %v", got)
	}
	joined := strings.Join(got, " ")
	if strings.Contains(joined, "reboot") {
		t.Fatalf("reboot labels should be filtered: %v", got)
	}
	pending := RebootPendingReasons(in)
	if len(pending) != 2 {
		t.Fatalf("pending=%v", pending)
	}
}

func TestWaitQuietForRebootSucceeds(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/info" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ready":         true,
			"uptimeSeconds": 200,
			"quiescence": map[string]any{
				"windowsSetupComplete": true,
				"quiet":                false,
				"busy":                 []any{"servicing reboot pending"},
			},
		})
	}))
	t.Cleanup(ts.Close)
	c := Client{BaseURL: ts.URL, Token: "tok"}
	ok, detail := c.WaitQuietForReboot(WaitQuietForRebootOptions{
		Timeout:  200 * time.Millisecond,
		MinQuiet: 0,
		Poll:     20 * time.Millisecond,
		Sleep:    func(time.Duration) {},
	})
	if !ok {
		t.Fatalf("expected quiet (reboot-pending ignored), detail=%s", detail)
	}
}

func TestRequestReboot(t *testing.T) {
	var gotReason string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/reboot" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		gotReason, _ = body["reason"].(string)
		w.WriteHeader(http.StatusAccepted)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "delaySeconds": 5})
	}))
	t.Cleanup(ts.Close)
	c := Client{BaseURL: ts.URL, Token: "tok"}
	if err := c.RequestReboot("post-setupcomplete", 5); err != nil {
		t.Fatal(err)
	}
	if gotReason != "post-setupcomplete" {
		t.Fatalf("reason=%q", gotReason)
	}
}

func TestRequestRebootRetrySucceedsOnSecondAttempt(t *testing.T) {
	var hits atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/reboot" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		n := hits.Add(1)
		if n == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusAccepted)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
	}))
	t.Cleanup(ts.Close)
	c := Client{BaseURL: ts.URL, Token: "tok", Timeout: 200 * time.Millisecond}
	if err := c.RequestRebootRetry("post-setupcomplete", 5, 3, 200*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if hits.Load() != 2 {
		t.Fatalf("hits=%d", hits.Load())
	}
}

func TestRequestRebootRetryConnectionResetIsAccepted(t *testing.T) {
	var hits atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/reboot" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		hits.Add(1)
		hj, ok := w.(http.Hijacker)
		if !ok {
			t.Fatal("no hijacker")
		}
		conn, _, err := hj.Hijack()
		if err != nil {
			t.Fatal(err)
		}
		_ = conn.Close()
	}))
	t.Cleanup(ts.Close)
	c := Client{BaseURL: ts.URL, Token: "tok", Timeout: 200 * time.Millisecond}
	err := c.RequestRebootRetry("post-setupcomplete", 5, 3, 200*time.Millisecond)
	var accepted *RebootAcceptedError
	if !errors.As(err, &accepted) {
		t.Fatalf("err=%v", err)
	}
	if hits.Load() != 1 {
		t.Fatalf("must not retry after connection drop, hits=%d", hits.Load())
	}
}

func TestRebootRequestLikelyAccepted(t *testing.T) {
	if !RebootRequestLikelyAccepted(errors.New(`Post "http://127.0.0.1:18080/v1/reboot": read tcp 127.0.0.1:55255->127.0.0.1:18080: read: connection reset by peer`)) {
		t.Fatal("reset should count as accepted")
	}
	if RebootRequestLikelyAccepted(errors.New("dial tcp 127.0.0.1:18080: connect: connection refused")) {
		t.Fatal("refused must not count as accepted")
	}
	if RebootRequestLikelyAccepted(errors.New("context deadline exceeded")) {
		t.Fatal("timeout must not count as accepted")
	}
}

func TestWaitQuietForRebootRequiresLongerQuietAfterServicing(t *testing.T) {
	var polls atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		busy := []any{}
		if polls.Add(1) == 1 {
			busy = []any{"windows servicing (TiWorker) (tiworker.exe)", "dism (dismhost.exe)"}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ready": true,
			"quiescence": map[string]any{
				"quiet": len(busy) == 0,
				"busy":  busy,
			},
		})
	}))
	t.Cleanup(ts.Close)
	c := Client{BaseURL: ts.URL, Token: "tok"}
	ok, detail := c.WaitQuietForReboot(WaitQuietForRebootOptions{
		Timeout:             80 * time.Millisecond,
		MinQuiet:            0,
		AfterServicingQuiet: 250 * time.Millisecond,
		ServicingTimeout:    80 * time.Millisecond,
		Poll:                15 * time.Millisecond,
		Sleep:               time.Sleep,
	})
	if ok || !ServicingUnsettledDetail(detail) {
		t.Fatalf("ok=%v detail=%s", ok, detail)
	}
}

func TestWaitQuietForRebootSucceedsAfterServicingClears(t *testing.T) {
	var polls atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		busy := []any{}
		if polls.Add(1) == 1 {
			busy = []any{"windows servicing (TrustedInstaller) (trustedinstaller.exe)"}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ready": true,
			"quiescence": map[string]any{
				"quiet": len(busy) == 0,
				"busy":  busy,
			},
		})
	}))
	t.Cleanup(ts.Close)
	c := Client{BaseURL: ts.URL, Token: "tok"}
	ok, detail := c.WaitQuietForReboot(WaitQuietForRebootOptions{
		Timeout:             400 * time.Millisecond,
		MinQuiet:            0,
		AfterServicingQuiet: 40 * time.Millisecond,
		ServicingTimeout:    400 * time.Millisecond,
		Poll:                10 * time.Millisecond,
		Sleep:               time.Sleep,
	})
	if !ok {
		t.Fatalf("detail=%s", detail)
	}
}

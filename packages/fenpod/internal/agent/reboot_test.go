package agent

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestWaitReadyAfterRebootStableRequiresUptime(t *testing.T) {
	readyHits := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/v1/ready"):
			readyHits++
			_ = json.NewEncoder(w).Encode(map[string]any{"ready": true})
		case strings.HasSuffix(r.URL.Path, "/v1/info"):
			uptime := 10
			if readyHits >= 3 {
				uptime = 200
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"uptimeSeconds": uptime, "ready": true})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(ts.Close)

	c := Client{BaseURL: ts.URL, Token: "tok"}
	ok, detail := c.WaitReadyAfterRebootStable(WaitReadyAfterRebootOptions{
		Timeout: 2 * time.Second, Poll: 20 * time.Millisecond,
		StablePolls: 2, MinUptime: 120 * time.Second,
		Sleep: func(d time.Duration) { time.Sleep(d) },
	})
	if !ok {
		t.Fatalf("expected ready after uptime gate, detail=%q", detail)
	}
}

func TestWaitReadyAfterRebootStableInfoUnavailableFallsBack(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/v1/ready"):
			_ = json.NewEncoder(w).Encode(map[string]any{"ready": true})
		case strings.HasSuffix(r.URL.Path, "/v1/info"):
			// Simulate hung/unavailable info (connection drop).
			hj, ok := w.(http.Hijacker)
			if !ok {
				w.WriteHeader(http.StatusGatewayTimeout)
				return
			}
			conn, _, err := hj.Hijack()
			if err != nil {
				return
			}
			_ = conn.Close()
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(ts.Close)

	c := Client{BaseURL: ts.URL, Token: "tok", Timeout: 500 * time.Millisecond}
	ok, detail := c.WaitReadyAfterRebootStable(WaitReadyAfterRebootOptions{
		Timeout: 3 * time.Second, Poll: 20 * time.Millisecond,
		StablePolls: 2, MinUptime: 120 * time.Second,
		Sleep: func(d time.Duration) { time.Sleep(d) },
	})
	if !ok {
		t.Fatalf("expected ready via info-unavailable fallback, detail=%q", detail)
	}
}

func TestWaitReadyAfterRebootStableExtendsDeadlineForUptimeGate(t *testing.T) {
	// Short overall timeout would expire while uptime is still below the gate;
	// once ready is seen, the wait must extend so the uptime gate can pass.
	readyHits := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/v1/ready"):
			readyHits++
			_ = json.NewEncoder(w).Encode(map[string]any{"ready": true})
		case strings.HasSuffix(r.URL.Path, "/v1/info"):
			// Simulate tonight's failure: agent ready at 88s with almost no budget left.
			uptime := 88
			if readyHits >= 4 {
				uptime = 130
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"uptimeSeconds":   uptime,
				"osUptimeSeconds": uptime,
				"ready":           true,
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(ts.Close)

	c := Client{BaseURL: ts.URL, Token: "tok"}
	ok, detail := c.WaitReadyAfterRebootStable(WaitReadyAfterRebootOptions{
		Timeout: 80 * time.Millisecond, Poll: 25 * time.Millisecond,
		StablePolls: 1, MinUptime: 120 * time.Second,
		Sleep: func(d time.Duration) { time.Sleep(d) },
	})
	if !ok {
		t.Fatalf("expected uptime-gate extension to succeed, detail=%q readyHits=%d", detail, readyHits)
	}
}

func TestWaitReadyAfterRebootStablePrefersOSUptime(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/v1/ready"):
			_ = json.NewEncoder(w).Encode(map[string]any{"ready": true})
		case strings.HasSuffix(r.URL.Path, "/v1/info"):
			// Agent process just restarted (low) but OS has been up long enough.
			_ = json.NewEncoder(w).Encode(map[string]any{
				"uptimeSeconds":   5,
				"osUptimeSeconds": 200,
				"ready":           true,
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(ts.Close)

	c := Client{BaseURL: ts.URL, Token: "tok"}
	ok, detail := c.WaitReadyAfterRebootStable(WaitReadyAfterRebootOptions{
		Timeout: 2 * time.Second, Poll: 20 * time.Millisecond,
		StablePolls: 1, MinUptime: 120 * time.Second,
		Sleep: func(d time.Duration) { time.Sleep(d) },
	})
	if !ok {
		t.Fatalf("expected OS uptime to satisfy gate, detail=%q", detail)
	}
}

func TestWaitReadyAfterRebootStableTimeoutMessage(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/v1/ready") {
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(map[string]any{"ready": false, "reasons": []string{"booting"}})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(ts.Close)

	c := Client{BaseURL: ts.URL, Token: "tok"}
	ok, detail := c.WaitReadyAfterRebootStable(WaitReadyAfterRebootOptions{
		Timeout: 80 * time.Millisecond, Poll: 20 * time.Millisecond,
		StablePolls: 1, MinUptime: 0,
		Sleep: func(d time.Duration) { time.Sleep(d) },
	})
	if ok {
		t.Fatal("expected timeout")
	}
	if !strings.Contains(detail, "booting") && !strings.Contains(detail, "not ready") {
		t.Fatalf("detail=%q", detail)
	}
}

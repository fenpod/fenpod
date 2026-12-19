package agent

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestWorkBusyReasonsDropsLoadAndRebootFlags(t *testing.T) {
	got := WorkBusyReasons([]string{
		"cpu busy 36%", "cpu sample pending", "servicing reboot pending",
		"windows update reboot required", "windows installer (msiexec.exe)", "dism (dism.exe)",
	})
	if len(got) != 2 || got[0] != "windows installer (msiexec.exe)" || got[1] != "dism (dism.exe)" {
		t.Fatalf("got %v", got)
	}
}

func TestQuietForRebootBySignals(t *testing.T) {
	const minQuiet, afterServicing = 30 * time.Second, 180 * time.Second
	cases := []struct {
		name        string
		q           Quiescence
		ok, recent  bool
		detailWants string
	}{
		{"defender load only: restart now",
			Quiescence{Busy: []string{"cpu busy 36%"}, WorkQuietForSeconds: 200, ServicingIdleSeconds: -1}, true, false, "no setup, servicing or installer work"},
		{"reboot flags are a reason to restart, not to wait",
			Quiescence{Busy: []string{"servicing reboot pending"}, WorkQuietForSeconds: 40, ServicingIdleSeconds: -1}, true, false, ""},
		{"work quiet too short",
			Quiescence{WorkQuietForSeconds: 10, ServicingIdleSeconds: -1}, false, false, "need 30s"},
		{"installer at work",
			Quiescence{Busy: []string{"windows installer (msiexec.exe)"}, ServicingIdleSeconds: -1}, false, false, "msiexec"},
		{"servicing at work",
			Quiescence{Busy: []string{"windows servicing (TiWorker) (tiworker.exe)"}, ServicingIdleSeconds: 0}, false, true, "tiworker"},
		{"servicing worked a minute ago",
			Quiescence{WorkQuietForSeconds: 60, ServicingIdleSeconds: 60}, false, true, "last worked 60s ago"},
		{"servicing worked long ago",
			Quiescence{WorkQuietForSeconds: 400, ServicingIdleSeconds: 400}, true, false, ""},
		// Windows unloads its servicing stack about two minutes after its last
		// work, when nothing is left to do: no need to sit out the rest of the timer.
		{"servicing worked two minutes ago and Windows has unloaded it",
			Quiescence{WorkQuietForSeconds: 125, ServicingIdleSeconds: 125, ServicingUnloadedSeconds: 15}, true, false, "unloaded its servicing stack 15s ago"},
		{"unloaded a moment ago: could be starting again",
			Quiescence{WorkQuietForSeconds: 125, ServicingIdleSeconds: 125, ServicingUnloadedSeconds: 5}, false, true, "last worked 125s ago"},
		{"servicing still loaded between two bursts",
			Quiescence{WorkQuietForSeconds: 50, ServicingIdleSeconds: 50, ServicingUnloadedSeconds: -1}, false, true, "last worked 50s ago"},
		{"unloaded, but an installer is at work",
			Quiescence{Busy: []string{"windows installer (msiexec.exe)"}, ServicingIdleSeconds: 125, ServicingUnloadedSeconds: 60}, false, false, "msiexec"},
		{"unloaded, but other work stopped only just now",
			Quiescence{WorkQuietForSeconds: 10, ServicingIdleSeconds: 125, ServicingUnloadedSeconds: 60}, false, false, "need 30s"},
	}
	for _, tc := range cases {
		if !strings.Contains(tc.name, "unloaded") && !strings.Contains(tc.name, "between two bursts") {
			tc.q.ServicingUnloadedSeconds = -1 // as parsed from an agent that does not report it
		}
		ok, recent, detail := quietForRebootBySignals(tc.q, minQuiet, afterServicing)
		if ok != tc.ok || recent != tc.recent || !strings.Contains(strings.ToLower(detail), strings.ToLower(tc.detailWants)) {
			t.Errorf("%s: ok=%v recent=%v detail=%q", tc.name, ok, recent, detail)
		}
	}
}

func TestServicingUnloadSignalCanBeSwitchedOff(t *testing.T) {
	q := Quiescence{WorkQuietForSeconds: 125, ServicingIdleSeconds: 125, ServicingUnloadedSeconds: 60}
	if ok, _, _ := quietForRebootBySignals(q, 30*time.Second, 180*time.Second); !ok {
		t.Fatal("default: the unload ends the wait")
	}
	t.Setenv("FENPOD_SERVICING_UNLOAD_SIGNAL", "0")
	if ok, recent, detail := quietForRebootBySignals(q, 30*time.Second, 180*time.Second); ok || !recent {
		t.Fatalf("switched off: the full timer applies (ok=%v recent=%v %s)", ok, recent, detail)
	}
}

func TestQuiescenceFromInfoReadsServicingUnloaded(t *testing.T) {
	with := &Info{Raw: map[string]any{"quiescence": map[string]any{
		"activityBased": true, "servicingIdleSeconds": float64(125), "servicingUnloadedSeconds": float64(20),
	}}}
	if q := QuiescenceFromInfo(with); q.ServicingUnloadedSeconds != 20 || q.ServicingIdleSeconds != 125 {
		t.Fatalf("got %+v", q)
	}
	// An agent that does not report it: unknown, never "unloaded 0s ago".
	without := &Info{Raw: map[string]any{"quiescence": map[string]any{"activityBased": true, "servicingIdleSeconds": float64(125)}}}
	if q := QuiescenceFromInfo(without); q.ServicingUnloadedSeconds != -1 {
		t.Fatalf("got %+v", q)
	}
}

func TestReadyAfterRebootBySignals(t *testing.T) {
	s := RebootReadySignals{MinUptime: 30 * time.Second, WorkQuiet: 10 * time.Second, DesktopFallback: 120 * time.Second}
	ready := Quiescence{WindowsSetupComplete: true, WorkQuietForSeconds: 20, InteractiveDesktop: true, Busy: []string{"cpu busy 70%"}}
	if ok, why := readyAfterRebootBySignals(ready, 45*time.Second, s); !ok {
		t.Fatalf("a signed-in idle guest under CPU load is ready: %s", why)
	}
	cases := []struct {
		name   string
		q      Quiescence
		uptime time.Duration
		why    string
	}{
		{"too early", ready, 20 * time.Second, "need 30s"},
		{"setup running", Quiescence{WorkQuietForSeconds: 20, InteractiveDesktop: true}, 60 * time.Second, "setup"},
		{"servicing at boot", Quiescence{WindowsSetupComplete: true, InteractiveDesktop: true,
			Busy: []string{"windows servicing (TiWorker) (tiworker.exe)"}}, 60 * time.Second, "busy"},
		{"work only just ended", Quiescence{WindowsSetupComplete: true, WorkQuietForSeconds: 3, InteractiveDesktop: true}, 60 * time.Second, "need 10s"},
		{"no desktop yet", Quiescence{WindowsSetupComplete: true, WorkQuietForSeconds: 20}, 60 * time.Second, "desktop"},
	}
	for _, tc := range cases {
		ok, why := readyAfterRebootBySignals(tc.q, tc.uptime, s)
		if ok || !strings.Contains(why, tc.why) {
			t.Errorf("%s: ok=%v why=%q", tc.name, ok, why)
		}
	}
	noDesktop := Quiescence{WindowsSetupComplete: true, WorkQuietForSeconds: 100}
	if ok, why := readyAfterRebootBySignals(noDesktop, 121*time.Second, s); !ok {
		t.Fatalf("a guest without a desktop is ready at the fallback uptime: %s", why)
	}
}

func signalInfoServer(t *testing.T, quiescence func(hit int32) map[string]any, osUptime func(hit int32) int) *httptest.Server {
	t.Helper()
	var hits atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/v1/ready"):
			_ = json.NewEncoder(w).Encode(map[string]any{"ready": true})
		case strings.HasSuffix(r.URL.Path, "/v1/info"):
			n := hits.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ready": true, "uptimeSeconds": 5, "osUptimeSeconds": osUptime(n), "quiescence": quiescence(n),
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(ts.Close)
	return ts
}

func TestWaitQuietForRebootUsesGuestHistory(t *testing.T) {
	// The guest has been free of work for minutes but is under Defender CPU load.
	// The older rule would wait for the load to end; the signals allow the restart
	// on the first poll.
	ts := signalInfoServer(t, func(int32) map[string]any {
		return map[string]any{
			"activityBased": true, "windowsSetupComplete": true, "quiet": false,
			"busy": []any{"cpu busy 36%"}, "workQuietForSeconds": 240, "servicingIdleSeconds": 300,
		}
	}, func(int32) int { return 400 })
	c := Client{BaseURL: ts.URL, Token: "tok"}
	slept := 0
	ok, detail := c.WaitQuietForReboot(WaitQuietForRebootOptions{
		Timeout: 2 * time.Second, MinQuiet: 30 * time.Second, AfterServicingQuiet: 180 * time.Second,
		Poll: 10 * time.Millisecond, Sleep: func(time.Duration) { slept++ },
	})
	if !ok || slept != 0 {
		t.Fatalf("want an immediate yes, got ok=%v slept=%d detail=%q", ok, slept, detail)
	}
}

func TestWaitQuietForRebootRefusesWhileServicingRecentlyWorked(t *testing.T) {
	ts := signalInfoServer(t, func(int32) map[string]any {
		return map[string]any{
			"activityBased": true, "windowsSetupComplete": true, "quiet": true,
			"workQuietForSeconds": 60, "servicingIdleSeconds": 60,
		}
	}, func(int32) int { return 400 })
	c := Client{BaseURL: ts.URL, Token: "tok"}
	ok, detail := c.WaitQuietForReboot(WaitQuietForRebootOptions{
		Timeout: 60 * time.Millisecond, MinQuiet: 30 * time.Second, AfterServicingQuiet: 180 * time.Second,
		Poll: 10 * time.Millisecond, Sleep: time.Sleep,
	})
	if ok || !ServicingUnsettledDetail(detail) {
		t.Fatalf("servicing worked 60s ago: the wait must end as unsettled, got ok=%v detail=%q", ok, detail)
	}
}

func TestWaitQuietForRebootOldAgentKeepsTimeBasedRule(t *testing.T) {
	// An agent without activity signals: CPU load still holds the restart.
	ts := signalInfoServer(t, func(int32) map[string]any {
		return map[string]any{"windowsSetupComplete": true, "quiet": false, "busy": []any{"cpu busy 36%"}}
	}, func(int32) int { return 400 })
	c := Client{BaseURL: ts.URL, Token: "tok"}
	ok, _ := c.WaitQuietForReboot(WaitQuietForRebootOptions{
		Timeout: 60 * time.Millisecond, MinQuiet: 0, Poll: 10 * time.Millisecond, Sleep: time.Sleep,
	})
	if ok {
		t.Fatal("an older agent under CPU load must not be reported quiet")
	}
}

func TestWaitQuietForRebootSignalsCanBeSwitchedOff(t *testing.T) {
	t.Setenv("FENPOD_GUEST_ACTIVITY_SIGNALS", "0")
	ts := signalInfoServer(t, func(int32) map[string]any {
		return map[string]any{
			"activityBased": true, "windowsSetupComplete": true, "quiet": false,
			"busy": []any{"cpu busy 36%"}, "workQuietForSeconds": 240, "servicingIdleSeconds": -1,
		}
	}, func(int32) int { return 400 })
	c := Client{BaseURL: ts.URL, Token: "tok"}
	ok, _ := c.WaitQuietForReboot(WaitQuietForRebootOptions{
		Timeout: 60 * time.Millisecond, MinQuiet: 0, Poll: 10 * time.Millisecond, Sleep: time.Sleep,
	})
	if ok {
		t.Fatal("with signals off the time-based rule applies")
	}
}

func TestWaitReadyAfterRebootUsesSignalsInsteadOfFixedUptime(t *testing.T) {
	// OS uptime 40s: far below the 120s fixed gate, but the guest reports the desktop
	// up and no work, so it is ready after the stable checks.
	ts := signalInfoServer(t, func(int32) map[string]any {
		return map[string]any{
			"activityBased": true, "windowsSetupComplete": true, "interactiveDesktop": true,
			"workQuietForSeconds": 15, "servicingIdleSeconds": -1,
		}
	}, func(int32) int { return 40 })
	c := Client{BaseURL: ts.URL, Token: "tok"}
	started := time.Now()
	ok, detail := c.WaitReadyAfterRebootStable(WaitReadyAfterRebootOptions{
		Timeout: 2 * time.Second, Poll: 20 * time.Millisecond, StablePolls: 3,
		MinUptime: 120 * time.Second, Sleep: time.Sleep,
	})
	if !ok {
		t.Fatalf("want ready, got %q", detail)
	}
	if time.Since(started) > time.Second {
		t.Fatalf("took %s", time.Since(started))
	}
}

func TestWaitReadyAfterRebootWaitsForDesktopThenFallsBack(t *testing.T) {
	// No desktop: not ready at 60s uptime, ready once uptime passes the fixed gate.
	ts := signalInfoServer(t, func(int32) map[string]any {
		return map[string]any{
			"activityBased": true, "windowsSetupComplete": true, "interactiveDesktop": false,
			"workQuietForSeconds": 50, "servicingIdleSeconds": -1,
		}
	}, func(hit int32) int {
		if hit <= 3 {
			return 60
		}
		return 125
	})
	c := Client{BaseURL: ts.URL, Token: "tok"}
	var details []string
	ok, detail := c.WaitReadyAfterRebootStable(WaitReadyAfterRebootOptions{
		Timeout: 2 * time.Second, Poll: 10 * time.Millisecond, StablePolls: 2,
		MinUptime: 120 * time.Second, Sleep: time.Sleep, ProgressEvery: time.Nanosecond,
		OnTick: func(_ time.Duration, d string) { details = append(details, d) },
	})
	if !ok {
		t.Fatalf("want ready after the fallback uptime, got %q", detail)
	}
	if len(details) == 0 || !strings.Contains(details[0], "desktop") {
		t.Fatalf("first progress line should name the desktop wait: %v", details)
	}
}

func TestWaitReadyAfterRebootHoldsWhileServicingWorksAtBoot(t *testing.T) {
	ts := signalInfoServer(t, func(hit int32) map[string]any {
		q := map[string]any{
			"activityBased": true, "windowsSetupComplete": true, "interactiveDesktop": true,
			"workQuietForSeconds": 20, "servicingIdleSeconds": -1,
		}
		if hit <= 4 {
			q["busy"] = []any{"windows servicing (TiWorker) (tiworker.exe)"}
			q["workQuietForSeconds"] = 0
		}
		return q
	}, func(int32) int { return 90 })
	c := Client{BaseURL: ts.URL, Token: "tok"}
	polls := 0
	ok, detail := c.WaitReadyAfterRebootStable(WaitReadyAfterRebootOptions{
		Timeout: 2 * time.Second, Poll: 5 * time.Millisecond, StablePolls: 2,
		MinUptime: 120 * time.Second, Sleep: func(d time.Duration) { polls++; time.Sleep(d) },
	})
	if !ok {
		t.Fatalf("want ready once servicing stops, got %q", detail)
	}
	if polls < 5 {
		t.Fatalf("returned after %d polls, before servicing stopped", polls)
	}
}

// In signal mode a missing /v1/info must not count toward ready stability: the
// guest said "not ready" once, then /v1/info stopped answering (servicing).
func TestWaitReadyAfterRebootSignalModeIgnoresMissingInfo(t *testing.T) {
	var hits atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/v1/ready"):
			_ = json.NewEncoder(w).Encode(map[string]any{"ready": true})
		case strings.HasSuffix(r.URL.Path, "/v1/info"):
			if hits.Add(1) > 1 {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ready": true, "uptimeSeconds": 5, "osUptimeSeconds": 90,
				"quiescence": map[string]any{
					"activityBased": true, "windowsSetupComplete": true, "interactiveDesktop": true,
					"workQuietForSeconds": 0, "servicingIdleSeconds": -1,
					"busy": []any{"windows servicing (TiWorker) (tiworker.exe)"},
				},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(ts.Close)
	c := Client{BaseURL: ts.URL, Token: "tok"}
	ok, detail := c.WaitReadyAfterRebootStable(WaitReadyAfterRebootOptions{
		Timeout: 300 * time.Millisecond, Poll: 10 * time.Millisecond, StablePolls: 2,
		MinUptime: 120 * time.Second, Sleep: time.Sleep,
	})
	if ok {
		t.Fatal("must not be ready without a positive signal check")
	}
	if !strings.Contains(detail, "/v1/info unavailable") {
		t.Fatalf("detail %q", detail)
	}
}

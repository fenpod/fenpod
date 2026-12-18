//go:build windows

package probe

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/catalog"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/checkreport"
	"golang.org/x/sys/windows/registry"
)

func evalCheck(spec CheckSpec, env Env) checkreport.Check {
	name := strings.TrimSpace(spec.Name)
	if name == "" {
		name = spec.Type
	}
	warn := spec.WarningOnly
	ok, detail := evalCheckInner(spec, env)
	if spec.Invert {
		ok = !ok
		if ok && detail == "" {
			detail = "invert ok"
		}
	}
	ch := checkreport.Check{Name: name, OK: ok, Detail: detail, Warning: warn && !ok}
	if warn {
		ch.OK = true
	}
	return ch
}

func evalCheckInner(spec CheckSpec, env Env) (bool, string) {
	switch strings.ToLower(strings.TrimSpace(spec.Type)) {
	case "file_exists", "file_stamp":
		return evalFileStamp(expand(spec.Path, env), spec.Type == "file_stamp")
	case "file_not_exists":
		ok, detail := evalFileStamp(expand(spec.Path, env), false)
		return !ok, detail
	case "dir_exists":
		p := expand(spec.Path, env)
		info, err := os.Stat(p)
		if err != nil {
			return false, p + " (missing)"
		}
		if !info.IsDir() {
			return false, p + " (not a directory)"
		}
		return true, p
	case "dll_exists":
		base := os.Getenv("WINDIR")
		if base == "" {
			base = `C:\Windows`
		}
		p := filepath.Join(base, expand(spec.Path, env))
		return evalFileStamp(p, false)
	case "registry_dwords":
		return evalRegistryDwords(spec.RegistryKey, spec.RegistryValues)
	case "registry_key_exists":
		return evalRegistryKeyExists(spec.RegistryKey)
	case "registry_any_key":
		for _, k := range spec.RegistryKeys {
			if ok, _ := evalRegistryKeyExists(k); ok {
				return true, k
			}
		}
		return false, "none of registry keys exist"
	case "service":
		return evalService(spec.ServiceName, spec.ServiceState)
	case "optional_features":
		return evalOptionalFeatures(spec.Features)
	case "powershell_module":
		return evalPowerShellModule(spec.Module)
	case "executable":
		return evalExecutable(expand(spec.Executable, env), spec.Args, spec.MinBodyBytes)
	case "http_get":
		return evalHTTPGetWait(httpGetCheck{
			URL:          expand(spec.URL, env),
			Status:       spec.Status,
			BodyContains: spec.BodyContains,
			MinBodyBytes: spec.MinBodyBytes,
			Headers:      spec.Headers,
			Timeout:      time.Duration(spec.TimeoutSeconds) * time.Second,
			Wait:         time.Duration(spec.WaitSeconds) * time.Second,
		})
	case "log_tail_contains":
		return evalLogTailContains(spec.Paths, expand(spec.Pattern, env), spec.TailLines)
	case "catalog_plan_log":
		return evalCatalogPlanLog(expand(spec.Path, env))
	case "tcp_listen":
		return evalTCPListen(spec.Ports)
	case "uptime_sec":
		return evalUptime(spec.MinUptimeSec)
	case "pending_reboot":
		return evalPendingReboot(spec.Paths)
	case "any_of":
		return evalAnyOf(spec.Checks, env)
	case "progress_post":
		return evalProgressPost(env, expand(spec.URL, env))
	default:
		return false, "unknown probe type: " + spec.Type
	}
}

func evalAnyOf(checks []CheckSpec, env Env) (bool, string) {
	if len(checks) == 0 {
		return false, "any_of: no nested checks"
	}
	details := []string{}
	for _, nested := range checks {
		ok, detail := evalCheckInner(nested, env)
		if ok {
			return true, detail
		}
		details = append(details, detail)
	}
	return false, strings.Join(details, "; ")
}

func expand(s string, env Env) string {
	out := s
	if env.Vars != nil {
		for k, v := range env.Vars {
			out = strings.ReplaceAll(out, "${"+k+"}", v)
		}
	}
	if strings.Contains(out, "${artifact_base}") {
		base := strings.TrimRight(strings.TrimSpace(env.ArtifactHTTPBase), "/")
		if base == "" {
			base = "http://10.0.2.2:18765"
		}
		out = strings.ReplaceAll(out, "${artifact_base}", base)
	}
	return out
}

func evalFileStamp(path string, requireContent bool) (bool, string) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return false, path + " (missing)"
	}
	if !requireContent {
		return true, path
	}
	line := strings.TrimSpace(string(raw))
	if line == "" {
		return false, path + " (empty)"
	}
	if len(line) > 120 {
		line = line[:120] + "..."
	}
	return true, line
}

func evalRegistryDwords(keyPath string, values map[string]uint32) (bool, string) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, keyPath, registry.QUERY_VALUE)
	if err != nil {
		return false, keyPath + ": " + err.Error()
	}
	defer k.Close()
	parts := []string{}
	for name, want := range values {
		got, _, err := k.GetIntegerValue(name)
		if err != nil {
			return false, fmt.Sprintf("%s/%s missing", keyPath, name)
		}
		parts = append(parts, fmt.Sprintf("%s=%d", name, got))
		if uint32(got) != want {
			return false, fmt.Sprintf("%s/%s=%d want %d", keyPath, name, got, want)
		}
	}
	return true, strings.Join(parts, ", ")
}

func evalRegistryKeyExists(keyPath string) (bool, string) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, keyPath, registry.QUERY_VALUE|registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return false, keyPath
	}
	k.Close()
	return true, keyPath
}

func evalService(name, wantState string) (bool, string) {
	cmd := exec.Command("sc.exe", "query", name)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return false, fmt.Sprintf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	state := ""
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "STATE") {
			state = strings.TrimSpace(strings.TrimPrefix(line, "STATE              :"))
			break
		}
	}
	want := strings.ToUpper(strings.TrimSpace(wantState))
	if want == "" {
		want = "RUNNING"
	}
	ok := strings.Contains(strings.ToUpper(state), want)
	return ok, state
}

func evalOptionalFeatures(features []string) (bool, string) {
	states, err := dismFeatureStates()
	if err != nil {
		return false, err.Error()
	}
	missing, pending := classifyFeatures(features, states)
	for _, feat := range pending {
		missing = append(missing, feat+"=Enable Pending")
	}
	detail := fmt.Sprintf("%d/%d optional features enabled", len(features)-len(missing), len(features))
	if len(missing) > 0 {
		detail += "; missing: " + strings.Join(missing, ", ")
	}
	return len(missing) == 0, detail
}

func dismFeatureStates() (map[string]string, error) {
	out, err := exec.Command("dism.exe", "/English", "/Online", "/Get-Features", "/Format:Table").CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("dism /Get-Features: %w: %s", err, strings.TrimSpace(string(out)))
	}
	states := parseDismFeatureTable(string(out))
	if len(states) == 0 {
		return nil, fmt.Errorf("dism /Get-Features returned no features")
	}
	return states, nil
}

func evalPowerShellModule(module string) (bool, string) {
	script := fmt.Sprintf(`$ErrorActionPreference='Stop'; if (-not (Get-Module -ListAvailable -Name %s)) { throw 'module not listed' }; Import-Module %s; 'ok'`, module, module)
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script)
	out, err := cmd.CombinedOutput()
	text := strings.TrimSpace(string(out))
	if err != nil {
		if text != "" {
			return false, text
		}
		return false, err.Error()
	}
	return true, text
}

func evalExecutable(exe string, args []string, minBytes int) (bool, string) {
	if !fileExists(exe) {
		return false, "missing " + exe
	}
	cmd := exec.Command(exe, args...)
	out, err := cmd.CombinedOutput()
	text := strings.TrimSpace(string(out))
	if err != nil {
		if text != "" {
			return false, text
		}
		return false, err.Error()
	}
	if minBytes > 0 && len(text) < minBytes {
		return false, fmt.Sprintf("output too short (%d bytes)", len(text))
	}
	if len(text) > 200 {
		text = text[:200] + "..."
	}
	return true, text
}

func evalLogTailContains(paths []string, pattern string, tailLines int) (bool, string) {
	if tailLines <= 0 {
		tailLines = 60
	}
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		lines := strings.Split(string(raw), "\n")
		if len(lines) > tailLines {
			lines = lines[len(lines)-tailLines:]
		}
		text := strings.Join(lines, "\n")
		if pattern != "" && strings.Contains(text, pattern) {
			return true, p + ": matched"
		}
	}
	if len(paths) > 0 {
		return false, paths[0] + ": pattern not found"
	}
	return false, "no log paths"
}

func evalCatalogPlanLog(path string) (bool, string) {
	outcome := catalog.PlanLogOutcomeFromFile(path)
	switch outcome.Status {
	case "ok":
		return true, outcome.Detail
	case "missing":
		return false, outcome.Detail
	case "deferred":
		return false, outcome.Detail
	default:
		return false, outcome.Detail
	}
}

func evalUptime(minSec int) (bool, string) {
	sec := systemUptimeSec()
	detail := fmt.Sprintf("%ds since boot", sec)
	if minSec > 0 && sec > 0 && sec < minSec {
		return false, detail
	}
	return true, detail
}

func evalPendingReboot(extraStamps []string) (bool, string) {
	reasons := []string{}
	probes := []string{
		`SOFTWARE\Microsoft\Windows\CurrentVersion\WindowsUpdate\Auto Update\RebootRequired`,
		`SOFTWARE\Microsoft\Windows\CurrentVersion\Component Based Servicing\RebootPending`,
		`SOFTWARE\Microsoft\Windows\CurrentVersion\Component Based Servicing\PackagesPending`,
		`SOFTWARE\Microsoft\Windows\CurrentVersion\RunOnce`,
	}
	for _, p := range probes {
		if ok, _ := evalRegistryKeyExists(p); ok {
			reasons = append(reasons, p)
		}
	}
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\Session Manager`, registry.QUERY_VALUE); err == nil {
		defer k.Close()
		if _, _, err := k.GetStringsValue("PendingFileRenameOperations"); err == nil {
			reasons = append(reasons, "PendingFileRenameOperations")
		}
	}
	for _, stamp := range extraStamps {
		if ok, detail := evalFileStamp(stamp, true); ok {
			reasons = append(reasons, stamp+" ("+detail+")")
		}
	}
	if len(reasons) == 0 {
		return true, "no pending reboot signals"
	}
	return false, strings.Join(reasons, "; ")
}

func evalProgressPost(env Env, postURL string) (bool, string) {
	runID := ""
	if env.Vars != nil {
		runID = env.Vars["run_id"]
	}
	if postURL == "" {
		base := strings.TrimRight(strings.TrimSpace(env.ArtifactHTTPBase), "/")
		if base == "" {
			base = "http://10.0.2.2:18765"
		}
		postURL = base + "/fenpod/progress/guest-to-host"
	}
	if runID == "" {
		runID = "probe-plan-" + time.Now().UTC().Format("20060102-150405")
	}
	ev := map[string]any{
		"schema": 1, "seq": 1, "run_id": runID,
		"ts":    time.Now().UTC().Format(time.RFC3339Nano),
		"phase": "guest-channel-probe", "step": 1, "total": 3,
		"package_id": "guest-channel-probe", "provider": "probe",
		"status": "running", "message": "probe-plan progress POST",
	}
	raw, _ := json.Marshal(ev)
	req, err := http.NewRequest(http.MethodPost, postURL, bytes.NewReader(raw))
	if err != nil {
		return false, err.Error()
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return false, err.Error()
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return false, fmt.Sprintf("HTTP %d", resp.StatusCode)
	}
	return true, "run_id=" + runID
}

func systemUptimeSec() int {
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", "(Get-CimInstance Win32_OperatingSystem).LastBootUpTime.ToString('o')")
	out, err := cmd.Output()
	if err != nil {
		return 0
	}
	boot, err := time.Parse(time.RFC3339, strings.TrimSpace(string(out)))
	if err != nil {
		return 0
	}
	return int(time.Since(boot).Seconds())
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// ApplyOptionalFeatures enables Windows optional features (generic installer primitive).
// One DISM call reads all states and one enables everything missing, instead of two
// calls per feature.
func ApplyOptionalFeatures(ctx context.Context, features []string) (enabled []string, needReboot bool, err error) {
	states, err := dismFeatureStates()
	if err != nil {
		return nil, false, err
	}
	var toEnable []string
	for _, feat := range features {
		feat = strings.TrimSpace(feat)
		if feat == "" {
			continue
		}
		state := featureState(states, feat)
		if strings.EqualFold(state, "Enabled") {
			enabled = append(enabled, feat)
		} else if featurePending(state) {
			enabled = append(enabled, feat)
			needReboot = true
		} else {
			toEnable = append(toEnable, feat)
		}
	}
	if len(toEnable) == 0 {
		return enabled, needReboot, nil
	}
	out, runErr := exec.CommandContext(ctx, "dism.exe", dismEnableArgs(toEnable)...).CombinedOutput()
	text := string(out)
	// 3010 = success, restart required.
	if runErr != nil {
		ee, ok := runErr.(*exec.ExitError)
		if !ok || ee.ExitCode() != 3010 {
			return enabled, needReboot, fmt.Errorf("enable %s: %w: %s", strings.Join(toEnable, ", "), runErr, strings.TrimSpace(text))
		}
		needReboot = true
	}
	if strings.Contains(strings.ToLower(text), "restart") {
		needReboot = true
	}
	return append(enabled, toEnable...), needReboot, nil
}

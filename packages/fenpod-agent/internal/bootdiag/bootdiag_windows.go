//go:build windows

package bootdiag

import (
	"encoding/json"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/setup"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/wupolicy"
	"golang.org/x/sys/windows/registry"
)

func collect() Report {
	rep := Report{
		WUDeferred:  wupolicy.IsDeferred(),
		WUStampPath: wupolicy.StampPath(),
	}
	if raw, err := os.ReadFile(wupolicy.StampPath()); err == nil {
		rep.WUStampText = strings.TrimSpace(string(raw))
	}
	if v, ok := readAUOptions(); ok {
		rep.AUOptions = &v
	}
	if boot, err := lastBootTime(); err == nil {
		rep.OSLastBootAt = boot.UTC().Format(time.RFC3339Nano)
		rep.OSUptimeSeconds = int(time.Since(boot).Seconds())
		if rep.OSUptimeSeconds < 0 {
			rep.OSUptimeSeconds = 0
		}
	} else {
		rep.Errors = append(rep.Errors, "lastBoot: "+err.Error())
	}
	q := setup.InspectQuiescence()
	if len(q.Busy) > 0 {
		rep.PendingReboot = append(rep.PendingReboot, q.Busy...)
	}
	if events, err := recentRebootEvents(10); err != nil {
		rep.Errors = append(rep.Errors, "events: "+err.Error())
	} else {
		rep.RecentReboots = events
	}
	if fixes, err := recentHotFixes(8); err != nil {
		rep.Errors = append(rep.Errors, "hotfix: "+err.Error())
	} else {
		rep.HotFixes = fixes
	}
	return rep
}

func readAUOptions() (uint32, bool) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, wupolicy.PolicyKey, registry.QUERY_VALUE)
	if err != nil {
		return 0, false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("AUOptions")
	if err != nil {
		return 0, false
	}
	return uint32(v), true
}

var (
	lastBootOnce   sync.Once
	lastBootCached time.Time
	lastBootErr    error
)

// lastBootTime shells out to CIM once per process. The tray polls /local/status every
// 2s with a 4s timeout; repeating PowerShell here under WU/CBS load makes the tray
// flap "stopped responding" even though the HTTP server is fine (concurrent).
// The agent process restarts across reboot, so a process-lifetime cache is enough.
func lastBootTime() (time.Time, error) {
	lastBootOnce.Do(func() {
		cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command",
			"(Get-CimInstance Win32_OperatingSystem).LastBootUpTime.ToUniversalTime().ToString('o')")
		out, err := cmd.Output()
		if err != nil {
			lastBootErr = err
			return
		}
		s := strings.TrimSpace(string(out))
		if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
			lastBootCached = t
			return
		}
		lastBootCached, lastBootErr = time.Parse(time.RFC3339, s)
	})
	return lastBootCached, lastBootErr
}

type psEvent struct {
	TimeUTC string `json:"timeUtc"`
	EventID uint32 `json:"eventId"`
	Message string `json:"message"`
}

func recentRebootEvents(max int) ([]RebootEvent, error) {
	if max <= 0 {
		max = 10
	}
	script := `
$ErrorActionPreference='Stop'
Get-WinEvent -FilterHashtable @{LogName='System'; Id=6005,6006,6008,1074} -MaxEvents ` + strconv.Itoa(max) + ` |
  ForEach-Object {
    $msg = ($_.Message -replace '\s+',' ')
    if ($msg.Length -gt 200) { $msg = $msg.Substring(0,200) }
    [pscustomobject]@{
      timeUtc = $_.TimeCreated.ToUniversalTime().ToString('o')
      eventId = [uint32]$_.Id
      message = $msg
    }
  } | ConvertTo-Json -Compress
`
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script)
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	raw := strings.TrimSpace(string(out))
	if raw == "" {
		return nil, nil
	}
	if strings.HasPrefix(raw, "[") {
		var rows []psEvent
		if err := json.Unmarshal([]byte(raw), &rows); err != nil {
			return nil, err
		}
		return mapEvents(rows), nil
	}
	var one psEvent
	if err := json.Unmarshal([]byte(raw), &one); err != nil {
		return nil, err
	}
	return mapEvents([]psEvent{one}), nil
}

func mapEvents(rows []psEvent) []RebootEvent {
	out := make([]RebootEvent, 0, len(rows))
	for _, r := range rows {
		out = append(out, RebootEvent{TimeUTC: r.TimeUTC, EventID: r.EventID, Message: r.Message})
	}
	return out
}

type psHotFix struct {
	ID          string `json:"id"`
	InstalledOn string `json:"installedOn"`
	Description string `json:"description"`
}

func recentHotFixes(max int) ([]HotFix, error) {
	if max <= 0 {
		max = 8
	}
	script := `
$ErrorActionPreference='Stop'
Get-HotFix | Sort-Object InstalledOn -Descending | Select-Object -First ` + strconv.Itoa(max) + ` |
  ForEach-Object {
    [pscustomobject]@{
      id = $_.HotFixID
      installedOn = if ($_.InstalledOn) { $_.InstalledOn.ToString('yyyy-MM-dd') } else { '' }
      description = [string]$_.Description
    }
  } | ConvertTo-Json -Compress
`
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script)
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	raw := strings.TrimSpace(string(out))
	if raw == "" {
		return nil, nil
	}
	if strings.HasPrefix(raw, "[") {
		var rows []psHotFix
		if err := json.Unmarshal([]byte(raw), &rows); err != nil {
			return nil, err
		}
		return mapHotFixes(rows), nil
	}
	var one psHotFix
	if err := json.Unmarshal([]byte(raw), &one); err != nil {
		return nil, err
	}
	return mapHotFixes([]psHotFix{one}), nil
}

func mapHotFixes(rows []psHotFix) []HotFix {
	out := make([]HotFix, 0, len(rows))
	for _, r := range rows {
		out = append(out, HotFix{ID: r.ID, InstalledOn: r.InstalledOn, Description: r.Description})
	}
	return out
}

package agentupgrade

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/agent"
	"github.com/fenpod/fenpod/packages/fenpod/internal/provision"
)

const (
	GuestUpgradePath   = `C:\ProgramData\fenpod\catalog-staging\fenpod-agent-upgrade.exe`
	GuestUpgradeRunner = `C:\ProgramData\fenpod\catalog-staging\fenpod-agent-upgrade-runner.ps1`
	GuestAgentConfig   = `C:\ProgramData\FenpodAgent\config.json`
	GuestServiceName   = "FenpodAgent"
)

type Options struct {
	Client       *agent.Client
	HostBinary   string
	GuestPath    string
	WaitTimeout  time.Duration
	PollInterval time.Duration
	// Injectables
	Sleep func(time.Duration)
}

type Result struct {
	OK             bool   `json:"ok"`
	Implementation string `json:"implementation"`
	Detail         string `json:"detail,omitempty"`
	HostSHA256     string `json:"host_sha256,omitempty"`
	GuestSHA256    string `json:"guest_sha256,omitempty"`
	SawDown        bool   `json:"saw_down"`
}

func sha256File(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

func guestBinarySHA(c *agent.Client) string {
	info := c.Info(30 * time.Second)
	if info == nil || info.Raw == nil {
		return ""
	}
	deploy, _ := info.Raw["deploy"].(map[string]any)
	if deploy == nil {
		return ""
	}
	s, _ := deploy["binary_sha256"].(string)
	return strings.ToLower(strings.TrimSpace(s))
}

func guestBinarySHARetry(c *agent.Client, attempts int, sleep func(time.Duration)) string {
	if attempts < 1 {
		attempts = 1
	}
	for i := 0; i < attempts; i++ {
		if sha := guestBinarySHA(c); sha != "" {
			return sha
		}
		if sleep != nil && i+1 < attempts {
			sleep(2 * time.Second)
		}
	}
	return ""
}

func psQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func spawnUpgrade(c *agent.Client, guestPath string) agent.TaskRunResult {
	script := "$ErrorActionPreference = 'Stop'\n" +
		"$src = " + psQuote(guestPath) + "\n" +
		"$cfg = " + psQuote(GuestAgentConfig) + "\n" +
		"Start-Process -FilePath $src -ArgumentList @(" +
		"'upgrade', '--source', $src, '--config', $cfg, " +
		"'--service-name', " + psQuote(GuestServiceName) +
		") -WindowStyle Hidden\n" +
		"exit 0\n"
	_ = c.WriteFile(GuestUpgradeRunner, []byte(script))
	return c.RunTask("fenpod.guest-script", map[string]any{"script_path": GuestUpgradeRunner}, 60*time.Second)
}

// Upgrade stages host agent binary onto the guest and waits for restart + ready.
func Upgrade(opts Options) Result {
	res := Result{Implementation: "go"}
	client := opts.Client
	if client == nil {
		res.Detail = "agent client required"
		return res
	}
	hostBin := opts.HostBinary
	if hostBin == "" {
		p, err := provision.ResolveFenpodAgentBinary()
		if err != nil {
			res.Detail = err.Error()
			return res
		}
		hostBin = p
	}
	guestPath := opts.GuestPath
	if guestPath == "" {
		guestPath = GuestUpgradePath
	}
	wait := opts.WaitTimeout
	if wait <= 0 {
		wait = 300 * time.Second
	}
	poll := opts.PollInterval
	if poll <= 0 {
		poll = 3 * time.Second
	}
	sleep := opts.Sleep
	if sleep == nil {
		sleep = time.Sleep
	}

	hostSHA, err := sha256File(hostBin)
	if err != nil {
		res.Detail = err.Error()
		return res
	}
	res.HostSHA256 = hostSHA

	if guestSHA := guestBinarySHARetry(client, 3, sleep); guestSHA != "" && guestSHA == hostSHA {
		res.OK = true
		res.GuestSHA256 = guestSHA
		res.Detail = "guest agent already matches host binary"
		return res
	}

	raw, err := os.ReadFile(hostBin)
	if err != nil {
		res.Detail = err.Error()
		return res
	}
	if err := client.WriteFileWithTimeout(guestPath, raw, 300*time.Second); err != nil {
		res.Detail = fmt.Sprintf("failed to stage agent binary on guest: %v", err)
		return res
	}

	run := spawnUpgrade(client, guestPath)
	spawnFailed := !run.OK
	if spawnFailed {
		// Continue waiting — Python warns and still polls; fail closed if never went down.
		res.Detail = fmt.Sprintf("upgrade runner exit=%d; waiting for restart", run.ExitCode)
	}

	deadline := time.Now().Add(wait)
	last := "agent did not become healthy after upgrade"
	for time.Now().Before(deadline) {
		if !client.Health(minDur(poll, 5*time.Second)) {
			res.SawDown = true
			last = "agent health down (upgrade in progress)"
			sleep(poll)
			continue
		}
		// Prefer SHA match + health over /v1/ready — during first-boot SetupComplete
		// (or a failed SetupComplete) ready stays false while early-serve is fine.
		guestSHA := guestBinarySHA(client)
		res.GuestSHA256 = guestSHA
		if guestSHA != "" && guestSHA == hostSHA {
			res.OK = true
			ok, detail := client.ReadyDetail(minDur(poll, 5*time.Second))
			if ok {
				// The binary differed when it was staged: it was replaced, even when
				// the restart was too quick for a health poll to see the agent down.
				res.Detail = "guest agent upgraded: it now runs the host's binary"
			} else if detail != "" {
				res.Detail = "guest agent binary matches (ready deferred: " + detail + ")"
			} else {
				res.Detail = "guest agent binary matches (ready deferred)"
			}
			return res
		}
		ok, detail := client.ReadyDetail(minDur(poll, 15*time.Second))
		if ok {
			if guestSHA != "" {
				if res.SawDown {
					res.Detail = fmt.Sprintf(
						"guest agent upgrade finished but binary SHA256 mismatch (guest=%s… expected=%s…). Check C:\\ProgramData\\FenpodAgent\\logs\\upgrade.log",
						guestSHA[:min(12, len(guestSHA))], hostSHA[:min(12, len(hostSHA))],
					)
					return res
				}
				last = "agent healthy; waiting for upgrade to replace binary"
				sleep(poll)
				continue
			}
			if res.SawDown {
				res.OK = true
				return res
			}
			last = "agent healthy; waiting for upgrade restart or deploy.binary_sha256"
			sleep(poll)
			continue
		}
		if detail != "" {
			last = detail
		} else if guestSHA != "" {
			last = "agent healthy; waiting for upgrade to replace binary"
		}
		sleep(poll)
	}
	// Final SHA check: spawn can be a no-op when already current, and /v1/info can
	// briefly omit deploy while the agent is busy.
	if guestSHA := guestBinarySHARetry(client, 3, sleep); guestSHA != "" {
		res.GuestSHA256 = guestSHA
		if guestSHA == hostSHA {
			res.OK = true
			res.Detail = "guest agent upgraded: it now runs the host's binary"
			return res
		}
	}
	if spawnFailed && !res.SawDown {
		res.Detail = fmt.Sprintf(
			"agent upgrade spawn failed (exit=%d) and health never dropped; last=%s",
			run.ExitCode, last,
		)
		return res
	}
	res.Detail = last
	return res
}

func minDur(a, b time.Duration) time.Duration {
	if a < b {
		return a
	}
	return b
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

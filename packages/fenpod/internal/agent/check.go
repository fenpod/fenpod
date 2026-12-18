package agent

import (
	"fmt"
	"time"
)

type CheckResult struct {
	OK             bool   `json:"ok"`
	Backend        string `json:"backend"`
	VMDir          string `json:"vm_dir,omitempty"`
	Health         bool   `json:"health"`
	Ready          bool   `json:"ready"`
	ReadyVia       string `json:"ready_via,omitempty"`
	Error          string `json:"error,omitempty"`
	Implementation string `json:"implementation"`
}

// CheckGuest probes agent /health and /v1/ready for a VM dir.
func CheckGuest(vmDir string, timeout time.Duration) CheckResult {
	c, err := ClientForVMDir(vmDir)
	if err != nil {
		return CheckResult{
			Backend: "agent", VMDir: vmDir, Implementation: "go", Error: err.Error(),
		}
	}
	return CheckGuestClient(&c, vmDir, timeout)
}

// CheckGuestClient is the injectable probe used by tests and CLI.
func CheckGuestClient(c *Client, vmDir string, timeout time.Duration) CheckResult {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	res := CheckResult{Backend: "agent", VMDir: vmDir, Implementation: "go"}
	if c == nil {
		res.Error = "agent client required"
		return res
	}
	res.Health = c.Health(timeout)
	ok, via := c.ReadyDetail(timeout)
	res.Ready = ok
	res.ReadyVia = via
	res.OK = res.Health && res.Ready
	if !res.OK && res.Error == "" {
		res.Error = fmt.Sprintf("health=%v ready=%v via=%s", res.Health, res.Ready, res.ReadyVia)
	}
	return res
}

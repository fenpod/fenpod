package hostdetect

import (
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// Result is the outcome of detecting a catalog host tool on PATH.
type Result struct {
	Installed bool   `json:"installed"`
	Version   string `json:"version,omitempty"`
	Detail    string `json:"detail"`
}

var digitsRE = regexp.MustCompile(`\d+`)

// MeetsMinVersion compares numeric prefixes (up to 3 components). Empty min → true.
func MeetsMinVersion(minVersion, observed string) bool {
	minVersion = strings.TrimSpace(minVersion)
	if minVersion == "" {
		return true
	}
	nums := digitParts(observed, 3)
	need := digitParts(minVersion, 3)
	if len(nums) == 0 || len(need) == 0 {
		return true
	}
	for len(nums) < len(need) {
		nums = append(nums, 0)
	}
	for len(need) < len(nums) {
		need = append(need, 0)
	}
	for i := range need {
		if nums[i] > need[i] {
			return true
		}
		if nums[i] < need[i] {
			return false
		}
	}
	return true
}

func digitParts(s string, max int) []int {
	raw := digitsRE.FindAllString(s, max)
	out := make([]int, 0, len(raw))
	for _, p := range raw {
		n := 0
		for _, c := range p {
			n = n*10 + int(c-'0')
		}
		out = append(out, n)
	}
	return out
}

func normalizeKey(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	prevDash := false
	for _, r := range s {
		ok := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
		if ok {
			b.WriteRune(r)
			prevDash = false
			continue
		}
		if !prevDash {
			b.WriteByte('-')
			prevDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

func qemuVersionLine(lookPath func(string) (string, error), runVersion func(string) (string, error)) string {
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	if runVersion == nil {
		runVersion = func(bin string) (string, error) {
			cmd := exec.Command(bin, "--version")
			out, err := cmd.CombinedOutput()
			if err != nil {
				return "", err
			}
			line := strings.TrimSpace(strings.SplitN(string(out), "\n", 2)[0])
			return line, nil
		}
	}
	for _, name := range []string{"qemu-system-aarch64", "qemu-system-x86_64"} {
		bin, err := lookPath(name)
		if err != nil || bin == "" {
			continue
		}
		line, err := runVersion(bin)
		if err == nil && line != "" {
			return line
		}
	}
	return ""
}

// Options allows tests to inject PATH / version probes.
type Options struct {
	LookPath   func(string) (string, error)
	RunVersion func(bin string) (string, error)
	Timeout    time.Duration // reserved; Command uses default for now
}

// Detect reports whether a host tool appears installed (catalog detect block).
func Detect(toolID string, detect map[string]any, minVersion string, opts Options) Result {
	key := normalizeKey(toolID)
	look := opts.LookPath
	if look == nil {
		look = exec.LookPath
	}

	if detect == nil {
		if key == "qemu" {
			if ver := qemuVersionLine(look, opts.RunVersion); ver != "" {
				return Result{Installed: true, Version: ver, Detail: "QEMU found"}
			}
			return Result{Installed: false, Detail: "qemu-system-* not found"}
		}
		return Result{Installed: false, Detail: "no detect block in catalog"}
	}

	cmd := strings.TrimSpace(strOf(detect["command"]))
	if cmd == "" {
		return Result{Installed: false, Detail: "empty detect.command"}
	}
	binName := strings.Fields(cmd)[0]
	if _, err := look(binName); err != nil {
		return Result{Installed: false, Detail: "'" + cmd + "' not on PATH"}
	}

	if strings.HasPrefix(cmd, "qemu-system") {
		ver := qemuVersionLine(look, opts.RunVersion)
		if ver == "" {
			return Result{Installed: false, Detail: "qemu failed"}
		}
		if !MeetsMinVersion(minVersion, ver) {
			return Result{Installed: true, Version: ver, Detail: "below min_version " + minVersion}
		}
		return Result{Installed: true, Version: ver, Detail: "ok"}
	}

	return Result{Installed: true, Detail: cmd + " present on PATH"}
}

func strOf(v any) string {
	s, _ := v.(string)
	return s
}

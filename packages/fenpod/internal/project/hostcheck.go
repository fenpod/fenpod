package project

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"
)

const stepHostCheck = "host-check"

// HostChecks is a declarative host-side check file (deploy step kind "host-check"):
// HTTP probes and workspace file assertions, so projects need no test code.
//
//	[[http]]
//	name = "webapp"
//	url = "http://${APP_HOST:-127.0.0.1}:${APP_WEB_PORT:-8080}/"
//	expect = ["2xx", "3xx"]        # status classes or exact codes; default 2xx/3xx
//	timeout_sec = 15
//
//	[[file]]
//	path = "scripts/checkout.sh"   # relative to the workspace
//	executable = true
//
//	[[contains]]
//	path = ".gitignore"
//	any_line = ["repo", "repo/"]
type HostChecks struct {
	HTTP     []HTTPCheck     `toml:"http"`
	File     []FileCheck     `toml:"file"`
	Contains []ContainsCheck `toml:"contains"`
}

type HTTPCheck struct {
	Name       string   `toml:"name"`
	URL        string   `toml:"url"`
	Expect     []string `toml:"expect"`
	TimeoutSec int      `toml:"timeout_sec"`
}

type FileCheck struct {
	Path       string `toml:"path"`
	Executable bool   `toml:"executable"`
}

type ContainsCheck struct {
	Path    string   `toml:"path"`
	AnyLine []string `toml:"any_line"`
}

// HostCheckResult is one check outcome.
type HostCheckResult struct {
	Name   string
	OK     bool
	Detail string
}

var envRefRE = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)(:-([^}]*))?\}`)

// ExpandEnvDefault expands ${VAR} and ${VAR:-default} (default used when VAR is unset or empty).
func ExpandEnvDefault(s string) string {
	return envRefRE.ReplaceAllStringFunc(s, func(m string) string {
		sub := envRefRE.FindStringSubmatch(m)
		if v := os.Getenv(sub[1]); v != "" {
			return v
		}
		return sub[3]
	})
}

// StatusAllowed reports whether code matches any expect entry ("2xx" class or exact code).
// An empty expect list means 2xx or 3xx.
func StatusAllowed(code int, expect []string) bool {
	if len(expect) == 0 {
		return code >= 200 && code < 400
	}
	for _, e := range expect {
		e = strings.ToLower(strings.TrimSpace(e))
		if len(e) == 3 && strings.HasSuffix(e, "xx") && e[0] >= '1' && e[0] <= '5' {
			if code/100 == int(e[0]-'0') {
				return true
			}
			continue
		}
		if n, err := strconv.Atoi(e); err == nil && n == code {
			return true
		}
	}
	return false
}

// LoadHostChecks reads a host-check TOML file.
func LoadHostChecks(path string) (HostChecks, error) {
	var hc HostChecks
	raw, err := os.ReadFile(path)
	if err != nil {
		return hc, fmt.Errorf("host-check file: %w", err)
	}
	if err := toml.Unmarshal(raw, &hc); err != nil {
		return hc, fmt.Errorf("host-check file %s: %w", path, err)
	}
	if len(hc.HTTP)+len(hc.File)+len(hc.Contains) == 0 {
		return hc, fmt.Errorf("host-check file %s declares no checks", path)
	}
	return hc, nil
}

// RunHostChecks evaluates every check (no short-circuit) relative to workspace.
func RunHostChecks(hc HostChecks, workspace string) []HostCheckResult {
	var out []HostCheckResult
	// Redirects are reported as-is (3xx), like urllib with a status-class expectation.
	for _, c := range hc.HTTP {
		url := ExpandEnvDefault(c.URL)
		name := c.Name
		if name == "" {
			name = url
		}
		timeout := time.Duration(c.TimeoutSec) * time.Second
		if timeout <= 0 {
			timeout = 15 * time.Second
		}
		client := &http.Client{
			Timeout:       timeout,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}
		resp, err := client.Get(url)
		if err != nil {
			out = append(out, HostCheckResult{"http " + name, false, err.Error()})
			continue
		}
		resp.Body.Close()
		ok := StatusAllowed(resp.StatusCode, c.Expect)
		out = append(out, HostCheckResult{"http " + name, ok, fmt.Sprintf("%s -> HTTP %d", url, resp.StatusCode)})
	}
	for _, c := range hc.File {
		p := filepath.Join(workspace, c.Path)
		st, err := os.Stat(p)
		switch {
		case err != nil || st.IsDir():
			out = append(out, HostCheckResult{"file " + c.Path, false, "missing"})
		case c.Executable && st.Mode()&0o111 == 0:
			out = append(out, HostCheckResult{"file " + c.Path, false, "not executable"})
		default:
			out = append(out, HostCheckResult{"file " + c.Path, true, "present"})
		}
	}
	for _, c := range hc.Contains {
		raw, err := os.ReadFile(filepath.Join(workspace, c.Path))
		if err != nil {
			out = append(out, HostCheckResult{"contains " + c.Path, false, "missing"})
			continue
		}
		found := ""
		for _, line := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
			for _, want := range c.AnyLine {
				if strings.TrimSpace(line) == want {
					found = want
				}
			}
		}
		if found != "" {
			out = append(out, HostCheckResult{"contains " + c.Path, true, fmt.Sprintf("has line %q", found)})
		} else {
			out = append(out, HostCheckResult{"contains " + c.Path, false, fmt.Sprintf("none of %q", c.AnyLine)})
		}
	}
	return out
}

// RunHostCheck runs one host-check deploy step (recipe = checks file, relative to the
// workspace; default checks/host-checks.toml) and prints PASS/FAIL lines.
func RunHostCheck(p Project, step DeployStep) (int, error) {
	recipe := strings.TrimSpace(step.Recipe)
	if recipe == "" {
		recipe = filepath.Join("checks", "host-checks.toml")
	}
	path := recipe
	if !filepath.IsAbs(path) {
		path = filepath.Join(p.WorkspaceRoot, recipe)
	}
	hc, err := LoadHostChecks(path)
	if err != nil {
		return 1, err
	}
	failed := 0
	for _, r := range RunHostChecks(hc, p.WorkspaceRoot) {
		status := "PASS"
		if !r.OK {
			status = "FAIL"
			failed++
		}
		fmt.Fprintf(os.Stderr, "  %s %s: %s\n", status, r.Name, r.Detail)
	}
	if failed > 0 {
		return 1, fmt.Errorf("host-check: %d check(s) failed (%s)", failed, recipe)
	}
	return 0, nil
}

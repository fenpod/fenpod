// Package iissite deploys a published tree as an IIS site: mirror the files, write
// generated config, then (re)create the app pool, site, ACLs and firewall rule.
// It drives appcmd/icacls/netsh directly, so it needs no PowerShell modules.
package iissite

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// AppPool settings; nil pointers keep the IIS default.
type AppPool struct {
	ManagedRuntime         *string `json:"managed_runtime,omitempty"` // "" = No Managed Code, "v4.0"
	StartMode              string  `json:"start_mode,omitempty"`      // OnDemand | AlwaysRunning
	IdleTimeoutMinutes     *int    `json:"idle_timeout_minutes,omitempty"`
	PeriodicRestartMinutes *int    `json:"periodic_restart_minutes,omitempty"`
}

// Spec describes the desired site.
type Spec struct {
	Name           string                    `json:"name"`
	PhysicalPath   string                    `json:"physical_path"`
	Port           int                       `json:"port"`
	AppPool        AppPool                   `json:"app_pool,omitempty"`
	PreloadEnabled bool                      `json:"preload_enabled,omitempty"`
	SourceDir      string                    `json:"source_dir,omitempty"`     // mirrored into PhysicalPath
	ExcludeDirs    []string                  `json:"exclude_dirs,omitempty"`   // top-level dirs kept in PhysicalPath (e.g. logs)
	Files          map[string]string         `json:"files,omitempty"`          // relative path -> content
	JSONSet        map[string]map[string]any `json:"json_set,omitempty"`       // relative json file -> dotted key -> value
	GrantModify    []string                  `json:"grant_modify,omitempty"`   // relative dirs writable by the pool identity
	Firewall       bool                      `json:"firewall,omitempty"`       // inbound TCP allow rule for Port
	StopProcesses  []string                  `json:"stop_processes,omitempty"` // image names holding files open (out-of-process hosting)
}

// Result reports what was done.
type Result struct {
	Site         string `json:"site"`
	URL          string `json:"url"`
	PhysicalPath string `json:"physical_path"`
	FilesCopied  int    `json:"files_copied"`
	FilesRemoved int    `json:"files_removed"`
}

// Runner executes an external command and returns its exit code and combined output.
type Runner interface {
	Run(name string, args ...string) (code int, output string, err error)
}

// Tools are the executables the deployment drives.
type Tools struct {
	AppCmd, Icacls, Netsh, Taskkill string
}

// Validate checks the spec before anything is touched.
func (s Spec) Validate() error {
	if strings.TrimSpace(s.Name) == "" {
		return fmt.Errorf("name required")
	}
	if strings.ContainsAny(s.Name, `"/\`) {
		return fmt.Errorf("name %q must not contain quotes or slashes", s.Name)
	}
	if strings.TrimSpace(s.PhysicalPath) == "" {
		return fmt.Errorf("physical_path required")
	}
	if s.Port < 1 || s.Port > 65535 {
		return fmt.Errorf("port %d out of range", s.Port)
	}
	for rel := range s.Files {
		if !isSafeRel(rel) {
			return fmt.Errorf("files: %q must be a relative path inside the site", rel)
		}
	}
	for rel := range s.JSONSet {
		if !isSafeRel(rel) {
			return fmt.Errorf("json_set: %q must be a relative path inside the site", rel)
		}
	}
	for _, rel := range append(append([]string{}, s.GrantModify...), s.ExcludeDirs...) {
		if !isSafeRel(rel) {
			return fmt.Errorf("%q must be a relative path inside the site", rel)
		}
	}
	return nil
}

func isSafeRel(rel string) bool {
	clean := filepath.ToSlash(filepath.Clean(strings.ReplaceAll(rel, `\`, "/")))
	return clean != "" && clean != "." && !strings.HasPrefix(clean, "/") &&
		!strings.HasPrefix(clean, "../") && clean != ".." && !strings.Contains(clean, ":")
}

func relPath(root, rel string) string {
	return filepath.Join(root, filepath.FromSlash(strings.ReplaceAll(rel, `\`, "/")))
}

// Apply brings the site to the desired state.
func Apply(spec Spec, tools Tools, run Runner) (Result, error) {
	res := Result{Site: spec.Name, PhysicalPath: spec.PhysicalPath, URL: "http://localhost:" + strconv.Itoa(spec.Port)}
	if err := spec.Validate(); err != nil {
		return res, err
	}
	pool := spec.Name

	// 1. Release file locks: stop the site, its pool and any out-of-process workers.
	_, _, _ = run.Run(tools.AppCmd, "stop", "site", "/site.name:"+spec.Name)
	_, _, _ = run.Run(tools.AppCmd, "stop", "apppool", "/apppool.name:"+pool)
	for _, image := range spec.StopProcesses {
		_, _, _ = run.Run(tools.Taskkill, "/F", "/IM", image)
	}

	// 2. Content and generated configuration.
	if err := os.MkdirAll(spec.PhysicalPath, 0o755); err != nil {
		return res, err
	}
	if spec.SourceDir != "" {
		copied, removed, err := mirrorWithRetry(spec.SourceDir, spec.PhysicalPath, spec.ExcludeDirs)
		if err != nil {
			return res, fmt.Errorf("copy site content: %w", err)
		}
		res.FilesCopied, res.FilesRemoved = copied, removed
	}
	for rel, content := range spec.Files {
		target := relPath(spec.PhysicalPath, rel)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return res, err
		}
		if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
			return res, err
		}
	}
	for rel, sets := range spec.JSONSet {
		if err := SetJSONValues(relPath(spec.PhysicalPath, rel), sets); err != nil {
			return res, fmt.Errorf("json_set %s: %w", rel, err)
		}
	}
	for _, rel := range spec.GrantModify {
		if err := os.MkdirAll(relPath(spec.PhysicalPath, rel), 0o755); err != nil {
			return res, err
		}
	}

	// 3. App pool.
	if _, out, _ := run.Run(tools.AppCmd, "list", "apppool", "/name:"+pool); !strings.Contains(out, `"`+pool+`"`) {
		if err := must(run, tools.AppCmd, "add", "apppool", "/name:"+pool); err != nil {
			return res, err
		}
	}
	if args := appPoolSetArgs(pool, spec.AppPool); len(args) > 0 {
		if err := must(run, tools.AppCmd, args...); err != nil {
			return res, err
		}
	}

	// 4. Site (recreated so bindings and path always match the spec).
	if _, out, _ := run.Run(tools.AppCmd, "list", "site", "/name:"+spec.Name); strings.Contains(out, `"`+spec.Name+`"`) {
		if err := must(run, tools.AppCmd, "delete", "site", spec.Name); err != nil {
			return res, err
		}
	}
	if err := must(run, tools.AppCmd, "add", "site", "/name:"+spec.Name,
		fmt.Sprintf("/bindings:http/*:%d:", spec.Port), "/physicalPath:"+spec.PhysicalPath); err != nil {
		return res, err
	}
	appArgs := []string{"set", "app", spec.Name + "/", "/applicationPool:" + pool}
	if spec.PreloadEnabled {
		appArgs = append(appArgs, "/preloadEnabled:true")
	}
	if err := must(run, tools.AppCmd, appArgs...); err != nil {
		return res, err
	}

	// 5. ACLs and firewall.
	for _, rel := range spec.GrantModify {
		if err := must(run, tools.Icacls, relPath(spec.PhysicalPath, rel),
			"/grant", `IIS AppPool\`+pool+":(OI)(CI)M", "/T", "/Q"); err != nil {
			return res, err
		}
	}
	if spec.Firewall {
		rule := fmt.Sprintf("Fenpod %s (%d)", spec.Name, spec.Port)
		if code, _, _ := run.Run(tools.Netsh, "advfirewall", "firewall", "show", "rule", "name="+rule); code != 0 {
			if err := must(run, tools.Netsh, "advfirewall", "firewall", "add", "rule", "name="+rule,
				"dir=in", "action=allow", "protocol=TCP", "localport="+strconv.Itoa(spec.Port)); err != nil {
				return res, err
			}
		}
	}

	// 6. Start.
	_, _, _ = run.Run(tools.AppCmd, "start", "apppool", "/apppool.name:"+pool)
	if err := must(run, tools.AppCmd, "start", "site", "/site.name:"+spec.Name); err != nil {
		return res, err
	}
	return res, nil
}

func must(run Runner, name string, args ...string) error {
	code, out, err := run.Run(name, args...)
	if err != nil || code != 0 {
		return fmt.Errorf("%s %s: exit %d: %s", filepath.Base(name), strings.Join(args, " "), code, strings.TrimSpace(out))
	}
	return nil
}

func appPoolSetArgs(pool string, p AppPool) []string {
	var props []string
	if p.ManagedRuntime != nil {
		props = append(props, "/managedRuntimeVersion:"+*p.ManagedRuntime)
	}
	if p.StartMode != "" {
		props = append(props, "/startMode:"+p.StartMode)
	}
	if p.IdleTimeoutMinutes != nil {
		props = append(props, "/processModel.idleTimeout:"+minutesSpan(*p.IdleTimeoutMinutes))
	}
	if p.PeriodicRestartMinutes != nil {
		props = append(props, "/recycling.periodicRestart.time:"+minutesSpan(*p.PeriodicRestartMinutes))
	}
	// Windows on ARM defaults app pools to x64 emulation. The ARM64 AspNetCoreModuleV2
	// DLL cannot load into an emulated AMD64 w3wp (event 2282 → 503 / pool stop).
	if runtime.GOARCH == "arm64" {
		props = append(props, "/enableEmulationOnWinArm64:false")
	}
	if len(props) == 0 {
		return nil
	}
	return append([]string{"set", "apppool", "/apppool.name:" + pool}, props...)
}

func minutesSpan(minutes int) string {
	if minutes < 0 {
		minutes = 0
	}
	return fmt.Sprintf("%02d:%02d:00", minutes/60, minutes%60)
}

// mirrorWithRetry tolerates workers that take a moment to release their files.
func mirrorWithRetry(src, dst string, exclude []string) (copied, removed int, err error) {
	for attempt := 0; attempt < 10; attempt++ {
		if copied, removed, err = MirrorTree(src, dst, exclude); err == nil {
			return copied, removed, nil
		}
		time.Sleep(time.Second)
	}
	return copied, removed, err
}

// MirrorTree makes dst match src, keeping the excluded top-level directories of dst.
func MirrorTree(src, dst string, excludeTopLevel []string) (copied, removed int, err error) {
	keep := map[string]bool{}
	for _, e := range excludeTopLevel {
		keep[strings.ToLower(filepath.Clean(e))] = true
	}
	info, err := os.Stat(src)
	if err != nil || !info.IsDir() {
		return 0, 0, fmt.Errorf("source dir not found: %s", src)
	}
	wanted := map[string]bool{}
	err = filepath.WalkDir(src, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, _ := filepath.Rel(src, path)
		if rel == "." {
			return nil
		}
		wanted[strings.ToLower(rel)] = true
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if err := copyFile(path, target); err != nil {
			return err
		}
		copied++
		return nil
	})
	if err != nil {
		return copied, removed, err
	}
	// Remove what the source no longer has (deepest first), except excluded top-level dirs.
	var stale []string
	_ = filepath.WalkDir(dst, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		rel, _ := filepath.Rel(dst, path)
		if rel == "." {
			return nil
		}
		top := strings.ToLower(strings.Split(filepath.ToSlash(rel), "/")[0])
		if keep[top] {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !wanted[strings.ToLower(rel)] {
			stale = append(stale, path)
			if d.IsDir() {
				return filepath.SkipDir
			}
		}
		return nil
	})
	for _, path := range stale {
		if err := os.RemoveAll(path); err != nil {
			return copied, removed, err
		}
		removed++
	}
	return copied, removed, nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// SetJSONValues updates dotted keys (e.g. "SumexProxy.Drug.Url") in a JSON object file,
// leaving every other setting as it was.
func SetJSONValues(path string, sets map[string]any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	// Tolerate a UTF-8 BOM, which .NET tooling often writes.
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return fmt.Errorf("parse: %w", err)
	}
	for dotted, value := range sets {
		parts := strings.Split(dotted, ".")
		node := doc
		for _, key := range parts[:len(parts)-1] {
			child, ok := node[key].(map[string]any)
			if !ok {
				return fmt.Errorf("key %q: %q is not an object", dotted, key)
			}
			node = child
		}
		node[parts[len(parts)-1]] = value
	}
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(out, '\n'), 0o644)
}

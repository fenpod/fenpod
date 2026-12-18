package prefetch

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/catalog"
	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
	"github.com/fenpod/fenpod/packages/fenpod/internal/state"
)

// Result summarizes a prefetch pass (best-effort; never fails the caller).
type Result struct {
	OK             bool     `json:"ok"`
	Implementation string   `json:"implementation"`
	CatalogOK      int      `json:"catalog_ok"`
	CatalogSkip    int      `json:"catalog_skip"`
	MirrorStaged   int      `json:"mirror_staged"`
	MirrorSkipped  int      `json:"mirror_skipped"`
	Warnings       []string `json:"warnings,omitempty"`
	Message        string   `json:"message"`
}

var (
	mu     sync.Mutex
	active *sync.WaitGroup
)

// CatalogEnabled mirrors FENPOD_PREFETCH_HOST_CATALOG (default on).
func CatalogEnabled() bool {
	return env.DefaultOn("PREFETCH_HOST_CATALOG")
}

// MirrorEnabled is always false in Community. Host network-cache prefetch is a
// Fenpod Pro extension (fenpod-pro/hostmirror).
func MirrorEnabled() bool {
	return false
}

// Options drives host-side staging while the guest OS installs.
type Options struct {
	HarnessRoot string
	Workspace   string
	StatePath   string
	ExtraMerge  []string
	Force       bool
	GuestArch   string
}

// ResolveStatePath picks the project state file when StatePath is empty.
// Prefers fenpod.toml [state] file (e.g. billing-dev.yaml), then state/target.yaml.
func ResolveStatePath(proj *project.Project, explicit string) string {
	if s := strings.TrimSpace(explicit); s != "" {
		return s
	}
	if proj == nil {
		return ""
	}
	if p := state.ResolveStatePath(*proj); p != "" {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	cand := filepath.Join(proj.WorkspaceRoot, "state", "target.yaml")
	if st, err := os.Stat(cand); err == nil && !st.IsDir() {
		return cand
	}
	return ""
}

// Run stages exe/msi/zip catalog artifacts and optional host-mirror URL catalogs.
func Run(opts Options) Result {
	res := Result{OK: true, Implementation: "go"}
	if opts.StatePath == "" {
		res.Message = "no state path"
		return res
	}
	doc, err := state.LoadDocument(opts.StatePath)
	if err != nil {
		res.OK = false
		res.Warnings = append(res.Warnings, err.Error())
		res.Message = "state load failed"
		return res
	}
	specs := catalog.CollectInstallSpecStrings(doc)
	if len(specs) == 0 {
		res.Message = "no install specs"
		return res
	}
	merge := append([]string{}, opts.ExtraMerge...)
	merge = append(merge, state.CatalogMergePathsFromDoc(doc, opts.StatePath)...)
	cat, err := catalog.LoadMergedCatalog(catalog.LoadMergedOptions{
		Repo:         opts.HarnessRoot,
		Workspace:    opts.Workspace,
		ExtraPaths:   merge,
		PreferRemote: true,
	})
	if err != nil {
		res.OK = false
		res.Warnings = append(res.Warnings, err.Error())
		res.Message = "catalog load failed"
		return res
	}
	platform := catalog.HostPlatformFromRaw(runtime.GOOS, runtime.GOARCH)
	if _, err := catalog.ResolveInstallSpecs(cat, specs, platform); err != nil {
		res.OK = false
		res.Warnings = append(res.Warnings, err.Error())
		res.Message = "resolve failed"
		return res
	}

	if CatalogEnabled() {
		dl, err := catalog.DownloadArtifacts(catalog.DownloadOptions{
			Repo:     opts.HarnessRoot,
			Force:    opts.Force,
			Specs:    specs,
			Catalog:  cat,
			Platform: platform,
		})
		if err != nil {
			res.Warnings = append(res.Warnings, fmt.Sprintf("catalog prefetch: %v", err))
		}
		if dl != nil {
			switch rows := dl["results"].(type) {
			case []catalog.ArtifactDownloadRow:
				for _, r := range rows {
					if r.Skipped {
						res.CatalogSkip++
					} else if r.Error == "" {
						res.CatalogOK++
					}
				}
			case []any:
				for _, r := range rows {
					m, _ := r.(map[string]any)
					if m == nil {
						continue
					}
					if skip, _ := m["skipped"].(bool); skip {
						res.CatalogSkip++
					} else if errStr, _ := m["error"].(string); errStr == "" {
						res.CatalogOK++
					}
				}
			}
		}
	}

	res.Message = fmt.Sprintf(
		"prefetch catalog_ok=%d catalog_skip=%d mirror_staged=%d mirror_skipped=%d",
		res.CatalogOK, res.CatalogSkip, res.MirrorStaged, res.MirrorSkipped,
	)
	return res
}

// StartBackground runs prefetch in a daemon goroutine (idempotent while active).
func StartBackground(opts Options) {
	if !CatalogEnabled() && !MirrorEnabled() {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	if active != nil {
		return
	}
	wg := &sync.WaitGroup{}
	wg.Add(1)
	active = wg
	go func() {
		defer wg.Done()
		_ = Run(opts)
		mu.Lock()
		if active == wg {
			active = nil
		}
		mu.Unlock()
	}()
}

// Join waits briefly for an in-flight prefetch (timeoutSec <= 0 → no wait).
func Join(timeoutSec float64) {
	mu.Lock()
	wg := active
	mu.Unlock()
	if wg == nil || timeoutSec <= 0 {
		return
	}
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Duration(timeoutSec * float64(time.Second))):
	}
}

// ForProject builds Options from a loaded project (best-effort).
func ForProject(proj *project.Project, harnessRoot string) (Options, bool) {
	if proj == nil {
		return Options{}, false
	}
	sp := ResolveStatePath(proj, "")
	if sp == "" {
		return Options{}, false
	}
	hr := harnessRoot
	if hr == "" {
		hr = proj.HarnessRoot
	}
	return Options{
		HarnessRoot: hr,
		Workspace:   proj.WorkspaceRoot,
		StatePath:   sp,
		ExtraMerge:  append([]string{}, proj.CatalogMergePaths...),
	}, true
}

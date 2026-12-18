package catalog

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod/internal/imagedl"
	"github.com/fenpod/fenpod/packages/fenpod/internal/paths"
)

// StagingRoot returns `.cache/fenpod/catalog-staging` (Python catalog download parity).
func StagingRoot(repo string) string {
	if repo == "" {
		root, err := paths.ResolveHarnessRoot("")
		if err != nil {
			return filepath.Join(".cache", "fenpod", "catalog-staging")
		}
		repo = root
	}
	return filepath.Join(paths.FenpodHostCacheDirFrom(repo), "catalog-staging")
}

func ArtifactDir(pkg ResolvedPackage, repo string) string {
	return filepath.Join(StagingRoot(repo), pkg.PackageID, pkg.Version)
}

func StagedArtifactPath(pkg ResolvedPackage, repo string) string {
	install := pkg.Install
	fn := strOf(install["filename"])
	if fn == "" {
		u := strOf(install["url"])
		fn = filepath.Base(strings.Split(u, "?")[0])
	}
	if fn == "" || fn == "." || fn == "/" {
		fn = "download.bin"
	}
	return filepath.Join(ArtifactDir(pkg, repo), fn)
}

// URLsForInstall returns primary + fallback download URLs from an install block.
func URLsForInstall(install map[string]any) []string {
	if install == nil {
		return nil
	}
	var urls []string
	if primary := strings.TrimSpace(strOf(install["url"])); primary != "" {
		urls = append(urls, primary)
	}
	switch fb := install["url_fallbacks"].(type) {
	case []any:
		for _, u := range fb {
			s := strings.TrimSpace(fmt.Sprint(u))
			if s == "" {
				continue
			}
			seen := false
			for _, e := range urls {
				if e == s {
					seen = true
					break
				}
			}
			if !seen {
				urls = append(urls, s)
			}
		}
	case []string:
		for _, s := range fb {
			s = strings.TrimSpace(s)
			if s == "" {
				continue
			}
			seen := false
			for _, e := range urls {
				if e == s {
					seen = true
					break
				}
			}
			if !seen {
				urls = append(urls, s)
			}
		}
	}
	return urls
}

func urlsForPackage(pkg ResolvedPackage) []string {
	return URLsForInstall(pkg.Install)
}

// VerifyStagedArtifact checks SHA-256 / size for a host-staged installer.
func VerifyStagedArtifact(path string, install map[string]any) error {
	return verifyStagedFile(path, install)
}

func expectedSize(install map[string]any) int64 {
	for _, key := range []string{"content_length_bytes", "size_bytes"} {
		switch v := install[key].(type) {
		case int:
			if v > 0 {
				return int64(v)
			}
		case int64:
			if v > 0 {
				return v
			}
		case float64:
			if v > 0 {
				return int64(v)
			}
		}
	}
	return 0
}

func verifyStagedFile(path string, install map[string]any) error {
	st, err := os.Stat(path)
	if err != nil || st.IsDir() {
		return fmt.Errorf("missing staged file")
	}
	if err := imagedl.VerifySHA256(path, strOf(install["sha256"])); err != nil {
		return err
	}
	if want := expectedSize(install); want > 0 && st.Size() != want {
		return fmt.Errorf("size mismatch for %s: got %d want %d", path, st.Size(), want)
	}
	return nil
}

// ArtifactDownloadRow is one staged package outcome.
type ArtifactDownloadRow struct {
	Spec      string `json:"spec"`
	PackageID string `json:"package_id"`
	Version   string `json:"version"`
	Provider  string `json:"provider"`
	Path      string `json:"path,omitempty"`
	Skipped   bool   `json:"skipped,omitempty"`
	CacheHit  bool   `json:"cache_hit,omitempty"`
	Message   string `json:"message,omitempty"`
	Error     string `json:"error,omitempty"`
}

// DownloadOptions controls catalog download.
type DownloadOptions struct {
	Repo     string
	Force    bool
	DryRun   bool
	Specs    []string
	Catalog  map[string]any
	Platform HostPlatform
}

// StagedPair is a resolved package + local path.
type StagedPair struct {
	Package ResolvedPackage
	Path    string
}

// DownloadArtifacts resolves specs and stages exe/msi/zip providers.
func DownloadArtifacts(opts DownloadOptions) (map[string]any, error) {
	if opts.Catalog == nil {
		return nil, fmt.Errorf("catalog required")
	}
	if len(opts.Specs) == 0 {
		return nil, fmt.Errorf("no install specs to download")
	}
	platform := opts.Platform
	if platform.HostOS == "" {
		platform = HostPlatformFromRaw(runtime.GOOS, runtime.GOARCH)
	}
	pkgs, err := ResolveInstallSpecs(opts.Catalog, opts.Specs, platform)
	if err != nil {
		return nil, err
	}
	var results []ArtifactDownloadRow
	var staged []StagedPair
	failed := false
	for _, pkg := range pkgs {
		row := ArtifactDownloadRow{
			Spec: pkg.Spec.Raw, PackageID: pkg.PackageID, Version: pkg.Version, Provider: pkg.Provider,
		}
		if pkg.Provider != "exe" && pkg.Provider != "msi" && pkg.Provider != "zip" {
			row.Skipped = true
			row.Message = fmt.Sprintf("skip host download (provider=%s)", pkg.Provider)
			results = append(results, row)
			continue
		}
		urls := urlsForPackage(pkg)
		if len(urls) == 0 {
			row.Error = "no url in catalog version entry"
			results = append(results, row)
			failed = true
			continue
		}
		dest := StagedArtifactPath(pkg, opts.Repo)
		if opts.DryRun {
			row.Path = dest
			row.Message = fmt.Sprintf("would download ← %s", urls[0])
			results = append(results, row)
			continue
		}
		if !opts.Force {
			if err := verifyStagedFile(dest, pkg.Install); err == nil {
				row.Path = dest
				row.CacheHit = true
				row.Message = "cache hit (verified)"
				results = append(results, row)
				staged = append(staged, StagedPair{Package: pkg, Path: dest})
				continue
			}
			_ = os.Remove(dest)
		}
		var lastErr error
		ok := false
		for _, url := range urls {
			res, err := imagedl.DownloadResumable(url, dest, nil)
			if err != nil {
				lastErr = err
				continue
			}
			if !res.OK || strings.HasSuffix(res.Path, ".part") {
				lastErr = fmt.Errorf("%s", res.Message)
				continue
			}
			if err := verifyStagedFile(dest, pkg.Install); err != nil {
				_ = os.Remove(dest)
				lastErr = err
				continue
			}
			row.Path = dest
			row.Message = res.Message
			results = append(results, row)
			staged = append(staged, StagedPair{Package: pkg, Path: dest})
			ok = true
			break
		}
		if !ok {
			row.Error = "download failed"
			if lastErr != nil {
				row.Error = lastErr.Error()
			}
			results = append(results, row)
			failed = true
		}
	}
	out := map[string]any{
		"ok": !failed, "implementation": "go",
		"staging_root": StagingRoot(opts.Repo),
		"results":      results,
	}
	if len(staged) > 0 && !opts.DryRun {
		man, err := WriteStagingManifest(staged, opts.Repo)
		if err != nil {
			return out, err
		}
		out["manifest"] = man
	}
	if failed {
		return out, fmt.Errorf("one or more catalog downloads failed")
	}
	return out, nil
}

// WriteStagingManifest writes catalog-staging/manifest.json.
func WriteStagingManifest(staged []StagedPair, repo string) (string, error) {
	root := StagingRoot(repo)
	if err := os.MkdirAll(root, 0o755); err != nil {
		return "", err
	}
	rows := make([]map[string]any, 0, len(staged))
	for _, s := range staged {
		abs, err := filepath.Abs(s.Path)
		if err != nil {
			abs = s.Path
		}
		st, err := os.Stat(abs)
		if err != nil {
			return "", err
		}
		digest, err := imagedl.FileSHA256(abs)
		if err != nil {
			return "", err
		}
		rows = append(rows, map[string]any{
			"spec": s.Package.Spec.Raw, "package_id": s.Package.PackageID,
			"version": s.Package.Version, "provider": s.Package.Provider,
			"path": abs, "size_bytes": st.Size(), "sha256": digest,
		})
	}
	outPath := filepath.Join(root, "manifest.json")
	raw, err := json.MarshalIndent(map[string]any{"version": 1, "artifacts": rows}, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(outPath, append(raw, '\n'), 0o644); err != nil {
		return "", err
	}
	return outPath, nil
}

// ReadStagingManifest returns artifacts rows from manifest.json.
func ReadStagingManifest(repo string) []map[string]any {
	path := filepath.Join(StagingRoot(repo), "manifest.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var data map[string]any
	if json.Unmarshal(raw, &data) != nil {
		return nil
	}
	list, ok := data["artifacts"].([]any)
	if !ok {
		return nil
	}
	out := make([]map[string]any, 0, len(list))
	for _, r := range list {
		if m, ok := r.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

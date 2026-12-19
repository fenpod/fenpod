package catalog

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/fenpod/fenpod/packages/fenpod/internal/paths"
	"github.com/fenpod/fenpod/packages/fenpod/internal/trust"
)

var sourceNameRe = regexp.MustCompile(`^[a-z][a-z0-9._-]{0,63}$`)

// Source is one APT-style catalog origin (URL or local path).
type Source struct {
	Name             string   `json:"name"`
	URL              string   `json:"url,omitempty"`
	Path             string   `json:"path,omitempty"`
	SignatureURL     string   `json:"signature_url,omitempty"`
	RequireSignature bool     `json:"require_signature,omitempty"`
	TrustedKeyIDs    []string `json:"trusted_key_ids,omitempty"`
	Enabled          bool     `json:"enabled"`
	Priority         int      `json:"priority"`
	Comment          string   `json:"comment,omitempty"`
}

// SourcesRegistry is the on-disk sources.json document.
type SourcesRegistry struct {
	Version int      `json:"version"`
	Sources []Source `json:"sources"`
}

func (s *Source) Validate() error {
	if !sourceNameRe.MatchString(s.Name) {
		return loadErrorf("Invalid source name %q (use lowercase letters, digits, . _ -)", s.Name)
	}
	if strings.TrimSpace(s.URL) == "" && strings.TrimSpace(s.Path) == "" {
		return loadErrorf("Source %q needs url or path", s.Name)
	}
	if strings.TrimSpace(s.URL) != "" && strings.TrimSpace(s.Path) != "" {
		return loadErrorf("Source %q: set url or path, not both", s.Name)
	}
	return nil
}

func (s Source) ResolvePath(workspace string) (string, error) {
	raw := strings.TrimSpace(s.Path)
	if raw == "" {
		return "", nil
	}
	if filepath.IsAbs(raw) {
		return filepath.Abs(raw)
	}
	if workspace != "" {
		return filepath.Abs(filepath.Join(workspace, raw))
	}
	return filepath.Abs(raw)
}

func (r SourcesRegistry) ByName() map[string]Source {
	out := make(map[string]Source, len(r.Sources))
	for _, s := range r.Sources {
		out[s.Name] = s
	}
	return out
}

func (r SourcesRegistry) EnabledSorted() []Source {
	var out []Source
	for _, s := range r.Sources {
		if s.Enabled {
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Priority != out[j].Priority {
			return out[i].Priority < out[j].Priority
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// UserSourcesPath is ~/.config/fenpod/catalogs/sources.json (or FENPOD_CONFIG_DIR).
func UserSourcesPath() string {
	base := strings.TrimSpace(os.Getenv("FENPOD_CONFIG_DIR"))
	if base != "" {
		abs, err := filepath.Abs(base)
		if err == nil {
			return filepath.Join(abs, "catalogs", "sources.json")
		}
		return filepath.Join(base, "catalogs", "sources.json")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "fenpod", "catalogs", "sources.json")
}

func ProjectSourcesPath(workspace string) string {
	return filepath.Join(workspace, "catalog", "sources.json")
}

func SourceCachePath(repo, sourceName string) string {
	return filepath.Join(paths.FenpodHostCacheDirFrom(repo), "catalogs", "sources", sourceName, "fenpod-catalog.json")
}

func SourceSignatureCachePath(repo, sourceName string) string {
	return SourceCachePath(repo, sourceName) + ".sig"
}

func DefaultSignatureURL(catalogURL string) string {
	return strings.TrimRight(catalogURL, "/") + ".sig"
}

func DefaultOfficialSource() Source {
	return Source{
		Name:     "fenpod-official",
		URL:      DefaultRemoteURL,
		Enabled:  true,
		Priority: 0,
		Comment:  "Default Fenpod catalog (GitHub Pages)",
		// What this catalog says gets downloaded and run in the VM: it is only
		// used when its signature verifies. Without one, the catalog that came
		// with this Fenpod version is used instead.
		RequireSignature: true,
	}
}

func parseSourceDict(raw map[string]any) (Source, error) {
	name, _ := raw["name"].(string)
	name = strings.TrimSpace(name)
	if name == "" {
		return Source{}, loadErrorf("catalog source missing name")
	}
	var keyIDs []string
	if arr, ok := raw["trusted_key_ids"].([]any); ok {
		for _, x := range arr {
			if s, ok := x.(string); ok {
				s = strings.TrimSpace(s)
				if s != "" {
					keyIDs = append(keyIDs, s)
				}
			}
		}
	}
	src := Source{
		Name:             name,
		URL:              strings.TrimSpace(strField(raw, "url")),
		Path:             strings.TrimSpace(strField(raw, "path")),
		SignatureURL:     strings.TrimSpace(strField(raw, "signature_url")),
		RequireSignature: boolField(raw, "require_signature", false),
		TrustedKeyIDs:    keyIDs,
		Enabled:          boolField(raw, "enabled", true),
		Priority:         intField(raw, "priority", 0),
		Comment:          strings.TrimSpace(strField(raw, "comment")),
	}
	if err := src.Validate(); err != nil {
		return Source{}, err
	}
	return src, nil
}

func strField(m map[string]any, key string) string {
	v, _ := m[key].(string)
	return v
}

func boolField(m map[string]any, key string, def bool) bool {
	v, ok := m[key]
	if !ok || v == nil {
		return def
	}
	b, ok := v.(bool)
	if !ok {
		return def
	}
	return b
}

func intField(m map[string]any, key string, def int) int {
	v, ok := m[key]
	if !ok || v == nil {
		return def
	}
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	default:
		return def
	}
}

func LoadSourcesRegistry(path string) (SourcesRegistry, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return SourcesRegistry{Version: 1}, nil
		}
		return SourcesRegistry{}, err
	}
	var data map[string]any
	if err := json.Unmarshal(raw, &data); err != nil {
		return SourcesRegistry{}, loadErrorf("Invalid sources registry %s: %v", path, err)
	}
	rawList, ok := data["sources"].([]any)
	if !ok {
		if data["sources"] == nil {
			return SourcesRegistry{Version: 1}, nil
		}
		return SourcesRegistry{}, loadErrorf("sources must be an array")
	}
	var sources []Source
	for _, item := range rawList {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		src, err := parseSourceDict(m)
		if err != nil {
			return SourcesRegistry{}, err
		}
		sources = append(sources, src)
	}
	return SourcesRegistry{Version: 1, Sources: sources}, nil
}

func SaveSourcesRegistry(path string, registry SourcesRegistry) error {
	if registry.Version == 0 {
		registry.Version = 1
	}
	// Ensure Enabled is always serialized (even when false).
	type wireSource struct {
		Name             string   `json:"name"`
		URL              string   `json:"url,omitempty"`
		Path             string   `json:"path,omitempty"`
		SignatureURL     string   `json:"signature_url,omitempty"`
		RequireSignature bool     `json:"require_signature,omitempty"`
		TrustedKeyIDs    []string `json:"trusted_key_ids,omitempty"`
		Enabled          bool     `json:"enabled"`
		Priority         int      `json:"priority"`
		Comment          string   `json:"comment,omitempty"`
	}
	list := make([]wireSource, 0, len(registry.Sources))
	for _, s := range registry.Sources {
		list = append(list, wireSource{
			Name: s.Name, URL: s.URL, Path: s.Path, SignatureURL: s.SignatureURL,
			RequireSignature: s.RequireSignature, TrustedKeyIDs: s.TrustedKeyIDs,
			Enabled: s.Enabled, Priority: s.Priority, Comment: s.Comment,
		})
	}
	payload := struct {
		Version int          `json:"version"`
		Sources []wireSource `json:"sources"`
	}{Version: registry.Version, Sources: list}
	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o644)
}

// CollectSources merges user config, project catalog/sources.json, and extras.
func CollectSources(workspace string, extra []Source, includeUser, includeProjectFile bool) (SourcesRegistry, error) {
	byName := map[string]Source{}
	add := func(src Source) error {
		if err := src.Validate(); err != nil {
			return err
		}
		byName[src.Name] = src
		return nil
	}
	if includeUser {
		if p := UserSourcesPath(); p != "" {
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				reg, err := LoadSourcesRegistry(p)
				if err != nil {
					return SourcesRegistry{}, err
				}
				for _, s := range reg.Sources {
					if err := add(s); err != nil {
						return SourcesRegistry{}, err
					}
				}
			}
		}
	}
	if includeProjectFile && workspace != "" {
		p := ProjectSourcesPath(workspace)
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			reg, err := LoadSourcesRegistry(p)
			if err != nil {
				return SourcesRegistry{}, err
			}
			for _, s := range reg.Sources {
				if err := add(s); err != nil {
					return SourcesRegistry{}, err
				}
			}
		}
	}
	for _, s := range extra {
		if err := add(s); err != nil {
			return SourcesRegistry{}, err
		}
	}
	if len(byName) == 0 {
		_ = add(DefaultOfficialSource())
	}
	out := make([]Source, 0, len(byName))
	for _, s := range byName {
		out = append(out, s)
	}
	return SourcesRegistry{Version: 1, Sources: out}, nil
}

func verifySourceBytes(source Source, raw []byte, sidecar map[string]any) error {
	store, err := trust.LoadTrustedKeys()
	if err != nil {
		return loadErrorf("Source %s: trusted keys: %v", source.Name, err)
	}
	_, err = trust.VerifyCatalogBytes(raw, sidecar, store, source.RequireSignature, source.TrustedKeyIDs...)
	if err != nil {
		return loadErrorf("Source %s: %v", source.Name, err)
	}
	var data any
	if err := json.Unmarshal(raw, &data); err != nil {
		return loadErrorf("Source %s: invalid JSON: %v", source.Name, err)
	}
	if _, err := ValidatePayload(data); err != nil {
		return err
	}
	return nil
}

// verifyCachedSource checks a cached copy of a source that requires a signature
// against the sidecar cached beside it. A copy cached by an older version (which
// did not require one), or altered since, fails and must be fetched again.
// Sources without the requirement are accepted as cached.
func verifyCachedSource(source Source, repo string) error {
	if !source.RequireSignature {
		return nil
	}
	raw, err := os.ReadFile(SourceCachePath(repo, source.Name))
	if err != nil {
		return loadErrorf("Source %s: %v", source.Name, err)
	}
	var sidecar map[string]any
	if sb, err := os.ReadFile(SourceSignatureCachePath(repo, source.Name)); err == nil {
		if err := json.Unmarshal(sb, &sidecar); err != nil {
			return loadErrorf("Source %s: invalid cached signature: %v", source.Name, err)
		}
	}
	return verifySourceBytes(source, raw, sidecar)
}

func loadSidecarForSource(source Source, catalogURL string, catalogRaw []byte) (map[string]any, error) {
	sigURL := strings.TrimSpace(source.SignatureURL)
	if sigURL == "" && catalogURL != "" {
		sigURL = DefaultSignatureURL(catalogURL)
	}
	if sigURL != "" {
		if raw, err := fetchBytes(sigURL); err == nil {
			var sidecar map[string]any
			if err := json.Unmarshal(raw, &sidecar); err != nil {
				return nil, fmt.Errorf("invalid signature sidecar JSON: %w", err)
			}
			return sidecar, nil
		}
	}
	var doc map[string]any
	if err := json.Unmarshal(catalogRaw, &doc); err != nil {
		return nil, nil
	}
	inline, ok, err := trust.SidecarFromInline(doc)
	if err != nil {
		return nil, err
	}
	if ok {
		return inline, nil
	}
	return nil, nil
}

// FetchSourceToCache downloads or copies one source into .cache/fenpod/catalogs/sources/<name>/.
func FetchSourceToCache(source Source, repo, workspace string) (string, error) {
	if err := source.Validate(); err != nil {
		return "", err
	}
	cache := SourceCachePath(repo, source.Name)
	sigCache := SourceSignatureCachePath(repo, source.Name)
	if err := paths.MkdirAll(filepath.Dir(cache), 0o755); err != nil {
		return "", err
	}

	if strings.TrimSpace(source.URL) != "" {
		skip := strings.ToLower(strings.TrimSpace(os.Getenv("FENPOD_SKIP_REMOTE_CATALOG")))
		if skip == "1" || skip == "true" || skip == "yes" {
			if st, err := os.Stat(cache); err == nil && !st.IsDir() {
				if err := verifyCachedSource(source, repo); err != nil {
					return "", err
				}
				return cache, nil
			}
			return "", loadErrorf("Source %s: remote fetch disabled and no cache at %s", source.Name, cache)
		}
		raw, err := fetchBytes(source.URL)
		if err != nil {
			return "", loadErrorf("Source %s: %v", source.Name, err)
		}
		sidecar, err := loadSidecarForSource(source, source.URL, raw)
		if err != nil {
			return "", loadErrorf("Source %s: %v", source.Name, err)
		}
		if err := verifySourceBytes(source, raw, sidecar); err != nil {
			return "", err
		}
		if err := os.WriteFile(cache, raw, 0o644); err != nil {
			return "", err
		}
		if sidecar != nil {
			sigRaw, err := json.MarshalIndent(sidecar, "", "  ")
			if err != nil {
				return "", err
			}
			sigRaw = append(sigRaw, '\n')
			_ = os.WriteFile(sigCache, sigRaw, 0o644)
		} else {
			_ = os.Remove(sigCache)
		}
		return cache, nil
	}

	local, err := source.ResolvePath(workspace)
	if err != nil || local == "" {
		return "", loadErrorf("Source %s: path not found: %s", source.Name, source.Path)
	}
	st, err := os.Stat(local)
	if err != nil || st.IsDir() {
		return "", loadErrorf("Source %s: path not found: %s", source.Name, source.Path)
	}
	raw, err := os.ReadFile(local)
	if err != nil {
		return "", err
	}
	var sidecar map[string]any
	sidecarPath := local + ".sig"
	if sb, err := os.ReadFile(sidecarPath); err == nil {
		if err := json.Unmarshal(sb, &sidecar); err != nil {
			return "", loadErrorf("invalid signature file %s: %v", sidecarPath, err)
		}
	}
	if err := verifySourceBytes(source, raw, sidecar); err != nil {
		return "", err
	}
	data, err := ReadFile(local)
	if err != nil {
		return "", err
	}
	pretty, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return "", err
	}
	pretty = append(pretty, '\n')
	if err := os.WriteFile(cache, pretty, 0o644); err != nil {
		return "", err
	}
	if sidecar != nil {
		sigRaw, err := json.MarshalIndent(sidecar, "", "  ")
		if err != nil {
			return "", err
		}
		sigRaw = append(sigRaw, '\n')
		_ = os.WriteFile(sigCache, sigRaw, 0o644)
	}
	return cache, nil
}

// RefreshAllSources fetches every enabled source; returns ok pairs and error messages.
func RefreshAllSources(registry SourcesRegistry, repo, workspace string) (ok [][2]string, errors []string) {
	for _, src := range registry.EnabledSorted() {
		path, err := FetchSourceToCache(src, repo, workspace)
		if err != nil {
			errors = append(errors, fmt.Sprintf("%s: %v", src.Name, err))
			continue
		}
		ok = append(ok, [2]string{src.Name, path})
	}
	return ok, errors
}

// LoadFromSourcesOptions controls merging APT-style catalog sources.
type LoadFromSourcesOptions struct {
	PreferCache   bool
	RefreshRemote bool
	AllowNetwork  bool
}

// LoadCatalogFromSources merges all enabled sources in priority order
// (higher priority wins on key clash via MergeCatalogs).
func LoadCatalogFromSources(registry SourcesRegistry, repo, workspace string, opts LoadFromSourcesOptions) (map[string]any, error) {
	enabled := registry.EnabledSorted()
	if len(enabled) == 0 {
		return nil, loadErrorf("No enabled catalog sources")
	}
	var merged map[string]any
	for _, src := range enabled {
		var path string
		switch {
		case opts.RefreshRemote && strings.TrimSpace(src.URL) != "" && opts.AllowNetwork:
			p, err := FetchSourceToCache(src, repo, workspace)
			if err != nil {
				return nil, err
			}
			path = p
		case opts.PreferCache && (strings.TrimSpace(src.URL) != "" || strings.TrimSpace(src.Path) != ""):
			cache := SourceCachePath(repo, src.Name)
			if st, err := os.Stat(cache); err == nil && !st.IsDir() && verifyCachedSource(src, repo) == nil {
				path = cache
			} else if strings.TrimSpace(src.URL) != "" || src.RequireSignature {
				// No usable cache. A source that must be signed is refetched
				// (and checked) even when it is a local path: a cached copy that
				// does not verify against its own sidecar is never trusted.
				if strings.TrimSpace(src.URL) != "" && !opts.AllowNetwork {
					continue
				}
				p, err := FetchSourceToCache(src, repo, workspace)
				if err != nil {
					return nil, err
				}
				path = p
			} else {
				local, err := src.ResolvePath(workspace)
				if err != nil || local == "" {
					continue
				}
				if st, err := os.Stat(local); err != nil || st.IsDir() {
					continue
				}
				path = local
			}
		case strings.TrimSpace(src.Path) != "":
			local, err := src.ResolvePath(workspace)
			if err != nil || local == "" {
				continue
			}
			if st, err := os.Stat(local); err != nil || st.IsDir() {
				continue
			}
			path = local
		case strings.TrimSpace(src.URL) != "":
			if !opts.AllowNetwork {
				continue
			}
			p, err := FetchSourceToCache(src, repo, workspace)
			if err != nil {
				return nil, err
			}
			path = p
		default:
			continue
		}
		if path == "" {
			continue
		}
		chunk, err := ReadFile(path)
		if err != nil {
			return nil, err
		}
		if merged == nil {
			merged = chunk
			continue
		}
		merged, err = MergeCatalogs(merged, chunk)
		if err != nil {
			return nil, err
		}
	}
	return merged, nil
}

// LoadMergedOptions is the Go equivalent of Python load_merged_catalog.
type LoadMergedOptions struct {
	Repo           string
	Workspace      string
	ExtraPaths     []string
	PreferRemote   bool
	CatalogURL     string
	ProjectSources []Source
}

func remoteCatalogAllowed() bool {
	skip := strings.ToLower(strings.TrimSpace(os.Getenv("FENPOD_SKIP_REMOTE_CATALOG")))
	return skip != "1" && skip != "true" && skip != "yes"
}

// LoadMergedCatalog loads catalogs from APT-style sources, then merges overlays
// (extra paths + harness local fenpod-catalog.json).
func LoadMergedCatalog(opts LoadMergedOptions) (map[string]any, error) {
	repo := strings.TrimSpace(opts.Repo)
	if repo == "" {
		r, err := paths.ResolveHarnessRoot("")
		if err != nil {
			return nil, err
		}
		repo = r
	}
	preferRemote := opts.PreferRemote && remoteCatalogAllowed()
	var reg SourcesRegistry
	var err error
	if strings.TrimSpace(opts.CatalogURL) != "" {
		extra := []Source{{Name: "cli-override", URL: strings.TrimSpace(opts.CatalogURL), Priority: 0, Enabled: true}}
		extra = append(extra, opts.ProjectSources...)
		reg, err = CollectSources(opts.Workspace, extra, false, false)
	} else {
		reg, err = CollectSources(opts.Workspace, opts.ProjectSources, true, true)
		if err == nil && len(reg.EnabledSorted()) == 0 {
			reg.Sources = append(reg.Sources, DefaultOfficialSource())
		}
	}
	if err != nil {
		return nil, err
	}

	// Prefer cache/local paths; network only on cache miss. Explicit refresh stays on
	// catalog fetch/update (RefreshAllSources). CLI --url override forces a fetch.
	refreshRemote := strings.TrimSpace(opts.CatalogURL) != ""
	var merged map[string]any
	fromSources, srcErr := LoadCatalogFromSources(reg, repo, opts.Workspace, LoadFromSourcesOptions{
		PreferCache:   true,
		RefreshRemote: refreshRemote,
		AllowNetwork:  preferRemote || refreshRemote,
	})
	if srcErr == nil {
		merged = fromSources
	} else {
		warnSourcesUnusable(srcErr)
	}

	for _, ep := range opts.ExtraPaths {
		ep = strings.TrimSpace(ep)
		if ep == "" {
			continue
		}
		overlay, err := ReadFile(ep)
		if err != nil {
			return nil, err
		}
		if merged == nil {
			merged = overlay
			continue
		}
		merged, err = MergeCatalogs(merged, overlay)
		if err != nil {
			return nil, err
		}
	}

	local := paths.CatalogLocalPath(repo)
	if st, err := os.Stat(local); err == nil && !st.IsDir() {
		overlay, err := ReadFile(local)
		if err != nil {
			return nil, err
		}
		if merged == nil {
			merged = overlay
		} else {
			merged, err = MergeCatalogs(merged, overlay)
			if err != nil {
				return nil, err
			}
		}
	}
	if merged == nil {
		return nil, loadErrorf(
			"No catalog available. Use local windows-vm/fenpod-catalog.json, run fenpod update, or add a catalog source",
		)
	}
	return merged, nil
}

var warnSourcesOnce sync.Once

// warnSourcesUnusable says once per run that a catalog source was left out
// because its signature did not verify. Other failures (no network, no cache)
// stay quiet: the local catalog is the normal fallback then.
func warnSourcesUnusable(err error) {
	msg := err.Error()
	if !strings.Contains(msg, "signature") && !strings.Contains(msg, "signed catalog required") && !strings.Contains(msg, "manifest_sha256") {
		return
	}
	warnSourcesOnce.Do(func() {
		fmt.Fprintf(os.Stderr, "warning: a catalog source was not used because its signature did not verify (%s); using the catalog that came with this Fenpod version\n", msg)
	})
}

// FormatSourcesListText renders a human-readable sources listing.
func FormatSourcesListText(registry SourcesRegistry) string {
	lines := []string{
		"Catalog sources (APT-style; higher priority overrides on duplicate ids):",
		"",
	}
	sorted := append([]Source(nil), registry.Sources...)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].Priority != sorted[j].Priority {
			return sorted[i].Priority > sorted[j].Priority
		}
		return sorted[i].Name < sorted[j].Name
	})
	for _, s := range sorted {
		flag := "enabled"
		if !s.Enabled {
			flag = "disabled"
		}
		loc := s.URL
		if loc == "" {
			loc = s.Path
		}
		if loc == "" {
			loc = "?"
		}
		lines = append(lines, fmt.Sprintf("  [%s] %s  priority=%d", flag, s.Name, s.Priority))
		lines = append(lines, fmt.Sprintf("         %s", loc))
		if s.RequireSignature {
			lines = append(lines, "         require_signature: true")
		}
		if s.SignatureURL != "" {
			lines = append(lines, fmt.Sprintf("         signature: %s", s.SignatureURL))
		}
		if len(s.TrustedKeyIDs) > 0 {
			lines = append(lines, fmt.Sprintf("         trusted_key_ids: %s", strings.Join(s.TrustedKeyIDs, ", ")))
		}
		if s.Comment != "" {
			lines = append(lines, fmt.Sprintf("         # %s", s.Comment))
		}
	}
	lines = append(lines, "", fmt.Sprintf("User registry:    %s", UserSourcesPath()))
	lines = append(lines, "Project registry: <workspace>/catalog/sources.json")
	return strings.Join(lines, "\n")
}

// UpsertSource adds or replaces a source in the registry file at path.
func UpsertSource(path string, src Source) error {
	if err := src.Validate(); err != nil {
		return err
	}
	reg, err := LoadSourcesRegistry(path)
	if err != nil {
		return err
	}
	filtered := make([]Source, 0, len(reg.Sources)+1)
	for _, s := range reg.Sources {
		if s.Name != src.Name {
			filtered = append(filtered, s)
		}
	}
	filtered = append(filtered, src)
	reg.Sources = filtered
	return SaveSourcesRegistry(path, reg)
}

// RemoveSource drops a source by name from the registry file.
func RemoveSource(path, name string) error {
	reg, err := LoadSourcesRegistry(path)
	if err != nil {
		return err
	}
	filtered := make([]Source, 0, len(reg.Sources))
	for _, s := range reg.Sources {
		if s.Name != name {
			filtered = append(filtered, s)
		}
	}
	reg.Sources = filtered
	return SaveSourcesRegistry(path, reg)
}

// SetSourceEnabled toggles enabled for a named source.
func SetSourceEnabled(path, name string, enabled bool) error {
	reg, err := LoadSourcesRegistry(path)
	if err != nil {
		return err
	}
	found := false
	for i := range reg.Sources {
		if reg.Sources[i].Name == name {
			reg.Sources[i].Enabled = enabled
			found = true
		}
	}
	if !found {
		return loadErrorf("Source not found: %q", name)
	}
	return SaveSourcesRegistry(path, reg)
}

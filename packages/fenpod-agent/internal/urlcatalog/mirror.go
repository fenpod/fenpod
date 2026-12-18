// Package urlcatalog stages URL-catalog downloads from the host mirror.
//
// The host resolves each item's real download URL (which may need scraping a vendor
// page) and caches the file; the guest then only has to copy it from the artifact
// server. Doing that natively avoids PowerShell's Invoke-WebRequest, which crawls at
// about 1 MB/s.
package urlcatalog

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/httputil"
	"github.com/fenpod/fenpod/packages/fenpod-core/transfer"
)

// Item is one manifest entry.
type Item struct {
	ID          string   `json:"id"`
	URL         string   `json:"url"`
	Filename    string   `json:"filename"`
	Installer   string   `json:"installer"`
	SilentArgs  []string `json:"silent_args"`
	InstallOnly bool     `json:"install_only"` // download + stage only; a later step installs
}

// MirrorEntry is one file the host has cached.
type MirrorEntry struct {
	Filename string `json:"filename"`
	RelPath  string `json:"rel_path"`
	SHA256   string `json:"sha256"`
}

// Staged describes one item placed in the staging directory.
type Staged struct {
	Item   Item
	Path   string
	Status string // "downloaded" or "cached"
}

// ParseManifest reads the items of a URL-catalog manifest.
func ParseManifest(raw []byte) ([]Item, error) {
	var doc struct {
		Items []Item `json:"items"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	return doc.Items, nil
}

// FetchMirrorIndex returns the host mirror's url_catalog entries keyed by item id.
func FetchMirrorIndex(ctx context.Context, base string) (map[string]MirrorEntry, error) {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base == "" {
		return nil, fmt.Errorf("no artifact HTTP base")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/mirror/mirror-index.json", nil)
	if err != nil {
		return nil, err
	}
	resp, err := (&http.Client{Timeout: 60 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("mirror index: HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	var doc struct {
		URLCatalog map[string]MirrorEntry `json:"url_catalog"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("mirror index: %w", err)
	}
	return doc.URLCatalog, nil
}

// Missing lists the item ids the mirror cannot serve.
func Missing(items []Item, index map[string]MirrorEntry) []string {
	var missing []string
	for _, item := range items {
		entry, ok := index[item.ID]
		if !ok || strings.TrimSpace(entry.RelPath) == "" || strings.TrimSpace(entry.Filename) == "" {
			missing = append(missing, item.ID)
		}
	}
	return missing
}

// StageFromMirror downloads every item from the mirror into stagingDir, verifying
// sha256. Files already present with the right digest are kept. Nothing is downloaded
// unless the mirror has all items, so a partial mirror leaves staging untouched.
func StageFromMirror(ctx context.Context, base string, items []Item, index map[string]MirrorEntry, stagingDir string) ([]Staged, error) {
	if missing := Missing(items, index); len(missing) > 0 {
		return nil, fmt.Errorf("host mirror has no entry for: %s", strings.Join(missing, ", "))
	}
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if err := os.MkdirAll(stagingDir, 0o755); err != nil {
		return nil, err
	}
	var staged []Staged
	for _, item := range items {
		entry := index[item.ID]
		name := filepath.Base(filepath.FromSlash(entry.Filename))
		if name == "." || name == string(filepath.Separator) || name == "" {
			return nil, fmt.Errorf("item %s: invalid mirror filename %q", item.ID, entry.Filename)
		}
		dest := filepath.Join(stagingDir, name)
		want := strings.ToLower(strings.TrimSpace(entry.SHA256))
		status := "cached"
		if got, err := transfer.DigestFile(dest); err != nil || (want != "" && got != want) {
			status = "downloaded"
			tmp := dest + ".part"
			if err := httputil.DownloadToFile(ctx, base+"/mirror/"+escapeRelPath(entry.RelPath), tmp); err != nil {
				os.Remove(tmp)
				return nil, fmt.Errorf("item %s: %w", item.ID, err)
			}
			got, err := transfer.DigestFile(tmp)
			if err != nil {
				os.Remove(tmp)
				return nil, err
			}
			if want != "" && got != want {
				os.Remove(tmp)
				return nil, fmt.Errorf("item %s: sha256 %s does not match mirror index %s", item.ID, got, want)
			}
			if err := os.Rename(tmp, dest); err != nil {
				os.Remove(tmp)
				return nil, err
			}
		}
		removeOlderVersions(stagingDir, name)
		staged = append(staged, Staged{Item: item, Path: dest, Status: status})
	}
	return staged, nil
}

func escapeRelPath(rel string) string {
	return httputil.EscapeMirrorRel(rel)
}

// removeOlderVersions deletes other builds of the same installer
// ("tarmedValidator100_<old>.exe") so a later install step cannot pick a stale one.
func removeOlderVersions(dir, current string) {
	idx := strings.LastIndex(current, "_")
	if idx <= 0 {
		return
	}
	prefix, ext := current[:idx+1], filepath.Ext(current)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || name == current {
			continue
		}
		if strings.HasPrefix(name, prefix) && strings.EqualFold(filepath.Ext(name), ext) {
			_ = os.Remove(filepath.Join(dir, name))
		}
	}
}

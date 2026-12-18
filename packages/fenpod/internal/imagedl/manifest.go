package imagedl

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod/internal/paths"
)

type ManifestImage struct {
	ID                 string   `json:"id"`
	Description        string   `json:"description,omitempty"`
	Kind               string   `json:"kind,omitempty"`
	URL                string   `json:"url,omitempty"`
	Filename           string   `json:"filename,omitempty"`
	SourcePage         string   `json:"source_page,omitempty"`
	SHA256             string   `json:"sha256,omitempty"`
	VerifySHA256       bool     `json:"verify_sha256,omitempty"`
	ContentLengthBytes int64    `json:"content_length_bytes,omitempty"`
	Tags               []string `json:"tags,omitempty"`
	GuestArch          string   `json:"guest_arch,omitempty"`
	SupportedHostArch  []string `json:"supported_host_arch,omitempty"`
	RecommendedOnHost  *bool    `json:"recommended_on_this_host,omitempty"`
	DownloadCommand    string   `json:"download_command,omitempty"`
	LocalMatches       []string `json:"local_matches,omitempty"`
}

type ManifestListing struct {
	OK             bool            `json:"ok"`
	Implementation string          `json:"implementation"`
	Version        int             `json:"version"`
	ManifestPath   string          `json:"manifest_path"`
	HostArch       string          `json:"host_arch"`
	Images         []ManifestImage `json:"images"`
	Message        string          `json:"message,omitempty"`
}

type ResolveResult struct {
	OK             bool          `json:"ok"`
	Implementation string        `json:"implementation"`
	Image          ManifestImage `json:"image"`
	URL            string        `json:"url,omitempty"`
	SuggestedDest  string        `json:"suggested_dest,omitempty"`
	LocalPath      string        `json:"local_path,omitempty"`
	Message        string        `json:"message,omitempty"`
}

type rawManifest struct {
	Version int              `json:"version"`
	Images  []map[string]any `json:"images"`
}

func DefaultManifestPath() (string, error) {
	root, err := paths.ResolveHarnessRoot("")
	if err != nil {
		return "", err
	}
	return filepath.Join(root, paths.WindowsVMRelpath(), paths.ImageManifestJSONName), nil
}

func normArch(a string) string {
	a = strings.ToLower(strings.TrimSpace(a))
	switch a {
	case "aarch64", "arm64":
		return "arm64"
	case "x86_64", "amd64", "x64":
		return "amd64"
	default:
		return a
	}
}

func HostArch() string {
	return normArch(runtime.GOARCH)
}

func LoadManifest(path string) (rawManifest, error) {
	if path == "" {
		var err error
		path, err = DefaultManifestPath()
		if err != nil {
			return rawManifest{}, err
		}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return rawManifest{}, err
	}
	var m rawManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return rawManifest{}, fmt.Errorf("parse image-manifest: %w", err)
	}
	return m, nil
}

func parseImage(row map[string]any, hostArch string) ManifestImage {
	img := ManifestImage{
		ID:          strAny(row, "id"),
		Description: strAny(row, "description"),
		Kind:        strAny(row, "kind"),
		URL:         strAny(row, "url"),
		Filename:    strAny(row, "filename"),
		SourcePage:  strAny(row, "source_page"),
		SHA256:      strAny(row, "sha256"),
	}
	if v, ok := row["verify_sha256"].(bool); ok {
		img.VerifySHA256 = v
	}
	switch v := row["content_length_bytes"].(type) {
	case float64:
		img.ContentLengthBytes = int64(v)
	case int64:
		img.ContentLengthBytes = v
	}
	if tags, ok := row["tags"].([]any); ok {
		for _, t := range tags {
			if s, ok := t.(string); ok {
				img.Tags = append(img.Tags, s)
			}
		}
	}
	if q, ok := row["qemu"].(map[string]any); ok {
		img.GuestArch = strAny(q, "guest_arch")
		if supported, ok := q["supported_host_arch"].([]any); ok {
			for _, a := range supported {
				if s, ok := a.(string); ok {
					img.SupportedHostArch = append(img.SupportedHostArch, s)
				}
			}
		}
	}
	if hostArch != "" && len(img.SupportedHostArch) > 0 {
		rec := false
		for _, a := range img.SupportedHostArch {
			if normArch(a) == hostArch {
				rec = true
				break
			}
		}
		img.RecommendedOnHost = &rec
	}
	if img.ID != "" {
		img.DownloadCommand = "fenpod image download " + img.ID
	}
	return img
}

func strAny(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return s
}

// ListManifestImages reads image-manifest.json and annotates host recommendation + local ISO matches.
func ListManifestImages(manifestPath string) (ManifestListing, error) {
	if manifestPath == "" {
		var err error
		manifestPath, err = DefaultManifestPath()
		if err != nil {
			return ManifestListing{}, err
		}
	}
	m, err := LoadManifest(manifestPath)
	if err != nil {
		return ManifestListing{}, err
	}
	host := HostArch()
	local := ListLocalISOs()
	byName := map[string][]string{}
	for _, iso := range local.ISOs {
		key := strings.ToLower(iso.Name)
		byName[key] = append(byName[key], iso.Path)
	}
	var images []ManifestImage
	for _, row := range m.Images {
		img := parseImage(row, host)
		if img.Filename != "" {
			img.LocalMatches = byName[strings.ToLower(img.Filename)]
		}
		images = append(images, img)
	}
	sort.Slice(images, func(i, j int) bool {
		return strings.ToLower(images[i].ID) < strings.ToLower(images[j].ID)
	})
	return ManifestListing{
		OK: true, Implementation: "go", Version: m.Version, ManifestPath: manifestPath,
		HostArch: host, Images: images,
		Message: "manifest list; Go resolves microsoft_picker + Eval Center fwlink on image download",
	}, nil
}

// ResolveImage finds a manifest entry by id and suggests dest / local match.
func ResolveImage(imageID, manifestPath string) (ResolveResult, error) {
	listing, err := ListManifestImages(manifestPath)
	if err != nil {
		return ResolveResult{}, err
	}
	imageID = strings.TrimSpace(imageID)
	var found *ManifestImage
	for i := range listing.Images {
		if listing.Images[i].ID == imageID {
			found = &listing.Images[i]
			break
		}
	}
	if found == nil {
		return ResolveResult{}, fmt.Errorf("image-manifest has no id %q (try: fenpod image list)", imageID)
	}
	res := ResolveResult{
		OK: true, Implementation: "go", Image: *found, URL: found.URL,
	}
	if len(found.LocalMatches) > 0 {
		res.LocalPath = found.LocalMatches[0]
		res.Message = "local ISO already present — skip download or pass --force"
	}
	if found.Filename != "" {
		if hr, err := paths.ResolveHarnessRoot(""); err == nil {
			res.SuggestedDest = filepath.Join(hr, paths.WindowsVMRelpath(), "iso-drop", found.Filename)
		} else if home, err := os.UserHomeDir(); err == nil {
			res.SuggestedDest = filepath.Join(home, ".fenpod", "cache", "iso-drop", found.Filename)
		}
	}
	if res.Message == "" {
		switch {
		case IsSoftwareDownloadPageURL(found.URL):
			res.Message = "software-download landing page — image download will resolve Microsoft picker → CDN"
		case IsDirectISODownloadURL(found.URL):
			res.Message = "direct/fwlink URL — image download fetches with browser-like headers"
		default:
			res.Message = "resolved from image-manifest; use image download <id> or --url/--dest"
		}
	}
	return res, nil
}

// PruneSupersededRepacked removes older fenpod-arm64-install-*.iso files, keeping the newest.
// If roots are provided, only those directories are scanned (safer for tests / targeted cleanup).
func PruneSupersededRepacked(dryRun bool, roots ...string) (removed []string, kept string, err error) {
	local := ListLocalISOs(roots...)
	var candidates []LocalISO
	for _, iso := range local.ISOs {
		name := strings.ToLower(iso.Name)
		if strings.Contains(name, "fenpod-arm64-install") && strings.HasSuffix(name, ".iso") {
			candidates = append(candidates, iso)
		}
	}
	if len(candidates) <= 1 {
		if len(candidates) == 1 {
			kept = candidates[0].Path
		}
		return nil, kept, nil
	}
	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].ModTime.After(candidates[j].ModTime)
	})
	kept = candidates[0].Path
	for _, stale := range candidates[1:] {
		removed = append(removed, stale.Path)
		if dryRun {
			continue
		}
		if e := os.Remove(stale.Path); e != nil {
			return removed, kept, e
		}
	}
	return removed, kept, nil
}

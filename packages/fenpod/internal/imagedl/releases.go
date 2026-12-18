package imagedl

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod/internal/paths"
)

const releasesJSONName = "image-manifest-releases.json"

// DefaultReleasesPath returns packages/.../windows-vm/image-manifest-releases.json.
func DefaultReleasesPath() (string, error) {
	root, err := paths.ResolveHarnessRoot("")
	if err != nil {
		return "", err
	}
	return filepath.Join(root, paths.WindowsVMRelpath(), releasesJSONName), nil
}

// LoadReleasesCatalog loads image-manifest-releases.json.
func LoadReleasesCatalog(path string) (map[string]any, error) {
	if path == "" {
		var err error
		path, err = DefaultReleasesPath()
		if err != nil {
			return nil, err
		}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("release catalog not found: %s", path)
	}
	var data map[string]any
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, fmt.Errorf("invalid release catalog %s: %w", path, err)
	}
	return data, nil
}

// ReleaseRow is one release track for listing.
type ReleaseRow struct {
	ImageID          string `json:"image_id"`
	ReleaseKey       string `json:"release_key,omitempty"`
	Rank             int    `json:"rank,omitempty"`
	ReleaseLabel     string `json:"release_label,omitempty"`
	BuildMajor       int    `json:"build_major,omitempty"`
	Availability     string `json:"availability,omitempty"`
	ProductEditionID int    `json:"product_edition_id,omitempty"`
	ExpectedFilename string `json:"expected_filename,omitempty"`
}

// ListReleasesForImage returns release rows for imageID (all families when empty).
func ListReleasesForImage(catalog map[string]any, imageID string) []ReleaseRow {
	families, _ := catalog["families"].(map[string]any)
	if families == nil {
		return nil
	}
	ids := make([]string, 0, len(families))
	for id := range families {
		if imageID == "" || id == imageID {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	var out []ReleaseRow
	for _, id := range ids {
		fam, _ := families[id].(map[string]any)
		if fam == nil {
			continue
		}
		releases, _ := fam["releases"].([]any)
		for _, r := range releases {
			m, ok := r.(map[string]any)
			if !ok {
				continue
			}
			row := ReleaseRow{
				ImageID:          id,
				ReleaseKey:       strAny(m, "release_key"),
				ReleaseLabel:     strAny(m, "release_label"),
				Availability:     strAny(m, "availability"),
				ExpectedFilename: strAny(m, "expected_filename"),
			}
			if row.ExpectedFilename == "" {
				row.ExpectedFilename = strAny(m, "expected_filename_pattern")
			}
			if n, ok := intFromAny(m["rank"]); ok {
				row.Rank = n
			}
			if n, ok := intFromAny(m["build_major"]); ok {
				row.BuildMajor = n
			}
			if n, ok := intFromAny(m["product_edition_id"]); ok {
				row.ProductEditionID = n
			}
			out = append(out, row)
		}
	}
	return out
}

// ReleasesListing is the CLI JSON payload.
type ReleasesListing struct {
	OK             bool         `json:"ok"`
	Implementation string       `json:"implementation"`
	Path           string       `json:"path"`
	ImageID        string       `json:"image_id,omitempty"`
	Releases       []ReleaseRow `json:"releases"`
	Message        string       `json:"message,omitempty"`
}

// ListImageReleases loads the catalog and lists releases.
func ListImageReleases(imageID, catalogPath string) (ReleasesListing, error) {
	path := catalogPath
	if path == "" {
		var err error
		path, err = DefaultReleasesPath()
		if err != nil {
			return ReleasesListing{}, err
		}
	}
	cat, err := LoadReleasesCatalog(path)
	if err != nil {
		return ReleasesListing{}, err
	}
	rows := ListReleasesForImage(cat, strings.TrimSpace(imageID))
	return ReleasesListing{
		OK: true, Implementation: "go", Path: path, ImageID: imageID, Releases: rows,
		Message: fmt.Sprintf("%d release track(s)", len(rows)),
	}, nil
}

package catalog

import (
	"bytes"
	"encoding/json"
	"strings"
)

// Asking winget about one package takes over a second. A plan asks once for
// everything ("winget export", about a second) and answers each step from
// that; a package the list does not name is still asked about by itself, so
// the list can only save time, never hide an installed package.

// parseWingetExport returns the lower-cased package ids in a winget export file.
func parseWingetExport(data []byte) (map[string]bool, error) {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	var doc struct {
		Sources []struct {
			Packages []struct {
				PackageIdentifier string `json:"PackageIdentifier"`
			} `json:"Packages"`
		} `json:"Sources"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	ids := map[string]bool{}
	for _, src := range doc.Sources {
		for _, pkg := range src.Packages {
			if id := strings.ToLower(strings.TrimSpace(pkg.PackageIdentifier)); id != "" {
				ids[id] = true
			}
		}
	}
	return ids, nil
}

// listedAsInstalled reports whether the run's list of installed packages names pkg.
func (s *RunState) listedAsInstalled(pkg string) bool {
	if s == nil {
		return false
	}
	return s.wingetInstalled[strings.ToLower(strings.TrimSpace(pkg))]
}

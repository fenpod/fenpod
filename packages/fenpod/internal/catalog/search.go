package catalog

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"runtime"
	"sort"
	"strings"
)

var nonAlnumRE = regexp.MustCompile(`[^a-z0-9]+`)

// Hit is one scored search match.
type Hit struct {
	Kind  string         `json:"kind"`
	Score int            `json:"score"`
	ID    string         `json:"id"`
	Entry map[string]any `json:"entry"`
}

// SearchResult is the JSON shape for fenpod search / catalog search / image search.
type SearchResult struct {
	OK                   bool           `json:"ok"`
	Implementation       string         `json:"implementation"`
	Query                string         `json:"query"`
	Tokens               []string       `json:"tokens"`
	Hits                 []Hit          `json:"hits"`
	Total                int            `json:"total"`
	CatalogVersion       any            `json:"catalog_version,omitempty"`
	ImageManifestVersion any            `json:"image_manifest_version,omitempty"`
	HostPlatform         map[string]any `json:"host_platform,omitempty"`
	Message              string         `json:"message,omitempty"`
}

// NormalizeSearchText lowercases and collapses non-alnum to spaces.
func NormalizeSearchText(value string) string {
	return strings.TrimSpace(nonAlnumRE.ReplaceAllString(strings.ToLower(value), " "))
}

// TokenizeQuery splits a query into normalized tokens.
func TokenizeQuery(query string) []string {
	parts := strings.Fields(NormalizeSearchText(query))
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func rowBlob(parts []any) string {
	var b strings.Builder
	for _, p := range parts {
		if p == nil {
			continue
		}
		s := strings.TrimSpace(fmt.Sprint(p))
		if s == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(s)
	}
	return NormalizeSearchText(b.String())
}

// ScoreSearchMatch returns a score or -1 when not all tokens match.
func ScoreSearchMatch(primaryID, blob string, tokens []string) int {
	if len(tokens) == 0 {
		return 0
	}
	for _, tok := range tokens {
		if !strings.Contains(blob, tok) {
			return -1
		}
	}
	pid := NormalizeSearchText(primaryID)
	score := 0
	for _, tok := range tokens {
		switch {
		case pid == tok:
			score += 100
		case strings.HasPrefix(pid, tok):
			score += 50
		case strings.Contains(pid, tok):
			score += 30
		case strings.Contains(blob, tok):
			score += 10
		}
	}
	return score
}

func appendStringSlice(parts *[]any, v any) {
	switch x := v.(type) {
	case []any:
		for _, e := range x {
			*parts = append(*parts, e)
		}
	case []string:
		for _, e := range x {
			*parts = append(*parts, e)
		}
	}
}

func catalogRowBlob(kind string, row map[string]any) (string, string) {
	switch kind {
	case "windows":
		primary := strOf(row["alias"])
		parts := []any{primary, row["description"], row["install_spec"]}
		if hm, ok := row["host_mappings"].([]any); ok {
			for _, raw := range hm {
				m, ok := asMap(raw)
				if !ok {
					continue
				}
				parts = append(parts, m["image_manifest_id"], m["manifest_description"], m["key"])
			}
		}
		if ed, ok := asMap(row["editions"]); ok {
			parts = append(parts, ed["summary"], ed["unattended_default"], ed["resolve_command"])
		}
		appendStringSlice(&parts, row["tags"])
		appendStringSlice(&parts, row["use_cases"])
		return primary, rowBlob(parts)
	case "packages":
		primary := strOf(row["id"])
		parts := []any{primary, row["display_name"], row["provider"], row["install_spec_example"]}
		appendStringSlice(&parts, row["aliases"])
		if vers, ok := row["versions"].([]any); ok {
			for _, raw := range vers {
				v, ok := asMap(raw)
				if !ok {
					continue
				}
				parts = append(parts, v["version"], v["winget_id"], v["choco_package"], v["url"], v["filename"])
			}
		}
		return primary, rowBlob(parts)
	case "bundles":
		primary := strOf(row["id"])
		parts := []any{primary, row["description"], row["install_spec"]}
		appendStringSlice(&parts, row["expands_to"])
		return primary, rowBlob(parts)
	default: // host_tools
		primary := strOf(row["id"])
		parts := []any{primary, row["display_name"], row["min_version"]}
		if hm, ok := row["host_mappings"].([]any); ok {
			for _, raw := range hm {
				m, ok := asMap(raw)
				if !ok {
					continue
				}
				parts = append(parts, m["key"], m["provider"], m["map"])
			}
		}
		return primary, rowBlob(parts)
	}
}

func imageRowBlob(row map[string]any) (string, string) {
	primary := strOf(row["id"])
	parts := []any{
		primary, row["description"], row["kind"], row["url"], row["source_page"],
		row["filename"], row["guest_arch"],
	}
	appendStringSlice(&parts, row["supported_host_arch"])
	if cat, ok := asMap(row["catalog_selection"]); ok {
		parts = append(parts, cat["product"], cat["architecture"], cat["edition_note"])
	}
	appendStringSlice(&parts, row["tags"])
	appendStringSlice(&parts, row["use_cases"])
	appendStringSlice(&parts, row["recommended_bundles"])
	return primary, rowBlob(parts)
}

func packageVersionSummary(entry map[string]any) []any {
	versions, ok := asMap(entry["versions"])
	if !ok {
		return nil
	}
	defaultVer := strOf(entry["default_version"])
	if defaultVer == "" {
		defaultVer = "latest"
	}
	provider := strOf(entry["provider"])
	keys := sortedKeys(versions)
	var rows []any
	for _, ver := range keys {
		vdata, ok := asMap(versions[ver])
		if !ok {
			continue
		}
		row := map[string]any{
			"version": ver,
			"default": ver == defaultVer,
		}
		if provider == "winget" && strOf(vdata["winget_id"]) != "" {
			row["winget_id"] = vdata["winget_id"]
		}
		if provider == "choco" && strOf(vdata["choco_package"]) != "" {
			row["choco_package"] = vdata["choco_package"]
		}
		if provider == "exe" || provider == "msi" || provider == "zip" {
			if strOf(vdata["url"]) != "" {
				row["url"] = vdata["url"]
			}
			if strOf(vdata["filename"]) != "" {
				row["filename"] = vdata["filename"]
			}
		}
		rows = append(rows, row)
	}
	return rows
}

// BuildCatalogIndex builds a Python-parity searchable catalog index.
func BuildCatalogIndex(cat map[string]any, imageManifestIndex map[string]map[string]any) map[string]any {
	if imageManifestIndex == nil {
		imageManifestIndex = map[string]map[string]any{}
	}
	hp := HostPlatformFromRaw(runtime.GOOS, runtime.GOARCH)
	hostNorm := hp.HostArch

	var windowsOut []any
	for _, alias := range sortedKeys(mapSection(cat, "windows_images")) {
		entry, ok := asMap(mapSection(cat, "windows_images")[alias])
		if !ok {
			continue
		}
		row := map[string]any{
			"alias":         alias,
			"description":   entry["description"],
			"state_example": "windows.install.image: " + alias,
			"install_spec":  alias,
		}
		if entry["tags"] != nil {
			row["tags"] = entry["tags"]
		}
		if entry["use_cases"] != nil {
			row["use_cases"] = entry["use_cases"]
		}
		var mappings []any
		for _, mapName := range []string{"by_host_platform", "by_host_os", "by_host_arch"} {
			hostMap := mapSection(entry, mapName)
			for _, rawK := range sortedKeys(hostMap) {
				ae, ok := asMap(hostMap[rawK])
				if !ok {
					continue
				}
				mid := strOf(ae["image_manifest_id"])
				m := map[string]any{
					"map":               mapName,
					"key":               rawK,
					"image_manifest_id": mid,
				}
				if mapName == "by_host_arch" && hostNorm != "" {
					m["host_arch"] = rawK
					m["recommended_on_this_host"] = NormCPU(rawK) == hostNorm
				}
				if mapName == "by_host_platform" {
					m["recommended_on_this_host"] = strings.EqualFold(strings.TrimSpace(rawK), hp.ProfileKey)
				}
				if mid != "" {
					if img, ok := imageManifestIndex[mid]; ok {
						m["manifest_description"] = img["description"]
						m["kind"] = img["kind"]
						m["source_page"] = img["source_page"]
					}
				}
				mappings = append(mappings, m)
			}
		}
		row["host_mappings"] = mappings
		if ed, ok := asMap(entry["editions"]); ok {
			row["editions"] = ed
		}
		windowsOut = append(windowsOut, row)
	}

	var packagesOut []any
	for _, pid := range sortedKeys(mapSection(cat, "packages")) {
		entry, ok := asMap(mapSection(cat, "packages")[pid])
		if !ok {
			continue
		}
		var aliases []any
		if a, ok := entry["aliases"].([]any); ok {
			aliases = a
		}
		prow := map[string]any{
			"id":                   pid,
			"display_name":         entry["display_name"],
			"aliases":              aliases,
			"provider":             entry["provider"],
			"target":               entry["target"],
			"default_version":      entry["default_version"],
			"install_spec_example": pid + ":latest",
			"versions":             packageVersionSummary(entry),
		}
		if prow["display_name"] == nil || strOf(prow["display_name"]) == "" {
			prow["display_name"] = pid
		}
		if prow["target"] == nil || strOf(prow["target"]) == "" {
			prow["target"] = "guest"
		}
		if prow["default_version"] == nil || strOf(prow["default_version"]) == "" {
			prow["default_version"] = "latest"
		}
		packagesOut = append(packagesOut, prow)
	}

	var bundlesOut []any
	for _, bid := range sortedKeys(mapSection(cat, "bundles")) {
		entry, ok := asMap(mapSection(cat, "bundles")[bid])
		if !ok {
			continue
		}
		var expands []any
		if install, ok := entry["install"].([]any); ok {
			expands = install
		}
		bundlesOut = append(bundlesOut, map[string]any{
			"id":           bid,
			"description":  entry["description"],
			"install_spec": "bundle:" + bid,
			"expands_to":   expands,
		})
	}

	var hostToolsOut []any
	for _, tid := range sortedKeys(mapSection(cat, "host_tools")) {
		entry, ok := asMap(mapSection(cat, "host_tools")[tid])
		if !ok {
			continue
		}
		var mappings []any
		for _, mapName := range []string{"by_host_platform", "by_host_os", "by_host_arch"} {
			hostMap := mapSection(entry, mapName)
			for _, rawK := range sortedKeys(hostMap) {
				he, ok := asMap(hostMap[rawK])
				if !ok {
					continue
				}
				hm := map[string]any{
					"map":      mapName,
					"key":      rawK,
					"provider": he["provider"],
				}
				if mapName == "by_host_platform" {
					hm["recommended_on_this_host"] = strings.EqualFold(strings.TrimSpace(rawK), hp.ProfileKey)
				}
				mappings = append(mappings, hm)
			}
		}
		disp := strOf(entry["display_name"])
		if disp == "" {
			disp = tid
		}
		hostToolsOut = append(hostToolsOut, map[string]any{
			"id":            tid,
			"display_name":  disp,
			"target":        "host",
			"min_version":   entry["min_version"],
			"host_mappings": mappings,
		})
	}

	out := map[string]any{
		"version":        cat["version"],
		"windows_images": windowsOut,
		"packages":       packagesOut,
		"bundles":        bundlesOut,
		"host_tools":     hostToolsOut,
		"host_platform": map[string]any{
			"host_os": hp.HostOS, "host_arch": hp.HostArch, "profile_key": hp.ProfileKey,
			"raw_os": hp.RawOS, "raw_machine": hp.RawMachine,
		},
	}
	return out
}

// LoadImageManifestIndex maps image-manifest id → image object.
func LoadImageManifestIndex(manifestPath string) (map[string]map[string]any, error) {
	out := map[string]map[string]any{}
	if strings.TrimSpace(manifestPath) == "" {
		return out, nil
	}
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		if os.IsNotExist(err) {
			return out, nil
		}
		return nil, err
	}
	var data map[string]any
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, fmt.Errorf("parse image-manifest: %w", err)
	}
	images, _ := data["images"].([]any)
	for _, rawImg := range images {
		img, ok := asMap(rawImg)
		if !ok {
			continue
		}
		id := strOf(img["id"])
		if id == "" {
			continue
		}
		out[id] = img
	}
	return out, nil
}

// BuildImageManifestListing builds searchable image rows from a manifest path.
func BuildImageManifestListing(manifestPath string) (map[string]any, error) {
	imx, err := LoadImageManifestIndex(manifestPath)
	if err != nil {
		return nil, err
	}
	hp := HostPlatformFromRaw(runtime.GOOS, runtime.GOARCH)
	ids := make([]string, 0, len(imx))
	for id := range imx {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		return strings.ToLower(ids[i]) < strings.ToLower(ids[j])
	})
	var imagesOut []any
	for _, iid := range ids {
		img := imx[iid]
		qemu, _ := asMap(img["qemu"])
		supported := qemu["supported_host_arch"]
		rec := false
		if list, ok := supported.([]any); ok {
			for _, a := range list {
				if NormCPU(fmt.Sprint(a)) == hp.HostArch {
					rec = true
					break
				}
			}
		}
		row := map[string]any{
			"id":                       iid,
			"description":              img["description"],
			"kind":                     img["kind"],
			"url":                      img["url"],
			"source_page":              img["source_page"],
			"filename":                 img["filename"],
			"guest_arch":               qemu["guest_arch"],
			"supported_host_arch":      supported,
			"recommended_on_this_host": rec,
			"download_command":         "fenpod image download " + iid,
			"guide_command":            "fenpod image guide --image-id " + iid,
		}
		if cat, ok := asMap(img["catalog_selection"]); ok {
			row["catalog_selection"] = cat
		}
		if img["tags"] != nil {
			row["tags"] = img["tags"]
		}
		if img["use_cases"] != nil {
			row["use_cases"] = img["use_cases"]
		}
		if img["recommended_bundles"] != nil {
			row["recommended_bundles"] = img["recommended_bundles"]
		}
		imagesOut = append(imagesOut, row)
	}
	out := map[string]any{
		"version": 1,
		"images":  imagesOut,
		"host_platform": map[string]any{
			"host_os": hp.HostOS, "host_arch": hp.HostArch, "profile_key": hp.ProfileKey,
		},
	}
	if manifestPath != "" {
		out["manifest_path"] = manifestPath
	}
	// preserve version from file when present
	if raw, err := os.ReadFile(manifestPath); err == nil {
		var data map[string]any
		if json.Unmarshal(raw, &data) == nil && data["version"] != nil {
			out["version"] = data["version"]
		}
	}
	return out, nil
}

// SearchCatalogIndex filters catalog index rows.
func SearchCatalogIndex(index map[string]any, query string, kinds []string, limit int) SearchResult {
	tokens := TokenizeQuery(query)
	res := SearchResult{OK: true, Implementation: "go", Query: query, Tokens: tokens}
	if len(tokens) == 0 {
		return res
	}
	allowed := []struct {
		kind string
		key  string
	}{
		{"windows", "windows_images"},
		{"packages", "packages"},
		{"bundles", "bundles"},
		{"host_tools", "host_tools"},
	}
	want := map[string]bool{}
	if len(kinds) == 0 {
		for _, a := range allowed {
			want[a.kind] = true
		}
	} else {
		for _, k := range kinds {
			want[k] = true
		}
	}
	var hits []Hit
	for _, a := range allowed {
		if !want[a.kind] {
			continue
		}
		rows, _ := index[a.key].([]any)
		for _, raw := range rows {
			row, ok := asMap(raw)
			if !ok {
				continue
			}
			primary, blob := catalogRowBlob(a.kind, row)
			score := ScoreSearchMatch(primary, blob, tokens)
			if score < 0 {
				continue
			}
			hits = append(hits, Hit{Kind: a.kind, Score: score, ID: primary, Entry: row})
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].Score != hits[j].Score {
			return hits[i].Score > hits[j].Score
		}
		if hits[i].Kind != hits[j].Kind {
			return hits[i].Kind < hits[j].Kind
		}
		return hits[i].ID < hits[j].ID
	})
	if limit > 0 && len(hits) > limit {
		hits = hits[:limit]
	}
	res.Hits = hits
	res.Total = len(hits)
	if hp, ok := asMap(index["host_platform"]); ok {
		res.HostPlatform = hp
	}
	return res
}

// SearchImageManifestIndex filters image-manifest listing rows.
func SearchImageManifestIndex(index map[string]any, query string, limit int) SearchResult {
	tokens := TokenizeQuery(query)
	res := SearchResult{OK: true, Implementation: "go", Query: query, Tokens: tokens}
	if len(tokens) == 0 {
		return res
	}
	var hits []Hit
	rows, _ := index["images"].([]any)
	for _, raw := range rows {
		row, ok := asMap(raw)
		if !ok {
			continue
		}
		primary, blob := imageRowBlob(row)
		score := ScoreSearchMatch(primary, blob, tokens)
		if score < 0 {
			continue
		}
		hits = append(hits, Hit{Kind: "image", Score: score, ID: primary, Entry: row})
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].Score != hits[j].Score {
			return hits[i].Score > hits[j].Score
		}
		return hits[i].ID < hits[j].ID
	})
	if limit > 0 && len(hits) > limit {
		hits = hits[:limit]
	}
	res.Hits = hits
	res.Total = len(hits)
	if hp, ok := asMap(index["host_platform"]); ok {
		res.HostPlatform = hp
	}
	return res
}

// SearchCombined merges catalog and/or image hits by score.
func SearchCombined(catalogIndex, imageIndex map[string]any, query, scope string, limit int, catalogKinds []string) SearchResult {
	tokens := TokenizeQuery(query)
	res := SearchResult{OK: true, Implementation: "go", Query: query, Tokens: tokens}
	var merged []Hit
	if (scope == "all" || scope == "catalog") && catalogIndex != nil {
		cat := SearchCatalogIndex(catalogIndex, query, catalogKinds, 0)
		merged = append(merged, cat.Hits...)
		res.CatalogVersion = catalogIndex["version"]
	}
	if (scope == "all" || scope == "images") && imageIndex != nil {
		img := SearchImageManifestIndex(imageIndex, query, 0)
		merged = append(merged, img.Hits...)
		res.ImageManifestVersion = imageIndex["version"]
	}
	sort.Slice(merged, func(i, j int) bool {
		if merged[i].Score != merged[j].Score {
			return merged[i].Score > merged[j].Score
		}
		if merged[i].Kind != merged[j].Kind {
			return merged[i].Kind < merged[j].Kind
		}
		return merged[i].ID < merged[j].ID
	})
	if limit > 0 && len(merged) > limit {
		merged = merged[:limit]
	}
	res.Hits = merged
	res.Total = len(merged)
	return res
}

// FormatSearchResultsText renders a human-readable search listing.
func FormatSearchResultsText(result SearchResult, scope string) string {
	var lines []string
	matchWord := "matches"
	if result.Total == 1 {
		matchWord = "match"
	}
	lines = append(lines, fmt.Sprintf("Search: %q (%d %s)", result.Query, result.Total, matchWord))
	if len(result.Tokens) > 0 {
		lines = append(lines, "  Tokens: "+strings.Join(result.Tokens, ", "))
	}
	if result.HostPlatform != nil {
		if pk := strOf(result.HostPlatform["profile_key"]); pk != "" {
			lines = append(lines, fmt.Sprintf("  This host: %q", pk))
		}
	}
	lines = append(lines, "")
	if result.Total == 0 {
		lines = append(lines, "  No matches. Try shorter terms or fenpod catalog list / fenpod image list.")
		return strings.Join(lines, "\n") + "\n"
	}
	for _, hit := range result.Hits {
		entry := hit.Entry
		if entry == nil {
			entry = map[string]any{}
		}
		lines = append(lines, fmt.Sprintf("  [%s] %s  (score %d)", hit.Kind, hit.ID, hit.Score))
		switch hit.Kind {
		case "windows":
			if d := strOf(entry["description"]); d != "" {
				lines = append(lines, "    "+d)
			}
			lines = append(lines, "    State: windows.install.image: "+hit.ID)
		case "packages":
			disp := strOf(entry["display_name"])
			if disp != "" && disp != hit.ID {
				lines = append(lines, "    "+disp)
			}
			lines = append(lines, "    Provider: "+strOf(entry["provider"]))
			spec := strOf(entry["install_spec_example"])
			if spec == "" {
				spec = hit.ID + ":latest"
			}
			lines = append(lines, "    Install: "+spec)
		case "bundles":
			if d := strOf(entry["description"]); d != "" {
				lines = append(lines, "    "+d)
			}
			lines = append(lines, "    Install: bundle:"+hit.ID)
		case "host_tools":
			if d := strOf(entry["display_name"]); d != "" {
				lines = append(lines, "    "+d)
			}
			lines = append(lines, "    Target: host (fenpod host install …)")
		case "image":
			if d := strOf(entry["description"]); d != "" {
				lines = append(lines, "    "+d)
			}
			if k := strOf(entry["kind"]); k != "" {
				lines = append(lines, "    Kind: "+k)
			}
			if cmd := strOf(entry["download_command"]); cmd != "" {
				lines = append(lines, "    "+cmd)
			}
		}
		lines = append(lines, "")
	}
	if scope == "all" {
		lines = append(lines, "  Commands: fenpod catalog search … · fenpod image search …")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n") + "\n"
}

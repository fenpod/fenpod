package imagedl

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/paths"
)

const localISOCatalogName = "local-iso-catalog.json"

type LocalInstall struct {
	ImageID    string `json:"image_id"`
	Filename   string `json:"filename"`
	Path       string `json:"path,omitempty"`
	BuildMajor int    `json:"build_major,omitempty"`
	SizeBytes  int64  `json:"size_bytes,omitempty"`
	Selected   bool   `json:"selected"`
}

type LocalCatalogResult struct {
	OK             bool           `json:"ok"`
	Implementation string         `json:"implementation"`
	CatalogPath    string         `json:"catalog_path"`
	ISODrop        string         `json:"iso_drop"`
	Installs       []LocalInstall `json:"installs"`
	Message        string         `json:"message,omitempty"`
}

type localCatalogDoc struct {
	Version    int                       `json:"version"`
	Selections map[string]string         `json:"selections"`
	ByImageID  map[string][]localInstall `json:"by_image_id"`
}

type localInstall struct {
	Filename   string `json:"filename"`
	RelPath    string `json:"rel_path,omitempty"`
	BuildMajor int    `json:"build_major,omitempty"`
	SizeBytes  int64  `json:"size_bytes,omitempty"`
	ScannedAt  string `json:"scanned_at,omitempty"`
}

func vmDir() (string, error) {
	root, err := paths.ResolveHarnessRoot("")
	if err != nil {
		return "", err
	}
	return filepath.Join(root, paths.WindowsVMRelpath()), nil
}

func localISOCatalogPath(vmDir string) string {
	return filepath.Join(vmDir, localISOCatalogName)
}

func isoDropDir(vmDir string) string {
	return filepath.Join(vmDir, "iso-drop")
}

func emptyLocalCatalog() localCatalogDoc {
	return localCatalogDoc{
		Version: 1, Selections: map[string]string{}, ByImageID: map[string][]localInstall{},
	}
}

func loadLocalCatalog(vmDir string) localCatalogDoc {
	path := localISOCatalogPath(vmDir)
	raw, err := os.ReadFile(path)
	if err != nil {
		return emptyLocalCatalog()
	}
	var doc localCatalogDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return emptyLocalCatalog()
	}
	if doc.Selections == nil {
		doc.Selections = map[string]string{}
	}
	if doc.ByImageID == nil {
		doc.ByImageID = map[string][]localInstall{}
	}
	doc.Version = 1
	return doc
}

func saveLocalCatalog(vmDir string, doc localCatalogDoc) error {
	doc.Version = 1
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	path := localISOCatalogPath(vmDir)
	if err := paths.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o644)
}

func InferImageIDForISO(name string) string {
	u := strings.ToUpper(name)
	if strings.HasPrefix(u, "SERVER_EVAL") && strings.HasSuffix(strings.ToLower(name), ".iso") {
		return "ws2022-eval-x64"
	}
	if strings.Contains(u, "A64FRE") || strings.Contains(u, "ARM64") || strings.Contains(u, "AARCH64") {
		return "win11-client-arm64"
	}
	if strings.Contains(u, "X64FRE") || strings.Contains(u, "AMD64") ||
		strings.Contains(u, "_X64_") || strings.Contains(u, "-X64-") ||
		strings.Contains(u, "_X64.") || strings.Contains(u, "-X64.") ||
		strings.HasSuffix(strings.TrimSuffix(u, ".ISO"), "_X64") ||
		strings.HasSuffix(strings.TrimSuffix(u, ".ISO"), "-X64") {
		return "win11-client-x64"
	}
	return ""
}

func installRecord(isoPath, imageID, vmDir string) localInstall {
	st, _ := os.Stat(isoPath)
	var size int64
	if st != nil {
		size = st.Size()
	}
	build, _ := ParseWindowsISOBuildMajor(filepath.Base(isoPath))
	rel := filepath.Base(isoPath)
	if drop := isoDropDir(vmDir); strings.HasPrefix(isoPath, drop+string(filepath.Separator)) {
		if r, err := filepath.Rel(drop, isoPath); err == nil {
			rel = r
		}
	}
	return localInstall{
		Filename: filepath.Base(isoPath), RelPath: rel, BuildMajor: build,
		SizeBytes: size, ScannedAt: time.Now().UTC().Format(time.RFC3339),
	}
}

func resolveInstallPath(vmDir string, inst localInstall) string {
	drop := isoDropDir(vmDir)
	cands := []string{
		filepath.Join(drop, inst.Filename),
	}
	if inst.RelPath != "" {
		cands = append([]string{filepath.Join(drop, inst.RelPath)}, cands...)
	}
	for _, p := range cands {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			abs, _ := filepath.Abs(p)
			return abs
		}
	}
	return ""
}

func newestInstall(installs []localInstall) *localInstall {
	if len(installs) == 0 {
		return nil
	}
	best := &installs[0]
	for i := range installs {
		if installs[i].BuildMajor > best.BuildMajor {
			best = &installs[i]
		}
	}
	return best
}

// SyncLocalISOCatalog rescans iso-drop/*.iso into local-iso-catalog.json.
func SyncLocalISOCatalog() (LocalCatalogResult, error) {
	vm, err := vmDir()
	if err != nil {
		return LocalCatalogResult{}, err
	}
	doc := loadLocalCatalog(vm)
	drop := isoDropDir(vm)
	byID := map[string]map[string]localInstall{}
	for iid, installs := range doc.ByImageID {
		bucket := map[string]localInstall{}
		for _, inst := range installs {
			if inst.Filename != "" {
				bucket[inst.Filename] = inst
			}
		}
		byID[iid] = bucket
	}
	entries, _ := filepath.Glob(filepath.Join(drop, "*.iso"))
	for _, iso := range entries {
		iid := InferImageIDForISO(filepath.Base(iso))
		if iid == "" {
			// sidecar image_id
			metaPath := iso + ".fenpod-meta.json"
			if raw, err := os.ReadFile(metaPath); err == nil {
				var meta map[string]any
				if json.Unmarshal(raw, &meta) == nil {
					if s, _ := meta["image_id"].(string); strings.TrimSpace(s) != "" {
						iid = strings.TrimSpace(s)
					}
				}
			}
		}
		if iid == "" {
			continue
		}
		bucket := byID[iid]
		if bucket == nil {
			bucket = map[string]localInstall{}
			byID[iid] = bucket
		}
		bucket[filepath.Base(iso)] = installRecord(iso, iid, vm)
	}
	// prune missing
	doc.ByImageID = map[string][]localInstall{}
	for iid, bucket := range byID {
		var list []localInstall
		for _, inst := range bucket {
			if resolveInstallPath(vm, inst) == "" {
				continue
			}
			list = append(list, inst)
		}
		if len(list) == 0 {
			delete(doc.Selections, iid)
			continue
		}
		sort.Slice(list, func(i, j int) bool {
			return list[i].Filename < list[j].Filename
		})
		doc.ByImageID[iid] = list
		if doc.Selections[iid] == "" {
			if n := newestInstall(list); n != nil {
				doc.Selections[iid] = n.Filename
			}
		}
	}
	if err := saveLocalCatalog(vm, doc); err != nil {
		return LocalCatalogResult{}, err
	}
	// Build the listing from the just-saved doc — do not call ListLocalISOCatalog,
	// which would re-enter Sync when iso-drop has only unclassifiable ISOs.
	return localCatalogResult(vm, doc, ""), nil
}

func localCatalogResult(vm string, doc localCatalogDoc, imageID string) LocalCatalogResult {
	drop := isoDropDir(vm)
	imageID = strings.TrimSpace(imageID)
	var installs []LocalInstall
	ids := make([]string, 0, len(doc.ByImageID))
	for iid := range doc.ByImageID {
		if imageID == "" || iid == imageID {
			ids = append(ids, iid)
		}
	}
	sort.Strings(ids)
	for _, iid := range ids {
		sel := doc.Selections[iid]
		for _, inst := range doc.ByImageID[iid] {
			installs = append(installs, LocalInstall{
				ImageID: iid, Filename: inst.Filename, Path: resolveInstallPath(vm, inst),
				BuildMajor: inst.BuildMajor, SizeBytes: inst.SizeBytes,
				Selected: inst.Filename == sel,
			})
		}
	}
	return LocalCatalogResult{
		OK: true, Implementation: "go",
		CatalogPath: localISOCatalogPath(vm), ISODrop: drop,
		Installs: installs,
		Message:  fmt.Sprintf("%d local install(s)", len(installs)),
	}
}

// ListLocalISOCatalog returns installs from local-iso-catalog.json (syncs when empty).
func ListLocalISOCatalog(imageID string) (LocalCatalogResult, error) {
	vm, err := vmDir()
	if err != nil {
		return LocalCatalogResult{}, err
	}
	doc := loadLocalCatalog(vm)
	drop := isoDropDir(vm)
	if len(doc.ByImageID) == 0 {
		if matches, _ := filepath.Glob(filepath.Join(drop, "*.iso")); len(matches) > 0 {
			synced, err := SyncLocalISOCatalog()
			if err != nil {
				return LocalCatalogResult{}, err
			}
			if strings.TrimSpace(imageID) == "" {
				return synced, nil
			}
			// Sync already rescanned; filter without re-entering Sync.
			return localCatalogResult(vm, loadLocalCatalog(vm), imageID), nil
		}
	}
	return localCatalogResult(vm, doc, imageID), nil
}

// UseLocalISO selects filename for imageID and returns its absolute path.
func UseLocalISO(imageID, filename string) (string, error) {
	imageID = strings.TrimSpace(imageID)
	filename = strings.TrimSpace(filename)
	if imageID == "" || filename == "" {
		return "", fmt.Errorf("image local use requires <image-id> and --file <filename>")
	}
	vm, err := vmDir()
	if err != nil {
		return "", err
	}
	doc := loadLocalCatalog(vm)
	if len(doc.ByImageID) == 0 {
		if _, err := SyncLocalISOCatalog(); err != nil {
			return "", err
		}
		doc = loadLocalCatalog(vm)
	}
	installs := doc.ByImageID[imageID]
	var match *localInstall
	for i := range installs {
		if installs[i].Filename == filename {
			match = &installs[i]
			break
		}
	}
	if match == nil {
		return "", fmt.Errorf("no local install %q for image id %q (run: fenpod image local sync)", filename, imageID)
	}
	path := resolveInstallPath(vm, *match)
	if path == "" {
		return "", fmt.Errorf("ISO file missing on disk: %s", filename)
	}
	if doc.Selections == nil {
		doc.Selections = map[string]string{}
	}
	doc.Selections[imageID] = filename
	if err := saveLocalCatalog(vm, doc); err != nil {
		return "", err
	}
	return path, nil
}

// ResolveSelectedLocalISO returns the selected (or newest) local ISO path for imageID.
func ResolveSelectedLocalISO(imageID string) (string, error) {
	listing, err := ListLocalISOCatalog(imageID)
	if err != nil {
		return "", err
	}
	var selected, newest string
	var bestBuild int = -1
	for _, inst := range listing.Installs {
		if inst.Path == "" {
			continue
		}
		if inst.Selected {
			selected = inst.Path
		}
		if inst.BuildMajor >= bestBuild {
			bestBuild = inst.BuildMajor
			newest = inst.Path
		}
	}
	if selected != "" {
		return selected, nil
	}
	if newest != "" {
		return newest, nil
	}
	return "", fmt.Errorf("no local ISO for %q (fenpod image local sync / image download)", imageID)
}

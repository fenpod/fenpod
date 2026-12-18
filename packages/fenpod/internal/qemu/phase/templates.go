package phase

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"gopkg.in/yaml.v3"
)

type PhaseTemplateRef struct {
	Phase    string
	Path     string
	MinScore float64
	Region   *[4]float64
}

type PhaseTemplateSet struct {
	Locale          string
	ImageManifestID string
	Label           string
	CompareWidth    int
	Templates       []PhaseTemplateRef
}

var UserTemplatesRootOverride string

func BundledTemplatesRoot() string {
	if v := strings.TrimSpace(os.Getenv("FENPOD_INSTALL_PHASE_TEMPLATES")); v != "" {
		return v
	}
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return ""
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "..", "share", "install-phase-templates"))
}

func UserTemplatesRoot() string {
	if UserTemplatesRootOverride != "" {
		return UserTemplatesRootOverride
	}
	if v := strings.TrimSpace(os.Getenv("FENPOD_INSTALL_PHASE_USER_TEMPLATES")); v != "" {
		return v
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".fenpod", "install-phase-templates")
	}
	return filepath.Join(home, ".fenpod", "install-phase-templates")
}

func Locale() string {
	raw := strings.ToLower(strings.TrimSpace(os.Getenv("FENPOD_INSTALL_PHASE_LOCALE")))
	if raw == "" {
		return "en"
	}
	return raw
}

func loadManifest(path string) (map[string]any, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var data map[string]any
	if err := yaml.Unmarshal(raw, &data); err != nil {
		return nil, err
	}
	if data == nil {
		return nil, fmt.Errorf("install phase manifest must be a mapping: %s", path)
	}
	return data, nil
}

func mergeManifests(manifests ...map[string]any) map[string]any {
	out := map[string]any{
		"defaults": map[string]any{},
		"locales":  map[string]any{},
	}
	for _, manifest := range manifests {
		if defaults, ok := manifest["defaults"].(map[string]any); ok {
			dst := out["defaults"].(map[string]any)
			for k, v := range defaults {
				dst[k] = v
			}
		}
		locales, ok := manifest["locales"].(map[string]any)
		if !ok {
			continue
		}
		target := out["locales"].(map[string]any)
		for locale, localeData := range locales {
			ld, ok := localeData.(map[string]any)
			if !ok {
				continue
			}
			bucket, _ := target[locale].(map[string]any)
			if bucket == nil {
				bucket = map[string]any{}
				target[locale] = bucket
			}
			for k, v := range ld {
				bucket[k] = v
			}
		}
	}
	return out
}

func LoadInstallPhaseManifest() (map[string]any, error) {
	bundled, err := loadManifest(filepath.Join(BundledTemplatesRoot(), "manifest.yaml"))
	if err != nil {
		return nil, err
	}
	userManifest := filepath.Join(UserTemplatesRoot(), "manifest.yaml")
	if st, err := os.Stat(userManifest); err == nil && !st.IsDir() {
		user, err := loadManifest(userManifest)
		if err != nil {
			return nil, err
		}
		return mergeManifests(bundled, user), nil
	}
	return bundled, nil
}

func yamlFloat(v any, fallback float64) float64 {
	switch t := v.(type) {
	case float64:
		return t
	case int:
		return float64(t)
	case int64:
		return float64(t)
	default:
		return fallback
	}
}

func yamlInt(v any, fallback int) int {
	switch t := v.(type) {
	case int:
		return t
	case int64:
		return int(t)
	case float64:
		return int(t)
	default:
		return fallback
	}
}

func resolveImageEntry(manifest map[string]any, locale, imageManifestID string) (string, map[string]any, bool) {
	locales, ok := manifest["locales"].(map[string]any)
	if !ok {
		return "", nil, false
	}
	localeData, ok := locales[locale].(map[string]any)
	if !ok {
		return "", nil, false
	}
	if entry, ok := localeData[imageManifestID].(map[string]any); ok {
		return imageManifestID, entry, true
	}
	if fallback, ok := localeData["_default"].(map[string]any); ok {
		return "_default", fallback, true
	}
	return "", nil, false
}

func ResolvePhaseTemplateSet(locale, imageManifestID string) (*PhaseTemplateSet, error) {
	loc := strings.ToLower(locale)
	if loc == "" {
		loc = Locale()
	}
	manifest, err := LoadInstallPhaseManifest()
	if err != nil {
		return nil, err
	}
	resolvedID, entry, ok := resolveImageEntry(manifest, loc, imageManifestID)
	if !ok {
		return nil, nil
	}
	defaultCompare := 160
	defaultMin := 0.78
	if defaults, ok := manifest["defaults"].(map[string]any); ok {
		defaultCompare = yamlInt(defaults["compare_width"], defaultCompare)
		defaultMin = yamlFloat(defaults["min_match_score"], defaultMin)
	}
	compareWidth := yamlInt(entry["compare_width"], defaultCompare)
	label := imageManifestID
	if s, ok := entry["label"].(string); ok && s != "" {
		label = s
	}
	phases, ok := entry["phases"].(map[string]any)
	if !ok {
		return nil, nil
	}
	bundledRoot := filepath.Join(BundledTemplatesRoot(), loc, resolvedID)
	userRoot := filepath.Join(UserTemplatesRoot(), loc, resolvedID)
	var refs []PhaseTemplateRef
	for phaseName, phaseCfgRaw := range phases {
		phaseCfg, ok := phaseCfgRaw.(map[string]any)
		if !ok {
			continue
		}
		minScore := yamlFloat(phaseCfg["min_score"], defaultMin)
		var region *[4]float64
		if raw, ok := phaseCfg["region"].([]any); ok && len(raw) == 4 {
			r := [4]float64{
				yamlFloat(raw[0], 0), yamlFloat(raw[1], 0),
				yamlFloat(raw[2], 0), yamlFloat(raw[3], 0),
			}
			region = &r
		}
		names := []string{"reference.png"}
		if templates, ok := phaseCfg["templates"].([]any); ok {
			names = nil
			for _, x := range templates {
				names = append(names, fmt.Sprint(x))
			}
		}
		for _, name := range names {
			rel := filepath.Join(phaseName, name)
			userPath := filepath.Join(userRoot, rel)
			bundledPath := filepath.Join(bundledRoot, rel)
			path := bundledPath
			if st, err := os.Stat(userPath); err == nil && !st.IsDir() {
				path = userPath
			}
			if st, err := os.Stat(path); err == nil && !st.IsDir() {
				refs = append(refs, PhaseTemplateRef{
					Phase:    phaseName,
					Path:     path,
					MinScore: minScore,
					Region:   region,
				})
			}
		}
	}
	if len(refs) == 0 {
		return nil, nil
	}
	return &PhaseTemplateSet{
		Locale:          loc,
		ImageManifestID: resolvedID,
		Label:           label,
		CompareWidth:    compareWidth,
		Templates:       refs,
	}, nil
}

func CapturePhaseReference(sourcePNG, locale, imageManifestID, phaseName, filename string, toUserStore bool, maskRegion *[4]float64) (string, error) {
	if _, err := os.Stat(sourcePNG); err != nil {
		return "", err
	}
	if filename == "" {
		filename = "reference.png"
	}
	root := BundledTemplatesRoot()
	if toUserStore {
		root = UserTemplatesRoot()
	}
	destDir := filepath.Join(root, strings.ToLower(locale), imageManifestID, phaseName)
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return "", err
	}
	dest := filepath.Join(destDir, filename)
	if maskRegion == nil {
		raw, err := os.ReadFile(sourcePNG)
		if err != nil {
			return "", err
		}
		if err := os.WriteFile(dest, raw, 0o644); err != nil {
			return "", err
		}
		return dest, nil
	}
	img, err := LoadPNG(sourcePNG)
	if err != nil {
		return "", err
	}
	masked := ApplyOpaqueRegionMask(img, *maskRegion)
	if err := WritePNGRGBA(dest, masked); err != nil {
		return "", err
	}
	return dest, nil
}

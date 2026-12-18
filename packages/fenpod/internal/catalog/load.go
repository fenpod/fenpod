package catalog

import (
	"encoding/json"
	"os"
	"sort"
)

func Empty() map[string]any {
	return map[string]any{
		"version":        1,
		"windows_images": map[string]any{},
		"packages":       map[string]any{},
		"bundles":        map[string]any{},
	}
}

func ReadFile(path string) (map[string]any, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, loadErrorf("Catalog not found: %s", path)
	}
	var data any
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, loadErrorf("Invalid JSON in %s: %v", path, err)
	}
	return ValidatePayload(data)
}

func MergeFiles(base map[string]any, paths []string) (map[string]any, error) {
	merged := base
	if merged == nil {
		merged = Empty()
	}
	for _, p := range paths {
		overlay, err := ReadFile(p)
		if err != nil {
			return nil, err
		}
		merged, err = MergeCatalogs(merged, overlay)
		if err != nil {
			return nil, err
		}
	}
	return merged, nil
}

func cloneMap(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func mergeDictSection(base, overlay map[string]any) map[string]any {
	out := cloneMap(base)
	for k, v := range overlay {
		if ov, ok := asMap(v); ok {
			if existing, ok := asMap(out[k]); ok {
				merged := cloneMap(existing)
				for ik, iv := range ov {
					merged[ik] = iv
				}
				out[k] = merged
				continue
			}
		}
		out[k] = v
	}
	return out
}

func sortedCopy(in []string) []string {
	out := append([]string(nil), in...)
	sort.Strings(out)
	return out
}

func catalogVersion(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	default:
		return 0
	}
}

func ValidatePayload(data any) (map[string]any, error) {
	root, ok := asMap(data)
	if !ok {
		return nil, loadErrorf("catalog root must be a JSON object")
	}
	if catalogVersion(root["version"]) != 1 {
		return nil, loadErrorf("catalog version must be 1")
	}
	for _, key := range []string{"windows_images", "packages", "host_tools"} {
		if block := root[key]; block != nil {
			if _, ok := asMap(block); !ok {
				return nil, loadErrorf("catalog.%s must be an object", key)
			}
		}
	}
	if bundles := root["bundles"]; bundles != nil {
		if _, ok := asMap(bundles); !ok {
			return nil, loadErrorf("catalog.bundles must be an object")
		}
	}
	return root, nil
}

func MergeCatalogs(base, overlay map[string]any) (map[string]any, error) {
	if _, err := ValidatePayload(base); err != nil {
		return nil, err
	}
	if _, err := ValidatePayload(overlay); err != nil {
		return nil, err
	}
	out := cloneMap(base)
	out["version"] = 1
	for _, section := range []string{"windows_images", "packages", "bundles", "host_tools"} {
		b := mapSection(base, section)
		if b == nil {
			b = map[string]any{}
		}
		o := mapSection(overlay, section)
		if o == nil {
			o = map[string]any{}
		}
		if len(o) > 0 {
			out[section] = mergeDictSection(b, o)
		}
	}
	return out, nil
}

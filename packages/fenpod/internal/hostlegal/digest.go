package hostlegal

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

// CatalogManifestSHA256 matches Python host.catalog_digest (full catalog, sorted keys).
// Acceptance records pin this digest so a catalog change invalidates prior acceptances.
func CatalogManifestSHA256(catalog map[string]any) (string, error) {
	canonical, err := json.Marshal(sortKeys(catalog))
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(canonical)
	return hex.EncodeToString(sum[:]), nil
}

// sortKeys deep-copies maps so nested objects are also sorted by encoding/json.
func sortKeys(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, vv := range t {
			out[k] = sortKeys(vv)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, vv := range t {
			out[i] = sortKeys(vv)
		}
		return out
	default:
		return v
	}
}

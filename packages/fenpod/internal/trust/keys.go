package trust

import (
	"os"
	"path/filepath"
	"strings"

	_ "embed"
)

//go:embed keys/default.json
var bundledKeysJSON []byte

func BundledKeys() (Store, error) {
	return LoadKeysFromBytes(bundledKeysJSON)
}

func UserKeysPath() string {
	base := strings.TrimSpace(os.Getenv("FENPOD_CONFIG_DIR"))
	if base != "" {
		abs, err := filepath.Abs(base)
		if err == nil {
			return filepath.Join(abs, "trusted-keys.json")
		}
		return filepath.Join(base, "trusted-keys.json")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "fenpod", "trusted-keys.json")
}

func LoadTrustedKeys() (Store, error) {
	merged := NewStore()
	bundled, err := BundledKeys()
	if err != nil {
		return merged, err
	}
	for id, k := range bundled.Keys {
		merged.Keys[id] = k
	}
	if path := UserKeysPath(); path != "" {
		user, err := LoadKeysFromFile(path)
		if err != nil {
			return merged, err
		}
		for id, k := range user.Keys {
			merged.Keys[id] = k
		}
	}
	return merged, nil
}

package agent

import "github.com/fenpod/fenpod/packages/fenpod-agent/internal/config"

// Config holds guest agent runtime settings loaded from config.json.
type Config = config.Config

// DefaultConfig returns sensible defaults for local development.
func DefaultConfig() Config { return config.Default() }

// LoadConfig reads JSON config from path, applying defaults for empty fields.
func LoadConfig(path string) (Config, error) { return config.Load(path) }

// SaveConfig writes config JSON to path.
func SaveConfig(path string, cfg Config) error { return config.Save(path, cfg) }

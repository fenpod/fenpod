package config

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/paths"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/taskpolicy"
)

// Config holds guest agent runtime settings loaded from config.json.
type Config struct {
	Profile          string   `json:"profile"`
	Listen           string   `json:"listen"`
	Workdir          string   `json:"workdir"`
	TokenFile        string   `json:"tokenFile"`
	ArtifactHTTPBase string   `json:"artifactHttpBase"`
	ProgressURL      string   `json:"progressUrl"`
	RawExecEnabled   bool     `json:"rawExecEnabled"`
	LogLevel         string   `json:"logLevel"`
	ServiceName      string   `json:"serviceName"`
	AllowedTasks     []string `json:"allowedTasks,omitempty"`
	// AllowSleep leaves the guest's power settings alone. By default the agent
	// keeps a Fenpod VM awake (display on, no sleep or hibernation timeout).
	AllowSleep bool `json:"allowSleep,omitempty"`
}

// Default returns sensible defaults for local development.
func Default() Config {
	return Config{
		Profile:          "runtime",
		Listen:           "0.0.0.0:8080",
		Workdir:          paths.ProgramDataAgent,
		TokenFile:        paths.ProgramDataAgent + `\token.txt`,
		ArtifactHTTPBase: "http://10.0.2.2:18765",
		ProgressURL:      "http://10.0.2.2:18765/fenpod/progress/guest-to-host",
		RawExecEnabled:   false,
		LogLevel:         "info",
		ServiceName:      paths.DefaultServiceName,
		AllowedTasks:     append([]string(nil), taskpolicy.DefaultAllowedTasks...),
	}
}

// Load reads JSON config from path, applying defaults for empty fields.
func Load(path string) (Config, error) {
	cfg := Default()
	cfg.AllowedTasks = nil
	data, err := os.ReadFile(path)
	if err != nil {
		return cfg, fmt.Errorf("read config: %w", err)
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("parse config: %w", err)
	}
	def := Default()
	if cfg.Listen == "" {
		cfg.Listen = def.Listen
	}
	if cfg.Workdir == "" {
		cfg.Workdir = def.Workdir
	}
	if cfg.TokenFile == "" {
		cfg.TokenFile = def.TokenFile
	}
	if cfg.ServiceName == "" {
		cfg.ServiceName = def.ServiceName
	}
	if cfg.ArtifactHTTPBase == "" {
		cfg.ArtifactHTTPBase = def.ArtifactHTTPBase
	}
	if cfg.ProgressURL == "" {
		cfg.ProgressURL = def.ProgressURL
	}
	if cfg.LogLevel == "" {
		cfg.LogLevel = def.LogLevel
	}
	if len(cfg.AllowedTasks) == 0 {
		cfg.AllowedTasks = taskpolicy.ResolveAllowed(cfg.Profile, nil)
	}
	return cfg, nil
}

// Save writes config JSON to path.
func Save(path string, cfg Config) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
		return fmt.Errorf("write config: %w", err)
	}
	return nil
}

// FinalizeRuntime switches profile to runtime and refreshes allowed taskpolicy.
func FinalizeRuntime(path string) error {
	if _, err := os.Stat(path); err != nil {
		return nil
	}
	cfg, err := Load(path)
	if err != nil {
		return err
	}
	cfg.Profile = "runtime"
	cfg.RawExecEnabled = false
	cfg.AllowedTasks = taskpolicy.ResolveAllowed("runtime", nil)
	return Save(path, cfg)
}

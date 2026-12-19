package platform

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Windows Setup starts the bootstrap twice on a new install: once from its own
// SetupComplete hook and once at first logon, for the editions that skip the
// hook. The second run used to stop the agent, copy the same files over
// themselves and start it again: a few seconds with nobody listening, at the
// very moment the host has seen the agent and begins to talk to it. A bootstrap
// that finished leaves a stamp of what it installed; a later run with the same
// program, configuration and token, and the service running, has nothing to do.

const bootstrapStampFile = "bootstrap-stamp.json"

// bootstrapStamp identifies what a bootstrap run installs (SHA-256 of each file;
// "" for a file the run was not given).
type bootstrapStamp struct {
	Exe    string `json:"exe_sha256"`
	Config string `json:"config_sha256"`
	Token  string `json:"token_sha256"`
}

func bootstrapStampOf(exe, configPath, tokenPath string) (bootstrapStamp, error) {
	var stamp bootstrapStamp
	for _, f := range []struct {
		path string
		into *string
	}{{exe, &stamp.Exe}, {configPath, &stamp.Config}, {tokenPath, &stamp.Token}} {
		if strings.TrimSpace(f.path) == "" {
			continue
		}
		sum, err := fileSHA256(f.path)
		if err != nil {
			return bootstrapStamp{}, err
		}
		*f.into = sum
	}
	return stamp, nil
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func saveBootstrapStamp(workdir string, stamp bootstrapStamp) error {
	raw, err := json.Marshal(stamp)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(workdir, bootstrapStampFile), append(raw, '\n'), 0o644)
}

// bootstrapAlreadyDone reports whether an earlier bootstrap in workdir finished
// with exactly these inputs and its program is still the installed one. Any
// doubt (no stamp, an unreadable file, an agent upgraded since) means no.
func bootstrapAlreadyDone(workdir, installedExe string, now bootstrapStamp) bool {
	if now.Exe == "" {
		return false
	}
	if _, err := os.Stat(filepath.Join(workdir, "ready.json")); err != nil {
		return false
	}
	raw, err := os.ReadFile(filepath.Join(workdir, bootstrapStampFile))
	if err != nil {
		return false
	}
	var prev bootstrapStamp
	if err := json.Unmarshal(raw, &prev); err != nil || prev != now {
		return false
	}
	installed, err := fileSHA256(installedExe)
	return err == nil && installed == now.Exe
}

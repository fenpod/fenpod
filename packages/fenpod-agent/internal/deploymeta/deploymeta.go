package deploymeta

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/version"
)

const fileName = "agent-deploy.json"

type Info struct {
	Version          string `json:"version"`
	BuildTime        string `json:"build_time"`
	GitCommit        string `json:"git_commit"`
	BinaryPath       string `json:"binary_path"`
	BinarySHA256     string `json:"binary_sha256,omitempty"`
	BinaryModTime    string `json:"binary_mod_time,omitempty"`
	DeployedAt       string `json:"deployed_at,omitempty"`
	UpgradedAt       string `json:"upgraded_at,omitempty"`
	PreviousVersion  string `json:"previous_version,omitempty"`
	UpgradeSource    string `json:"upgrade_source,omitempty"`
	LastProcessStart string `json:"last_process_start,omitempty"`
}

func Path(workdir string) string {
	return filepath.Join(strings.TrimSpace(workdir), fileName)
}

func Load(workdir string) (Info, error) {
	path := Path(workdir)
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Info{}, nil
		}
		return Info{}, err
	}
	var info Info
	if err := json.Unmarshal(b, &info); err != nil {
		return Info{}, fmt.Errorf("parse %s: %w", path, err)
	}
	return info, nil
}

func RecordBootstrap(workdir, binaryPath string) error {
	return record(workdir, binaryPath, "", "bootstrap")
}

func RecordUpgrade(workdir, binaryPath, sourcePath string) error {
	return record(workdir, binaryPath, sourcePath, "upgrade")
}

func EnsurePresent(workdir, binaryPath string) error {
	if strings.TrimSpace(workdir) == "" {
		return nil
	}
	if _, err := os.Stat(Path(workdir)); err == nil {
		return nil
	}
	return RecordBootstrap(workdir, binaryPath)
}

func TouchProcessStart(workdir string, startedAt time.Time) error {
	info, err := Load(workdir)
	if err != nil {
		return err
	}
	if info.Version == "" {
		return nil
	}
	info.LastProcessStart = startedAt.UTC().Format(time.RFC3339Nano)
	return write(workdir, info)
}

func record(workdir, binaryPath, sourcePath, event string) error {
	workdir = strings.TrimSpace(workdir)
	binaryPath = strings.TrimSpace(binaryPath)
	if workdir == "" || binaryPath == "" {
		return fmt.Errorf("workdir and binary path required")
	}
	prev, _ := Load(workdir)
	now := time.Now().UTC().Format(time.RFC3339Nano)
	info := Info{
		Version:    version.Version,
		BuildTime:  version.BuildTime,
		GitCommit:  version.GitCommit,
		BinaryPath: binaryPath,
	}
	if stat, hash, err := binaryFingerprint(binaryPath); err == nil {
		info.BinaryModTime = stat.ModTime().UTC().Format(time.RFC3339Nano)
		info.BinarySHA256 = hash
	}
	switch event {
	case "bootstrap":
		info.DeployedAt = now
		info.UpgradedAt = ""
		info.PreviousVersion = ""
		info.UpgradeSource = ""
	case "upgrade":
		info.DeployedAt = prev.DeployedAt
		if info.DeployedAt == "" {
			info.DeployedAt = now
		}
		info.UpgradedAt = now
		info.PreviousVersion = prev.Version
		info.UpgradeSource = strings.TrimSpace(sourcePath)
	default:
		return fmt.Errorf("unknown deploy event: %s", event)
	}
	return write(workdir, info)
}

func write(workdir string, info Info) error {
	if err := os.MkdirAll(workdir, 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(info, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	return os.WriteFile(Path(workdir), b, 0o644)
}

func binaryFingerprint(path string) (os.FileInfo, string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, "", err
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		return nil, "", err
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return nil, "", err
	}
	return stat, hex.EncodeToString(h.Sum(nil)), nil
}

package repack

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
)

// Metadata is written beside a cached repacked ISO.
type Metadata struct {
	Fingerprint          string `json:"fingerprint"`
	SourceISO            string `json:"source_iso"`
	Autounattend         string `json:"autounattend,omitempty"`
	AttendedMinimal      bool   `json:"attended_minimal,omitempty"`
	NopromptEFI          string `json:"noprompt_efi"`
	ProvisioningEmbedded bool   `json:"provisioning_embedded"`
	// AgentToken is the guest agent token embedded in this ISO ("" when it embeds
	// none). A VM installed from a cached ISO must use this token, not a new one.
	AgentToken string `json:"agent_token,omitempty"`
}

// ReadMetadata loads the sidecar JSON for a cached repacked ISO.
func ReadMetadata(isoPath string) (Metadata, error) {
	raw, err := os.ReadFile(MetaPath(isoPath))
	if err != nil {
		return Metadata{}, err
	}
	var stored Metadata
	if err := json.Unmarshal(raw, &stored); err != nil {
		return Metadata{}, err
	}
	return stored, nil
}

func metadataMatches(isoPath string, expected Metadata) bool {
	stored, err := ReadMetadata(isoPath)
	if err != nil {
		return false
	}
	// The token is carried by the sidecar, not derived from the inputs.
	stored.AgentToken, expected.AgentToken = "", ""
	return reflect.DeepEqual(stored, expected)
}

// stagedAgentToken reads the agent token from a provisioning staging tree.
func stagedAgentToken(staging string) string {
	if staging == "" {
		return ""
	}
	raw, err := os.ReadFile(filepath.Join(staging, AgentTokenFile))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}

func writeMetadata(isoPath string, meta Metadata) error {
	raw, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	if meta.Fingerprint == "" || meta.SourceISO == "" {
		return fmt.Errorf("repack metadata requires fingerprint and source_iso")
	}
	// 0600: the sidecar may hold the agent token.
	_ = os.Remove(MetaPath(isoPath))
	return os.WriteFile(MetaPath(isoPath), raw, 0o600)
}

func invalidateCache(isoPath string) {
	_ = os.Remove(isoPath)
	_ = os.Remove(MetaPath(isoPath))
}

// reusableCachedISO reports whether the cached ISO at output can be reused for
// these options, and returns its stored metadata (which carries its agent token).
func reusableCachedISO(output string, expected Metadata, opts Options) (Metadata, bool) {
	if opts.Force || !metadataMatches(output, expected) {
		return Metadata{}, false
	}
	stored, err := ReadMetadata(output)
	if err != nil {
		return Metadata{}, false
	}
	if opts.RequireAgentToken != "" && stored.AgentToken != opts.RequireAgentToken {
		return Metadata{}, false
	}
	// An ISO that embeds provisioning but whose sidecar names no token predates
	// token adoption: its token is unknown, so it cannot be reused.
	if expected.ProvisioningEmbedded && stored.AgentToken == "" && stagedAgentToken(opts.ProvisioningStaging) != "" {
		return Metadata{}, false
	}
	st, err := os.Stat(output)
	if err != nil || st.Size() <= MinRepackedISOBytes {
		return Metadata{}, false
	}
	return stored, true
}

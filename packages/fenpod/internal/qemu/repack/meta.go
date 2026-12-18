package repack

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
)

// Metadata is written beside a cached repacked ISO.
type Metadata struct {
	Fingerprint          string `json:"fingerprint"`
	SourceISO            string `json:"source_iso"`
	Autounattend         string `json:"autounattend,omitempty"`
	AttendedMinimal      bool   `json:"attended_minimal,omitempty"`
	NopromptEFI          string `json:"noprompt_efi"`
	ProvisioningEmbedded bool   `json:"provisioning_embedded"`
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
	return reflect.DeepEqual(stored, expected)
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
	return os.WriteFile(MetaPath(isoPath), raw, 0o644)
}

func invalidateCache(isoPath string) {
	_ = os.Remove(isoPath)
	_ = os.Remove(MetaPath(isoPath))
}

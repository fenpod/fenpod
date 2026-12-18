package hostlegal

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Record is one persisted license acceptance.
type Record struct {
	DocumentID     string `json:"document_id"`
	ToolID         string `json:"tool_id"`
	ManifestSHA256 string `json:"manifest_sha256"`
	AcceptedAt     string `json:"accepted_at"`
	Method         string `json:"method"`
}

type store struct {
	Version     int      `json:"version"`
	Acceptances []Record `json:"acceptances"`
}

// AcceptancesPath returns ~/.config/fenpod/acceptances.json (XDG_CONFIG_HOME aware).
func AcceptancesPath() string {
	if base := os.Getenv("XDG_CONFIG_HOME"); base != "" {
		return filepath.Join(base, "fenpod", "acceptances.json")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".config", "fenpod", "acceptances.json")
	}
	return filepath.Join(home, ".config", "fenpod", "acceptances.json")
}

func loadStore(path string) store {
	raw, err := os.ReadFile(path)
	if err != nil {
		return store{Version: 1, Acceptances: []Record{}}
	}
	var data store
	if err := json.Unmarshal(raw, &data); err != nil {
		return store{Version: 1, Acceptances: []Record{}}
	}
	if data.Version != 1 {
		data.Version = 1
	}
	if data.Acceptances == nil {
		data.Acceptances = []Record{}
	}
	return data
}

// ListAcceptances returns recorded acceptances from path (default AcceptancesPath).
func ListAcceptances(path string) []Record {
	if path == "" {
		path = AcceptancesPath()
	}
	out := make([]Record, 0)
	for _, item := range loadStore(path).Acceptances {
		if item.DocumentID == "" || item.ToolID == "" || item.ManifestSHA256 == "" || item.AcceptedAt == "" {
			continue
		}
		if item.Method == "" {
			item.Method = "unknown"
		}
		out = append(out, item)
	}
	return out
}

// IsDocumentAccepted reports whether document_id was accepted for tool+catalog digest.
func IsDocumentAccepted(documentID, toolID, manifestSHA256, path string) bool {
	for _, rec := range ListAcceptances(path) {
		if rec.DocumentID == documentID && rec.ToolID == toolID && rec.ManifestSHA256 == manifestSHA256 {
			return true
		}
	}
	return false
}

// MissingDocumentIDs returns document ids not yet accepted for this tool+digest.
func MissingDocumentIDs(docs []Document, toolID, manifestSHA256, path string) []string {
	missing := make([]string, 0)
	for _, doc := range docs {
		if doc.ID == "" {
			continue
		}
		if !IsDocumentAccepted(doc.ID, toolID, manifestSHA256, path) {
			missing = append(missing, doc.ID)
		}
	}
	return missing
}

// RecordAcceptances appends missing acceptances and returns the store path.
func RecordAcceptances(documentIDs []string, toolID, manifestSHA256, method, path string) (string, error) {
	if path == "" {
		path = AcceptancesPath()
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	data := loadStore(path)
	existing := map[string]bool{}
	for _, r := range ListAcceptances(path) {
		key := r.DocumentID + "\x00" + r.ToolID + "\x00" + r.ManifestSHA256
		existing[key] = true
	}
	now := time.Now().UTC().Format("2006-01-02T15:04:05Z")
	if method == "" {
		method = "cli_flag"
	}
	for _, docID := range documentIDs {
		key := docID + "\x00" + toolID + "\x00" + manifestSHA256
		if existing[key] {
			continue
		}
		data.Acceptances = append(data.Acceptances, Record{
			DocumentID:     docID,
			ToolID:         toolID,
			ManifestSHA256: manifestSHA256,
			AcceptedAt:     now,
			Method:         method,
		})
		existing[key] = true
	}
	raw, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return "", err
	}
	raw = append(raw, '\n')
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		return "", fmt.Errorf("write acceptances: %w", err)
	}
	return path, nil
}

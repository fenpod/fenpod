package hostlegal

import (
	"strconv"
	"strings"
)

// Document is one catalog legal.documents entry.
type Document struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	URL   string `json:"url"`
	Kind  string `json:"kind"`
}

// Block is a normalized catalog legal object.
type Block struct {
	Summary      string     `json:"summary"`
	Acceptance   string     `json:"acceptance"`
	Documents    []Document `json:"documents"`
	InstallNotes string     `json:"install_notes,omitempty"`
}

var acceptanceModes = map[string]bool{
	"informational":           true,
	"required_before_install": true,
	"installer_ui":            true,
	"delegated":               true,
}

// NormalizeBlock returns a normalized legal block or nil.
func NormalizeBlock(raw any) *Block {
	m, ok := raw.(map[string]any)
	if !ok {
		return nil
	}
	docs := make([]Document, 0)
	if list, ok := m["documents"].([]any); ok {
		for _, item := range list {
			dm, ok := item.(map[string]any)
			if !ok {
				continue
			}
			id := strings.TrimSpace(strOf(dm["id"]))
			url := strings.TrimSpace(strOf(dm["url"]))
			if id == "" || url == "" {
				continue
			}
			title := strings.TrimSpace(strOf(dm["title"]))
			if title == "" {
				title = id
			}
			kind := strings.TrimSpace(strOf(dm["kind"]))
			if kind == "" {
				kind = "web"
			}
			docs = append(docs, Document{ID: id, Title: title, URL: url, Kind: kind})
		}
	}
	acceptance := strings.ToLower(strings.TrimSpace(strOf(m["acceptance"])))
	if acceptance == "" || !acceptanceModes[acceptance] {
		acceptance = "informational"
	}
	out := &Block{
		Summary:    strings.TrimSpace(strOf(m["summary"])),
		Acceptance: acceptance,
		Documents:  docs,
	}
	if notes := strings.TrimSpace(strOf(m["install_notes"])); notes != "" {
		out.InstallNotes = notes
	}
	return out
}

// ForHostEntry merges package-level legal with a platform mapping overlay.
func ForHostEntry(entry, mapping map[string]any) *Block {
	var base *Block
	if entry != nil {
		base = NormalizeBlock(entry["legal"])
	}
	var overlayRaw map[string]any
	var overlay *Block
	if mapping != nil {
		if raw, ok := mapping["legal"].(map[string]any); ok {
			overlayRaw = raw
			overlay = NormalizeBlock(raw)
		}
	}
	if base == nil && overlay == nil {
		return nil
	}
	if base == nil {
		return overlay
	}
	if overlay == nil {
		return base
	}
	merged := &Block{
		Summary:      base.Summary,
		Acceptance:   base.Acceptance,
		Documents:    append([]Document(nil), base.Documents...),
		InstallNotes: base.InstallNotes,
	}
	if s := strings.TrimSpace(strOf(overlayRaw["summary"])); s != "" {
		merged.Summary = s
	}
	if a := strings.TrimSpace(strOf(overlayRaw["acceptance"])); a != "" {
		merged.Acceptance = strings.ToLower(a)
		if !acceptanceModes[merged.Acceptance] {
			merged.Acceptance = "informational"
		}
	}
	if n := strings.TrimSpace(strOf(overlayRaw["install_notes"])); n != "" {
		merged.InstallNotes = n
	}
	if overlayRaw["documents"] != nil {
		seen := map[string]bool{}
		for _, d := range merged.Documents {
			seen[d.ID] = true
		}
		for _, d := range overlay.Documents {
			if !seen[d.ID] {
				merged.Documents = append(merged.Documents, d)
			}
		}
	}
	return merged
}

// AcceptanceRequired reports whether install must record document acceptances.
func AcceptanceRequired(legal *Block) bool {
	return legal != nil && legal.Acceptance == "required_before_install"
}

// FormatText returns a plain-text legal summary for a host tool.
func FormatText(toolID, displayName string, legal *Block, installURL string) string {
	var b strings.Builder
	if displayName == "" {
		displayName = toolID
	}
	b.WriteString(displayName)
	b.WriteString(" (")
	b.WriteString(toolID)
	b.WriteString(")\n")
	if legal == nil {
		b.WriteString("  No legal block in catalog for this tool.\n")
		return b.String()
	}
	if legal.Summary != "" {
		b.WriteString("  ")
		b.WriteString(legal.Summary)
		b.WriteString("\n")
	}
	b.WriteString("  Acceptance policy: ")
	b.WriteString(legal.Acceptance)
	b.WriteString("\n")
	for i, doc := range legal.Documents {
		b.WriteString("  ")
		b.WriteString(strconv.Itoa(i + 1))
		b.WriteString(". [")
		b.WriteString(doc.Title)
		b.WriteString("] ")
		b.WriteString(doc.URL)
		b.WriteString("\n")
	}
	if legal.InstallNotes != "" {
		b.WriteString("  Note: ")
		b.WriteString(legal.InstallNotes)
		b.WriteString("\n")
	}
	if installURL != "" {
		b.WriteString("  Install URL: ")
		b.WriteString(installURL)
		b.WriteString("\n")
	}
	return b.String()
}

func strOf(v any) string {
	switch t := v.(type) {
	case string:
		return t
	default:
		return ""
	}
}

// AsMap converts a Block to a JSON-friendly map (nil if legal is nil).
func AsMap(legal *Block) map[string]any {
	if legal == nil {
		return nil
	}
	docs := make([]any, 0, len(legal.Documents))
	for _, d := range legal.Documents {
		docs = append(docs, map[string]any{
			"id": d.ID, "title": d.Title, "url": d.URL, "kind": d.Kind,
		})
	}
	out := map[string]any{
		"summary":    legal.Summary,
		"acceptance": legal.Acceptance,
		"documents":  docs,
	}
	if legal.InstallNotes != "" {
		out["install_notes"] = legal.InstallNotes
	}
	return out
}

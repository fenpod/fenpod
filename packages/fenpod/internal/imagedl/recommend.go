package imagedl

import (
	"fmt"
	"runtime"
	"strings"
)

var (
	amd64RoleOrder = []string{"windows_server_eval_x64", "windows_11_client_amd64", "wde_ova_amd64"}
	arm64RoleOrder = []string{"windows_11_client_arm64"}
	fallbackID     = map[string]string{
		"amd64": "ws2022-eval-x64",
		"arm64": "win11-client-arm64",
	}
)

type RecommendResult struct {
	OK             bool     `json:"ok"`
	Implementation string   `json:"implementation"`
	HostArch       string   `json:"host_arch"`
	RecommendedID  string   `json:"recommended_id"`
	Candidates     []string `json:"candidates"`
	ManifestPath   string   `json:"manifest_path"`
	Message        string   `json:"message,omitempty"`
}

type GuideResult struct {
	OK             bool   `json:"ok"`
	Implementation string `json:"implementation"`
	ImageID        string `json:"image_id"`
	HostArch       string `json:"host_arch"`
	SourcePage     string `json:"source_page,omitempty"`
	URL            string `json:"url,omitempty"`
	Filename       string `json:"filename,omitempty"`
	Text           string `json:"text"`
	EvalCenterHint string `json:"eval_center_hint,omitempty"`
}

func imageRole(row map[string]any) string {
	q, _ := row["qemu"].(map[string]any)
	if q == nil {
		return ""
	}
	s, _ := q["role"].(string)
	return s
}

func hostSupported(row map[string]any, hostArch string) bool {
	q, _ := row["qemu"].(map[string]any)
	if q == nil {
		return false
	}
	supported, _ := q["supported_host_arch"].([]any)
	for _, a := range supported {
		if s, ok := a.(string); ok && normArch(s) == hostArch {
			return true
		}
	}
	return false
}

// Recommend picks the preferred image-manifest id for this host CPU.
func Recommend(manifestPath string) (RecommendResult, error) {
	if manifestPath == "" {
		var err error
		manifestPath, err = DefaultManifestPath()
		if err != nil {
			return RecommendResult{}, err
		}
	}
	m, err := LoadManifest(manifestPath)
	if err != nil {
		return RecommendResult{}, err
	}
	host := HostArch()
	var candidates []map[string]any
	var ids []string
	for _, row := range m.Images {
		if hostSupported(row, host) {
			candidates = append(candidates, row)
			ids = append(ids, strAny(row, "id"))
		}
	}
	rec := ""
	order := arm64RoleOrder
	if host == "amd64" {
		order = amd64RoleOrder
	}
	for _, role := range order {
		for _, row := range candidates {
			if imageRole(row) == role {
				rec = strAny(row, "id")
				break
			}
		}
		if rec != "" {
			break
		}
	}
	if rec == "" && len(candidates) > 0 {
		rec = strAny(candidates[0], "id")
	}
	if rec == "" {
		rec = fallbackID[host]
		if rec == "" {
			rec = fallbackID["amd64"]
		}
	}
	msg := fmt.Sprintf("recommended %s for host arch %s", rec, host)
	// On x64 the free Server evaluation comes first because it downloads without
	// a browser; say so, and name the desktop alternative when there is one.
	if strings.Contains(rec, "eval") {
		msg += " (free evaluation edition, direct download)"
		for _, id := range ids {
			if strings.HasPrefix(id, "win11-client") {
				msg += "; for a Windows 11 desktop use " + id
				break
			}
		}
	}
	return RecommendResult{
		OK: true, Implementation: "go", HostArch: host, RecommendedID: rec,
		Candidates: ids, ManifestPath: manifestPath,
		Message: msg,
	}, nil
}

// Guide builds operator text for obtaining a Windows ISO.
func Guide(imageID, manifestPath string, brief bool) (GuideResult, error) {
	rec, err := Recommend(manifestPath)
	if err != nil {
		return GuideResult{}, err
	}
	id := strings.TrimSpace(imageID)
	if id == "" {
		id = rec.RecommendedID
	}
	resolved, err := ResolveImage(id, rec.ManifestPath)
	if err != nil {
		text := fmt.Sprintf(
			"── Windows install image guide ──\n  Host arch: %s\n  Recommended id: %s\n  (manifest resolve failed: %v)\n  Try: fenpod image download %s\n",
			rec.HostArch, id, err, id,
		)
		return GuideResult{
			OK: true, Implementation: "go", ImageID: id, HostArch: rec.HostArch, Text: text,
			EvalCenterHint: "Go resolves microsoft_picker + Eval Center fwlink; browser fallback (Pro extension) when Sentinel blocks",
		}, nil
	}
	var b strings.Builder
	b.WriteString("── Windows install image guide ──\n")
	b.WriteString(fmt.Sprintf("  Host: %s/%s\n", runtime.GOOS, rec.HostArch))
	b.WriteString(fmt.Sprintf("  Use manifest entry: ISO_MANIFEST_ID=%s\n", id))
	b.WriteString(fmt.Sprintf("    export ISO_MANIFEST_ID=%s\n", id))
	if resolved.Image.Description != "" {
		b.WriteString(fmt.Sprintf("  Description: %s\n", resolved.Image.Description))
	}
	if resolved.Image.SourcePage != "" {
		b.WriteString(fmt.Sprintf("  Source page: %s\n", resolved.Image.SourcePage))
	}
	if resolved.URL != "" {
		b.WriteString(fmt.Sprintf("  Manifest URL: %s\n", resolved.URL))
	}
	if resolved.SuggestedDest != "" {
		b.WriteString(fmt.Sprintf("  Suggested dest: %s\n", resolved.SuggestedDest))
	}
	if resolved.LocalPath != "" {
		b.WriteString(fmt.Sprintf("  Local ISO: %s\n", resolved.LocalPath))
	}
	b.WriteString("\n  Quick path:\n")
	b.WriteString(fmt.Sprintf("    fenpod image download %s\n", id))
	b.WriteString("    # Win11: resolves Microsoft software-download picker → temporary CDN URL\n")
	b.WriteString("    # Server eval: Eval Center fwlink with browser-like headers\n")
	b.WriteString("    # Override: fenpod image download --url <direct.iso> --dest <path> --sha256 <hex>\n")
	if !brief {
		b.WriteString("\n  After download, ARM64 create-vm needs a repacked ISO (Autounattend+virtio):\n")
		b.WriteString("    fenpod image repack --source-iso <retail.iso> --unattend <rendered.xml>\n")
		b.WriteString("    or: fenpod create-vm --windows-iso <retail.iso> --unattend <rendered.xml>\n")
	}
	return GuideResult{
		OK: true, Implementation: "go", ImageID: id, HostArch: rec.HostArch,
		SourcePage: resolved.Image.SourcePage, URL: resolved.URL, Filename: resolved.Image.Filename,
		Text:           b.String(),
		EvalCenterHint: "Go microsoft_picker + fwlink; browser fallback (Pro extension) when Sentinel blocks headless API",
	}, nil
}

// WriteGuideFile is unused — kept out intentionally.

package imagedl

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod/internal/paths"
)

// DownloadPlan is a concrete fetch target after Microsoft picker / fwlink resolution.
type DownloadPlan struct {
	OK             bool              `json:"ok"`
	Implementation string            `json:"implementation"`
	ImageID        string            `json:"image_id,omitempty"`
	Strategy       string            `json:"strategy"`
	URL            string            `json:"url"`
	Dest           string            `json:"dest"`
	Filename       string            `json:"filename,omitempty"`
	Headers        map[string]string `json:"-"`
	ExpectedSHA256 string            `json:"expected_sha256,omitempty"`
	BuildMajor     int               `json:"build_major,omitempty"`
	ReleaseLabel   string            `json:"release_label,omitempty"`
	LocalPath      string            `json:"local_path,omitempty"`
	Message        string            `json:"message,omitempty"`
}

// LoadManifestEntry returns the raw images[] object for imageID.
func LoadManifestEntry(manifestPath, imageID string) (map[string]any, error) {
	if manifestPath == "" {
		var err error
		manifestPath, err = DefaultManifestPath()
		if err != nil {
			return nil, err
		}
	}
	m, err := LoadManifest(manifestPath)
	if err != nil {
		return nil, err
	}
	imageID = strings.TrimSpace(imageID)
	for _, row := range m.Images {
		if strAny(row, "id") == imageID {
			return row, nil
		}
	}
	return nil, fmt.Errorf("image-manifest has no id %q (try: fenpod image list)", imageID)
}

func suggestedISODest(filename string) string {
	if filename == "" {
		return ""
	}
	if hr, err := paths.ResolveHarnessRoot(""); err == nil {
		return filepath.Join(hr, paths.WindowsVMRelpath(), "iso-drop", filename)
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".fenpod", "cache", "iso-drop", filename)
	}
	return filename
}

// PrepareDownload resolves a fetchable URL for imageID (Microsoft picker → CDN, or fwlink/direct).
func PrepareDownload(imageID, manifestPath string) (DownloadPlan, error) {
	if manifestPath == "" {
		var err error
		manifestPath, err = DefaultManifestPath()
		if err != nil {
			return DownloadPlan{}, err
		}
	}
	entry, err := LoadManifestEntry(manifestPath, imageID)
	if err != nil {
		return DownloadPlan{}, err
	}
	img := parseImage(entry, HostArch())
	plan := DownloadPlan{
		OK: true, Implementation: "go", ImageID: imageID,
		URL: img.URL, Filename: img.Filename, ExpectedSHA256: img.SHA256,
	}
	if img.Filename != "" {
		plan.Dest = suggestedISODest(img.Filename)
	}
	if sel, err := ResolveSelectedLocalISO(imageID); err == nil {
		plan.LocalPath = sel
	} else {
		local := ListLocalISOs()
		for _, iso := range local.ISOs {
			if img.Filename != "" && strings.EqualFold(iso.Name, img.Filename) {
				plan.LocalPath = iso.Path
				break
			}
		}
	}

	referer := img.SourcePage
	language := "English (United States)"
	if block, ok := entry["microsoft_download"].(map[string]any); ok {
		if r := strAny(block, "referer"); r != "" {
			referer = r
		}
		if n, ok := intFromAny(block["build_major"]); ok {
			plan.BuildMajor = n
		}
		plan.ReleaseLabel = strAny(block, "release_label")
		if lang := strAny(block, "language"); lang != "" {
			language = lang
		}
	}

	if IsDirectISODownloadURL(img.URL) {
		plan.Strategy = "direct_fwlink"
		plan.Headers = CDNHeaders(referer)
		plan.Message = "direct/fwlink URL from image-manifest (Eval Center / CDN)"
		return plan, nil
	}
	if !IsSoftwareDownloadPageURL(img.URL) {
		plan.Strategy = "manifest_url"
		plan.Headers = CDNHeaders(referer)
		plan.Message = "using manifest URL as-is"
		return plan, nil
	}

	// iso-drop / local-iso-catalog selection: do not hit Microsoft Sentinel when already local.
	if plan.LocalPath != "" {
		if st, err := os.Stat(plan.LocalPath); err == nil && !st.IsDir() {
			plan.Strategy = "local_iso"
			plan.Dest = plan.LocalPath
			plan.Message = "using selected local ISO (skip Microsoft picker)"
			return plan, nil
		}
	}

	resolved, err := ResolveMicrosoftISOWithBrowserFallback(imageID, entry, true, manifestPath)
	if err != nil {
		return DownloadPlan{}, err
	}
	plan.Strategy = "microsoft_picker"
	plan.URL = resolved.URL
	plan.Filename = resolved.Filename
	plan.BuildMajor = resolved.BuildMajor
	plan.ReleaseLabel = resolved.ReleaseLabel
	plan.Dest = suggestedISODest(resolved.Filename)
	plan.Headers = CDNHeaders(referer)
	plan.Message = fmt.Sprintf(
		"resolved Microsoft %s ISO (%s) build %d → %s (CDN ~24h)",
		resolved.GuestArch, resolved.ReleaseLabel, resolved.BuildMajor, resolved.Filename,
	)
	if resolved.SHA256 != "" {
		plan.ExpectedSHA256 = resolved.SHA256
	} else if plan.ExpectedSHA256 == "" && img.VerifySHA256 {
		if dig, loc, err := FetchPublishSHA256(referer, language); err == nil {
			plan.ExpectedSHA256 = dig
			plan.Message += fmt.Sprintf(" sha256=%s…(%s)", dig[:16], loc)
		}
	}
	// Prefer catalog-selected ISO; else a scan match on the resolved retail filename.
	if sel, err := ResolveSelectedLocalISO(imageID); err == nil {
		plan.LocalPath = sel
	} else {
		for _, iso := range ListLocalISOs().ISOs {
			if strings.EqualFold(iso.Name, resolved.Filename) {
				plan.LocalPath = iso.Path
				break
			}
		}
	}
	return plan, nil
}

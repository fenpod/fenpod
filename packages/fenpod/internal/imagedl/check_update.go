package imagedl

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// GuestPlatformImageIDs are the common guest platform manifest ids for --all-platforms.
var GuestPlatformImageIDs = []string{
	"win11-client-arm64",
	"win11-client-x64",
	"ws2022-eval-x64",
}

// UpdateReport is the machine-readable check-update result for one image.
type UpdateReport struct {
	ImageID            string `json:"image_id"`
	LocalISO           string `json:"local_iso,omitempty"`
	LocalBuild         *int   `json:"local_build,omitempty"`
	LatestBuild        *int   `json:"latest_build,omitempty"`
	LatestRelease      string `json:"latest_release,omitempty"`
	LatestFilename     string `json:"latest_filename,omitempty"`
	LocalSizeBytes     *int64 `json:"local_size_bytes,omitempty"`
	RemoteSizeBytes    *int64 `json:"remote_size_bytes,omitempty"`
	ManifestSizeBytes  *int64 `json:"manifest_size_bytes,omitempty"`
	UpdateAvailable    *bool  `json:"update_available"`
	DownloadStrategy   string `json:"download_strategy,omitempty"`
	ResolutionSource   string `json:"resolution_source,omitempty"`
	LiveResolveError   string `json:"live_resolve_error,omitempty"`
	Error              string `json:"error,omitempty"`
	Skipped            string `json:"skipped,omitempty"`
	BrowserInstallHint string `json:"browser_install_hint,omitempty"`
}

// HeadContentLengthFn is injectable for tests (HEAD Content-Length).
var HeadContentLengthFn = HeadContentLength

// HeadContentLength returns Content-Length from a HEAD (or GET Range) request.
func HeadContentLength(rawURL string) (*int64, error) {
	client := HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	req, err := http.NewRequest(http.MethodHead, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent())
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 400 && resp.ContentLength >= 0 {
		n := resp.ContentLength
		return &n, nil
	}
	return nil, fmt.Errorf("HEAD %s: HTTP %d", rawURL, resp.StatusCode)
}

func ptrInt(n int) *int       { return &n }
func ptrInt64(n int64) *int64 { return &n }
func ptrBool(b bool) *bool    { return &b }

func manifestPickerBuild(entry map[string]any) (build int, release string, ok bool) {
	if n, ok := intFromAny(entry["build_major"]); ok && n > 0 {
		release = strAny(entry, "release_label")
		return n, release, true
	}
	return 0, "", false
}

// CheckImageUpdateAvailable compares a local ISO against the latest resolvable release.
func CheckImageUpdateAvailable(manifestPath, imageID, localISO string) (UpdateReport, error) {
	imageID = strings.TrimSpace(imageID)
	localISO = strings.TrimSpace(localISO)
	st, err := os.Stat(localISO)
	if err != nil {
		return UpdateReport{}, fmt.Errorf("local ISO: %w", err)
	}
	entry, err := LoadManifestEntry(manifestPath, imageID)
	if err != nil {
		return UpdateReport{}, err
	}
	url := strings.TrimSpace(strAny(entry, "url"))
	report := UpdateReport{
		ImageID:  imageID,
		LocalISO: localISO,
	}
	if n, ok := ParseWindowsISOBuildMajor(filepath.Base(localISO)); ok {
		report.LocalBuild = ptrInt(n)
	}

	if directDownloadImageIDs[imageID] || IsDirectISODownloadURL(url) {
		img := parseImage(entry, "")
		localSize := st.Size()
		report.LocalSizeBytes = ptrInt64(localSize)
		report.DownloadStrategy = "direct_fwlink"
		if remote, err := HeadContentLengthFn(img.URL); err == nil && remote != nil {
			report.RemoteSizeBytes = remote
			report.UpdateAvailable = ptrBool(*remote != localSize)
		} else if img.ContentLengthBytes > 0 {
			report.ManifestSizeBytes = ptrInt64(img.ContentLengthBytes)
			report.UpdateAvailable = ptrBool(img.ContentLengthBytes != localSize)
		}
		return report, nil
	}

	resolved, err := ResolveMicrosoftISOWithBrowserFallback(imageID, entry, true, manifestPath)
	if err != nil {
		if report.LocalBuild != nil {
			if mb, rel, ok := manifestPickerBuild(entry); ok {
				report.LatestBuild = ptrInt(mb)
				report.LatestRelease = rel
				report.UpdateAvailable = ptrBool(mb > *report.LocalBuild)
				report.DownloadStrategy = "microsoft_picker"
				report.ResolutionSource = "manifest_fallback"
				report.LiveResolveError = err.Error()
				report.BrowserInstallHint = BrowserInstallHint()
				return report, nil
			}
		}
		report.DownloadStrategy = "microsoft_picker"
		report.Error = err.Error()
		report.BrowserInstallHint = BrowserInstallHint()
		return report, nil
	}
	report.DownloadStrategy = "microsoft_picker"
	if resolved.BuildMajor > 0 {
		report.LatestBuild = ptrInt(resolved.BuildMajor)
	}
	report.LatestRelease = resolved.ReleaseLabel
	report.LatestFilename = resolved.Filename
	if report.LatestBuild != nil && report.LocalBuild != nil {
		report.UpdateAvailable = ptrBool(*report.LatestBuild > *report.LocalBuild)
	}
	return report, nil
}

// CheckGuestPlatformUpdates checks update status for each guest-platform id with a local ISO.
func CheckGuestPlatformUpdates(manifestPath string, imageIDs []string) ([]UpdateReport, error) {
	if len(imageIDs) == 0 {
		imageIDs = GuestPlatformImageIDs
	}
	var reports []UpdateReport
	for _, iid := range imageIDs {
		if _, err := LoadManifestEntry(manifestPath, iid); err != nil {
			continue
		}
		localISO, err := ResolveSelectedLocalISO(iid)
		if err != nil || localISO == "" {
			reports = append(reports, UpdateReport{
				ImageID: iid, Skipped: "no_local_iso",
			})
			continue
		}
		rep, err := CheckImageUpdateAvailable(manifestPath, iid, localISO)
		if err != nil {
			reports = append(reports, UpdateReport{ImageID: iid, Error: err.Error()})
			continue
		}
		reports = append(reports, rep)
	}
	return reports, nil
}

package imagedl

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod/internal/paths"
)

// HTTPClient is injectable for tests.
var HTTPClient = http.DefaultClient

type DownloadResult struct {
	OK             bool   `json:"ok"`
	Path           string `json:"path"`
	BytesWritten   int64  `json:"bytes_written"`
	Resumed        bool   `json:"resumed"`
	StatusCode     int    `json:"status_code"`
	Message        string `json:"message"`
	Implementation string `json:"implementation"`
}

// DownloadResumable fetches url into dest using Range when a .part file exists.
// Optional headers (User-Agent / Referer) are required for Microsoft CDN / fwlink URLs.
func DownloadResumable(url, dest string, headers map[string]string) (DownloadResult, error) {
	if strings.TrimSpace(url) == "" {
		return DownloadResult{}, fmt.Errorf("url required")
	}
	if dest == "" {
		return DownloadResult{}, fmt.Errorf("dest path required")
	}
	if err := paths.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return DownloadResult{}, err
	}
	part := dest + ".part"
	var offset int64
	if st, err := os.Stat(part); err == nil && !st.IsDir() {
		offset = st.Size()
	}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return DownloadResult{}, err
	}
	for k, v := range headers {
		if k != "" && v != "" {
			req.Header.Set(k, v)
		}
	}
	if offset > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
	}
	client := HTTPClient
	if client == nil || client == http.DefaultClient {
		client = &http.Client{} // no overall timeout for large ISOs
	}
	resp, err := client.Do(req)
	if err != nil {
		return DownloadResult{}, err
	}
	defer resp.Body.Close()

	resumed := false
	var f *os.File
	switch resp.StatusCode {
	case http.StatusOK:
		// Server ignored Range or full body — start fresh.
		offset = 0
		f, err = os.Create(part)
	case http.StatusPartialContent:
		resumed = true
		f, err = os.OpenFile(part, os.O_APPEND|os.O_WRONLY, 0o644)
	default:
		return DownloadResult{
			OK: false, Path: dest, StatusCode: resp.StatusCode, Implementation: "go",
			Message: fmt.Sprintf("unexpected HTTP %d", resp.StatusCode),
		}, fmt.Errorf("download HTTP %d", resp.StatusCode)
	}
	if err != nil {
		return DownloadResult{}, err
	}
	defer f.Close()

	progress := newProgressWriter(ProgressOut, dest, offset, expectedTotal(resp, offset))
	var body io.Reader = resp.Body
	if progress != nil {
		body = io.TeeReader(resp.Body, progress)
	}
	written, err := io.Copy(f, body)
	progress.done()
	if err != nil {
		return DownloadResult{
			OK: false, Path: dest, BytesWritten: written, Resumed: resumed,
			StatusCode: resp.StatusCode, Implementation: "go", Message: err.Error(),
		}, err
	}
	if err := f.Close(); err != nil {
		return DownloadResult{}, err
	}
	complete := true
	if resp.StatusCode == http.StatusOK {
		if cl := resp.Header.Get("Content-Length"); cl != "" {
			if n, e := strconv.ParseInt(cl, 10, 64); e == nil && n > 0 && written != n {
				complete = false
			}
		}
	}
	if resp.StatusCode == http.StatusPartialContent {
		if cr := resp.Header.Get("Content-Range"); strings.Contains(cr, "/") {
			parts := strings.Split(cr, "/")
			if total, e := strconv.ParseInt(parts[len(parts)-1], 10, 64); e == nil && total > 0 {
				if st, e2 := os.Stat(part); e2 == nil && st.Size() < total {
					complete = false
				}
			}
		}
	}
	msg := fmt.Sprintf("wrote %d bytes to %s", written, part)
	if !complete {
		return DownloadResult{
			OK: true, Path: part, BytesWritten: written, Resumed: resumed,
			StatusCode: resp.StatusCode, Implementation: "go",
			Message: msg + " (incomplete — re-run to resume)",
		}, nil
	}
	if err := os.Rename(part, dest); err != nil {
		return DownloadResult{}, err
	}
	return DownloadResult{
		OK: true, Path: dest, BytesWritten: written, Resumed: resumed,
		StatusCode: resp.StatusCode, Implementation: "go",
		Message: fmt.Sprintf("downloaded %s (%d bytes, resumed=%v)", dest, written, resumed),
	}, nil
}

// expectedTotal is the full size of the file being downloaded (0 when unknown):
// Content-Range total on a resumed request, else Content-Length.
func expectedTotal(resp *http.Response, offset int64) int64 {
	if resp.StatusCode == http.StatusPartialContent {
		if cr := resp.Header.Get("Content-Range"); strings.Contains(cr, "/") {
			parts := strings.Split(cr, "/")
			if total, err := strconv.ParseInt(parts[len(parts)-1], 10, 64); err == nil && total > 0 {
				return total
			}
		}
		if resp.ContentLength > 0 {
			return offset + resp.ContentLength
		}
		return 0
	}
	if resp.ContentLength > 0 {
		return resp.ContentLength
	}
	return 0
}

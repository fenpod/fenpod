// Package reposync mirrors a source tree from a host-served zip into the guest:
// download, verify sha256, extract next to the destination, then swap it in.
// The destination is only replaced after the new tree is fully extracted and verified.
package reposync

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/fsutil"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/httputil"
)

// Request describes one repo sync.
type Request struct {
	URL       string // zip URL (already validated against the fetch policy)
	SHA256    string // expected zip digest; empty = read URL + ".sha256", then trust the download
	DestDir   string // final tree location, e.g. C:\project\myapp
	Marker    string // file relative to DestDir that must exist (e.g. MyApp\MyApp.sln)
	StampPath string // records the digest of the zip currently extracted at DestDir
	WorkDir   string // scratch directory for the downloaded zip
	Force     bool   // re-sync even when the stamp matches
}

// Result reports what happened.
type Result struct {
	Status  string `json:"status"` // "up-to-date" or "synced"
	SHA256  string `json:"sha256"`
	DestDir string `json:"dest_dir"`
	Files   int    `json:"files,omitempty"`
}

// Sync brings DestDir in line with the zip at URL.
func Sync(ctx context.Context, req Request) (Result, error) {
	dest := filepath.Clean(req.DestDir)
	res := Result{DestDir: dest}
	if dest == "" || dest == "." || filepath.Dir(dest) == dest {
		return res, fmt.Errorf("dest_dir must be a non-root directory (got %q)", req.DestDir)
	}

	want := normalizeDigest(req.SHA256)
	if want == "" {
		want = fetchSidecarDigest(ctx, req.URL+".sha256")
	}
	if want != "" && !req.Force && markerPresent(dest, req.Marker) && readStamp(req.StampPath) == want {
		res.Status, res.SHA256 = "up-to-date", want
		return res, nil
	}

	if err := os.MkdirAll(req.WorkDir, 0o755); err != nil {
		return res, err
	}
	zipPath := filepath.Join(req.WorkDir, filepath.Base(dest)+".zip")
	defer os.Remove(zipPath)
	if err := httputil.DownloadToFile(ctx, req.URL, zipPath); err != nil {
		return res, err
	}
	got, err := fileDigest(zipPath)
	if err != nil {
		return res, err
	}
	if want != "" && got != want {
		return res, fmt.Errorf("zip sha256 %s does not match expected %s", got, want)
	}

	staging := dest + ".fenpod-sync-new"
	if err := removeAllRetry(staging); err != nil {
		return res, fmt.Errorf("clear staging dir: %w", err)
	}
	defer os.RemoveAll(staging)
	if err := fsutil.ExtractZip(zipPath, staging); err != nil {
		return res, fmt.Errorf("extract: %w", err)
	}
	// Host zips are built as "<name>/…": use that single top-level folder as the tree.
	tree := singleTopLevelDir(staging)
	if !markerPresent(tree, req.Marker) {
		return res, fmt.Errorf("zip does not contain marker %q", req.Marker)
	}
	res.Files = countFiles(tree)

	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return res, err
	}
	if err := removeAllRetry(dest); err != nil {
		return res, fmt.Errorf("remove previous tree %s (files in use?): %w", dest, err)
	}
	if err := os.Rename(tree, dest); err != nil {
		return res, fmt.Errorf("move new tree into place: %w", err)
	}
	if req.StampPath != "" {
		if err := os.MkdirAll(filepath.Dir(req.StampPath), 0o755); err != nil {
			return res, err
		}
		if err := os.WriteFile(req.StampPath, []byte(got+"\n"), 0o644); err != nil {
			return res, err
		}
	}
	res.Status, res.SHA256 = "synced", got
	return res, nil
}

func normalizeDigest(s string) string {
	fields := strings.Fields(strings.ToLower(s))
	if len(fields) == 0 || len(fields[0]) != sha256.Size*2 {
		return ""
	}
	if _, err := hex.DecodeString(fields[0]); err != nil {
		return ""
	}
	return fields[0]
}

// fetchSidecarDigest returns "" when the sidecar is missing or malformed.
func fetchSidecarDigest(ctx context.Context, url string) string {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return ""
	}
	resp, err := (&http.Client{Timeout: 60 * time.Second}).Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	return normalizeDigest(string(raw))
}

func readStamp(path string) string {
	if path == "" {
		return ""
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return normalizeDigest(string(raw))
}

func markerPresent(root, marker string) bool {
	if strings.TrimSpace(marker) == "" {
		info, err := os.Stat(root)
		return err == nil && info.IsDir()
	}
	rel := filepath.FromSlash(strings.ReplaceAll(marker, `\`, "/"))
	info, err := os.Stat(filepath.Join(root, rel))
	return err == nil && !info.IsDir()
}

func fileDigest(path string) (string, error) {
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

func singleTopLevelDir(dir string) string {
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || !entries[0].IsDir() {
		return dir
	}
	return filepath.Join(dir, entries[0].Name())
}

func countFiles(root string) int {
	n := 0
	_ = filepath.WalkDir(root, func(_ string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			n++
		}
		return nil
	})
	return n
}

// removeAllRetry tolerates short-lived locks (indexers, AV scans) on Windows.
func removeAllRetry(path string) error {
	var err error
	for attempt := 0; attempt < 10; attempt++ {
		if err = os.RemoveAll(path); err == nil {
			return nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	return err
}

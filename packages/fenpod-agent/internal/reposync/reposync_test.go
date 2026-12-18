package reposync

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod-core/transfer"
)

func makeZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, body := range files {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

type fakeHost struct {
	zip            []byte
	sidecar        string
	downloads      int
	truncateFirstN int // if >0, first N zip GETs return a short body (Content-Length = full size)
}

func (h *fakeHost) serve(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, ".sha256"):
			if h.sidecar == "" {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write([]byte(h.sidecar))
		default:
			h.downloads++
			w.Header().Set("Content-Length", strconv.Itoa(len(h.zip)))
			if dig := digest(h.zip); dig != "" {
				w.Header().Set("X-Fenpod-SHA256", dig)
			}
			if h.truncateFirstN > 0 && h.downloads <= h.truncateFirstN {
				_, _ = w.Write(h.zip[:min(64, len(h.zip))])
				return
			}
			_, _ = w.Write(h.zip)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func digest(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func request(t *testing.T, url string) Request {
	t.Helper()
	root := t.TempDir()
	return Request{
		URL:       url + "/workspace/.fenpod/app-repo.zip",
		DestDir:   filepath.Join(root, "project", "app"),
		Marker:    `src\App.sln`,
		StampPath: filepath.Join(root, "stamps", "app.sha256"),
		WorkDir:   filepath.Join(root, "work"),
	}
}

func TestSyncExtractsThenSkipsWhenUnchanged(t *testing.T) {
	host := &fakeHost{zip: makeZip(t, map[string]string{"app/src/App.sln": "v1", "app/README.md": "hi"})}
	host.sidecar = digest(host.zip) + "\n"
	req := request(t, host.serve(t).URL)

	res, err := Sync(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "synced" || res.Files != 2 || res.SHA256 != digest(host.zip) {
		t.Fatalf("first sync: %+v", res)
	}
	// The zip's single top-level folder becomes the destination itself.
	if raw, err := os.ReadFile(filepath.Join(req.DestDir, "src", "App.sln")); err != nil || string(raw) != "v1" {
		t.Fatalf("tree not in place: %v %q", err, raw)
	}

	res, err = Sync(context.Background(), req)
	if err != nil || res.Status != "up-to-date" {
		t.Fatalf("second sync: %+v err=%v", res, err)
	}
	if host.downloads != 1 {
		t.Fatalf("unchanged source must not be downloaded again (downloads=%d)", host.downloads)
	}
}

func TestSyncReplacesTreeWhenSourceChanges(t *testing.T) {
	host := &fakeHost{zip: makeZip(t, map[string]string{"app/src/App.sln": "v1", "app/old.txt": "x"})}
	host.sidecar = digest(host.zip)
	req := request(t, host.serve(t).URL)
	if _, err := Sync(context.Background(), req); err != nil {
		t.Fatal(err)
	}

	host.zip = makeZip(t, map[string]string{"app/src/App.sln": "v2"})
	host.sidecar = digest(host.zip)
	res, err := Sync(context.Background(), req)
	if err != nil || res.Status != "synced" {
		t.Fatalf("resync: %+v err=%v", res, err)
	}
	if raw, _ := os.ReadFile(filepath.Join(req.DestDir, "src", "App.sln")); string(raw) != "v2" {
		t.Fatalf("content not updated: %q", raw)
	}
	if _, err := os.Stat(filepath.Join(req.DestDir, "old.txt")); !os.IsNotExist(err) {
		t.Fatalf("files removed on the host must not linger in the guest")
	}
}

func TestSyncKeepsExistingTreeOnBadDownload(t *testing.T) {
	host := &fakeHost{zip: makeZip(t, map[string]string{"app/src/App.sln": "v1"})}
	host.sidecar = digest(host.zip)
	req := request(t, host.serve(t).URL)
	if _, err := Sync(context.Background(), req); err != nil {
		t.Fatal(err)
	}

	// Sidecar announces a new digest but the served zip is something else (truncated/corrupt).
	host.sidecar = strings.Repeat("ab", 32)
	if _, err := Sync(context.Background(), req); err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("expected digest mismatch, got %v", err)
	}
	// A zip without the marker is rejected before the old tree is touched.
	host.zip = makeZip(t, map[string]string{"app/other.txt": "x"})
	host.sidecar = digest(host.zip)
	if _, err := Sync(context.Background(), req); err == nil || !strings.Contains(err.Error(), "marker") {
		t.Fatalf("expected marker error, got %v", err)
	}
	if raw, _ := os.ReadFile(filepath.Join(req.DestDir, "src", "App.sln")); string(raw) != "v1" {
		t.Fatalf("previous tree must survive a failed sync, got %q", raw)
	}
}

func TestSyncWithoutSidecarAlwaysDownloads(t *testing.T) {
	host := &fakeHost{zip: makeZip(t, map[string]string{"app/src/App.sln": "v1"})}
	req := request(t, host.serve(t).URL)
	for i := 0; i < 2; i++ {
		if res, err := Sync(context.Background(), req); err != nil || res.Status != "synced" {
			t.Fatalf("sync %d: %+v err=%v", i, res, err)
		}
	}
	if host.downloads != 2 {
		t.Fatalf("without a digest the agent cannot know the tree is current (downloads=%d)", host.downloads)
	}
}

// Mirrors the demoapp-sync-repo incident: first GET over SLIRP truncates the zip;
// httputil retries and the sync succeeds without apply-layer intervention.
func TestSyncRecoversFromTruncatedZipDownload(t *testing.T) {
	transfer.TestingZeroBackoff(t)
	host := &fakeHost{
		zip:            makeZip(t, map[string]string{"app/src/App.sln": "ok", "app/a.txt": "x"}),
		truncateFirstN: 1,
	}
	host.sidecar = digest(host.zip)
	req := request(t, host.serve(t).URL)
	res, err := Sync(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "synced" {
		t.Fatalf("%+v", res)
	}
	if host.downloads < 2 {
		t.Fatalf("expected retry after truncate, downloads=%d", host.downloads)
	}
	if raw, _ := os.ReadFile(filepath.Join(req.DestDir, "src", "App.sln")); string(raw) != "ok" {
		t.Fatalf("%q", raw)
	}
}

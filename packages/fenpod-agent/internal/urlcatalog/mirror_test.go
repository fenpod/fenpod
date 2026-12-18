package urlcatalog

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type host struct {
	files     map[string][]byte // rel path -> content
	index     map[string]MirrorEntry
	downloads int
}

func (h *host) serve(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/mirror/mirror-index.json" {
			_ = json.NewEncoder(w).Encode(map[string]any{"version": 1, "url_catalog": h.index})
			return
		}
		body, ok := h.files[strings.TrimPrefix(r.URL.Path, "/mirror/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		h.downloads++
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func entry(rel string, body []byte) MirrorEntry {
	sum := sha256.Sum256(body)
	return MirrorEntry{Filename: filepath.Base(rel), RelPath: rel, SHA256: hex.EncodeToString(sum[:])}
}

func TestStageFromMirrorDownloadsVerifiesAndReuses(t *testing.T) {
	tarmed, drug := []byte("tarmed-installer"), []byte("drug-installer")
	h := &host{
		files: map[string][]byte{
			"url-catalog/tarmed/tarmedValidator100_222.exe": tarmed,
			"url-catalog/drug/drugValidator100_9.exe":       drug,
		},
	}
	h.index = map[string]MirrorEntry{
		"tarmed": entry("url-catalog/tarmed/tarmedValidator100_222.exe", tarmed),
		"drug":   entry("url-catalog/drug/drugValidator100_9.exe", drug),
	}
	base := h.serve(t)
	staging := t.TempDir()
	// An older build of the same installer must not survive next to the new one.
	if err := os.WriteFile(filepath.Join(staging, "tarmedValidator100_111.exe"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	items := []Item{{ID: "tarmed", InstallOnly: true}, {ID: "drug", InstallOnly: true}}

	index, err := FetchMirrorIndex(context.Background(), base)
	if err != nil {
		t.Fatal(err)
	}
	staged, err := StageFromMirror(context.Background(), base, items, index, staging)
	if err != nil {
		t.Fatal(err)
	}
	if len(staged) != 2 || staged[0].Status != "downloaded" || h.downloads != 2 {
		t.Fatalf("staged=%+v downloads=%d", staged, h.downloads)
	}
	if raw, _ := os.ReadFile(filepath.Join(staging, "tarmedValidator100_222.exe")); string(raw) != "tarmed-installer" {
		t.Fatalf("content %q", raw)
	}
	if _, err := os.Stat(filepath.Join(staging, "tarmedValidator100_111.exe")); !os.IsNotExist(err) {
		t.Fatal("older installer build was not removed")
	}

	// Second run: digests match, nothing is downloaded again.
	staged, err = StageFromMirror(context.Background(), base, items, index, staging)
	if err != nil || staged[0].Status != "cached" || h.downloads != 2 {
		t.Fatalf("rerun staged=%+v downloads=%d err=%v", staged, h.downloads, err)
	}
}

func TestStageFromMirrorRejectsCorruptDownload(t *testing.T) {
	h := &host{files: map[string][]byte{"url-catalog/lab/labValidator100_1.exe": []byte("truncated")}}
	h.index = map[string]MirrorEntry{"lab": entry("url-catalog/lab/labValidator100_1.exe", []byte("the real file"))}
	base := h.serve(t)
	staging := t.TempDir()
	_, err := StageFromMirror(context.Background(), base, []Item{{ID: "lab"}}, h.index, staging)
	if err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("expected digest mismatch, got %v", err)
	}
	if entries, _ := os.ReadDir(staging); len(entries) != 0 {
		t.Fatalf("a corrupt download must leave nothing behind, found %d file(s)", len(entries))
	}
}

func TestPartialMirrorStagesNothing(t *testing.T) {
	body := []byte("x")
	h := &host{files: map[string][]byte{"url-catalog/lab/labValidator100_1.exe": body}}
	h.index = map[string]MirrorEntry{"lab": entry("url-catalog/lab/labValidator100_1.exe", body)}
	base := h.serve(t)
	items := []Item{{ID: "lab"}, {ID: "migel"}}
	if got := Missing(items, h.index); len(got) != 1 || got[0] != "migel" {
		t.Fatalf("missing=%v", got)
	}
	if _, err := StageFromMirror(context.Background(), base, items, h.index, t.TempDir()); err == nil {
		t.Fatal("expected an error when the mirror lacks an item")
	}
	if h.downloads != 0 {
		t.Fatal("nothing may be downloaded when the mirror is incomplete")
	}
}

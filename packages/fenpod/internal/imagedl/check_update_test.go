package imagedl

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestCheckImageUpdateDirectFwlink(t *testing.T) {
	iso := filepath.Join(t.TempDir(), "SERVER_EVAL_x64FRE_en-us.iso")
	if err := os.WriteFile(iso, []byte("fake-iso-body"), 0o644); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "99999")
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(ts.Close)
	orig := HeadContentLengthFn
	HeadContentLengthFn = func(url string) (*int64, error) {
		n := int64(99999)
		return &n, nil
	}
	t.Cleanup(func() { HeadContentLengthFn = orig })

	man := filepath.Join(t.TempDir(), "image-manifest.json")
	doc := map[string]any{
		"version": 1,
		"images": []any{
			map[string]any{
				"id": "ws2022-eval-x64", "url": ts.URL + "/eval.iso",
				"filename":             "SERVER_EVAL_x64FRE_en-us.iso",
				"content_length_bytes": float64(13),
			},
		},
	}
	raw, _ := json.Marshal(doc)
	if err := os.WriteFile(man, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := CheckImageUpdateAvailable(man, "ws2022-eval-x64", iso)
	if err != nil {
		t.Fatal(err)
	}
	if rep.DownloadStrategy != "direct_fwlink" || rep.UpdateAvailable == nil || !*rep.UpdateAvailable {
		t.Fatalf("%+v", rep)
	}
}

func TestCheckImageUpdateManifestFallback(t *testing.T) {
	iso := filepath.Join(t.TempDir(), "26100.1_ARM64FRE_en-us.iso")
	if err := os.WriteFile(iso, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	man := filepath.Join(t.TempDir(), "image-manifest.json")
	doc := map[string]any{
		"version": 1,
		"images": []any{
			map[string]any{
				"id":                 "win11-client-arm64",
				"url":                "https://www.microsoft.com/en-us/software-download/windows11arm64",
				"filename":           "26100.1_ARM64FRE_en-us.iso",
				"build_major":        float64(26200),
				"release_label":      "25H2",
				"product_edition_id": float64(3324),
			},
		},
	}
	raw, _ := json.Marshal(doc)
	_ = os.WriteFile(man, raw, 0o644)

	origJSON := JSONGetFn
	JSONGetFn = func(client *http.Client, rawURL, referer string) (map[string]any, error) {
		return nil, errSentinel("blocked")
	}
	t.Cleanup(func() { JSONGetFn = origJSON })
	origBridge := BrowserBridgeFn
	BrowserBridgeFn = func(imageID, manifestPath string) (ResolvedMicrosoftISO, error) {
		return ResolvedMicrosoftISO{}, errSentinel("no browser")
	}
	t.Cleanup(func() { BrowserBridgeFn = origBridge })

	rep, err := CheckImageUpdateAvailable(man, "win11-client-arm64", iso)
	if err != nil {
		t.Fatal(err)
	}
	if rep.ResolutionSource != "manifest_fallback" || rep.UpdateAvailable == nil || !*rep.UpdateAvailable {
		t.Fatalf("%+v", rep)
	}
	if rep.LatestBuild == nil || *rep.LatestBuild != 26200 {
		t.Fatalf("%+v", rep)
	}
}

type errSentinel string

func (e errSentinel) Error() string { return string(e) }

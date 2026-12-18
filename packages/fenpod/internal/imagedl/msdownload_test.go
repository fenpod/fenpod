package imagedl

import (
	"net/http"
	"os"
	"strings"
	"testing"
)

func TestURLClassifiers(t *testing.T) {
	if !IsSoftwareDownloadPageURL("https://www.microsoft.com/software-download/windows11arm64") {
		t.Fatal("expected software-download page")
	}
	if IsSoftwareDownloadPageURL("https://go.microsoft.com/fwlink/p/?LinkID=1") {
		t.Fatal("fwlink is not a software-download page")
	}
	if !IsDirectISODownloadURL("https://go.microsoft.com/fwlink/p/?LinkID=2195280") {
		t.Fatal("expected fwlink direct")
	}
	if !IsDirectISODownloadURL("https://software.download.prss.microsoft.com/dbazure/abc/win.iso") {
		t.Fatal("expected prss direct")
	}
}

func TestFilenameAndBuild(t *testing.T) {
	uri := "https://software.download.prss.microsoft.com/dbazure/abc/26200.1_TEST_A64FRE_en-us.iso?sig=x"
	fn := FilenameFromDownloadURI(uri)
	if !strings.HasSuffix(fn, "_A64FRE_en-us.iso") {
		t.Fatalf("filename=%q", fn)
	}
	n, ok := ParseWindowsISOBuildMajor(
		"26200.6584.250915-1905.2H2_GE_RELEASE_CLIENTCONSUMER_RET_A64FRE_en-us.iso",
	)
	if !ok || n != 26200 {
		t.Fatalf("build=%d ok=%v", n, ok)
	}
	if _, ok := ParseWindowsISOBuildMajor("SERVER_EVAL_x64FRE_en-us.iso"); ok {
		t.Fatal("server eval should not parse build")
	}
}

func TestProductFromManifestBlock(t *testing.T) {
	block := map[string]any{
		"product_edition_id": float64(3324),
		"referer":            "https://example.com/arm",
		"guest_arch":         "arm64",
		"release_label":      "test",
		"build_major":        float64(26200),
	}
	prod := ProductFromManifest("win11-client-arm64", block)
	if prod == nil || prod.ProductEditionID != 3324 || prod.GuestArch != "arm64" {
		t.Fatalf("%+v", prod)
	}
	if ProductFromManifest("ws2022-eval-x64", nil) != nil {
		t.Fatal("server eval is direct download")
	}
}

func TestResolveMicrosoftISOMocked(t *testing.T) {
	t.Cleanup(func() { JSONGetFn = nil })
	JSONGetFn = func(_ *http.Client, rawURL, _ string) (map[string]any, error) {
		if strings.Contains(rawURL, "getskuinformationbyproductedition") {
			return map[string]any{
				"Skus": []any{
					map[string]any{"Id": "20075", "Language": "English (United States)"},
				},
			}, nil
		}
		if strings.Contains(rawURL, "GetProductDownloadLinksBySku") {
			return map[string]any{
				"ProductDownloadOptions": []any{
					map[string]any{
						"Uri":          "https://software.download.prss.microsoft.com/dbazure/x/26200.1_TEST_A64FRE_en-us.iso",
						"DownloadType": float64(2),
					},
				},
			}, nil
		}
		t.Fatalf("unexpected url %s", rawURL)
		return nil, nil
	}
	resolved, err := ResolveMicrosoftISO("win11-client-arm64", map[string]any{}, true)
	if err != nil {
		t.Fatal(err)
	}
	if resolved.GuestArch != "arm64" || resolved.BuildMajor != 26200 {
		t.Fatalf("%+v", resolved)
	}
	if !strings.HasSuffix(resolved.Filename, ".iso") {
		t.Fatalf("filename=%q", resolved.Filename)
	}
}

func TestResolveMicrosoftISOX64Mocked(t *testing.T) {
	t.Cleanup(func() { JSONGetFn = nil })
	JSONGetFn = func(_ *http.Client, rawURL, _ string) (map[string]any, error) {
		if strings.Contains(rawURL, "getskuinformationbyproductedition") {
			return map[string]any{
				"Skus": []any{map[string]any{"Id": "99", "Language": "English (United States)"}},
			}, nil
		}
		return map[string]any{
			"ProductDownloadOptions": []any{
				map[string]any{
					"Uri":          "https://software.download.prss.microsoft.com/dbazure/x/26200.1_TEST_X64FRE_en-us.iso",
					"DownloadType": float64(1),
				},
			},
		}, nil
	}
	resolved, err := ResolveMicrosoftISO("win11-client-x64", nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if resolved.GuestArch != "amd64" || !strings.Contains(resolved.Filename, "X64FRE") {
		t.Fatalf("%+v", resolved)
	}
}

func TestResolveDownloadURLSkipsDirectFwlink(t *testing.T) {
	got, err := ResolveDownloadURLForManifestEntry(
		"ws2022-eval-x64",
		"https://go.microsoft.com/fwlink/p/?LinkID=2195280",
		map[string]any{},
		true,
	)
	if err != nil || got != nil {
		t.Fatalf("got=%v err=%v", got, err)
	}
}

func TestPrepareDownloadDirectFwlink(t *testing.T) {
	dir := t.TempDir()
	manifest := dir + "/image-manifest.json"
	raw := `{
  "version": 1,
  "images": [{
    "id": "ws2022-eval-x64",
    "url": "https://go.microsoft.com/fwlink/p/?LinkID=2195280",
    "filename": "SERVER_EVAL_x64FRE_en-us.iso",
    "source_page": "https://www.microsoft.com/en-us/evalcenter/evaluate-windows-server-2022",
    "sha256": "abc",
    "qemu": {"guest_arch": "amd64", "supported_host_arch": ["amd64"]}
  }]
}`
	if err := writeFile(manifest, raw); err != nil {
		t.Fatal(err)
	}
	plan, err := PrepareDownload("ws2022-eval-x64", manifest)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Strategy != "direct_fwlink" || plan.Headers["Referer"] == "" {
		t.Fatalf("%+v headers=%v", plan, plan.Headers)
	}
}

func TestPrepareDownloadMicrosoftPicker(t *testing.T) {
	isolateLocalISORoots(t)
	t.Cleanup(func() { JSONGetFn = nil })
	JSONGetFn = func(_ *http.Client, rawURL, _ string) (map[string]any, error) {
		if strings.Contains(rawURL, "getskuinformationbyproductedition") {
			return map[string]any{
				"Skus": []any{map[string]any{"Id": "1", "Language": "English (United States)"}},
			}, nil
		}
		return map[string]any{
			"ProductDownloadOptions": []any{
				map[string]any{
					"Uri":          "https://software.download.prss.microsoft.com/x/26200.1_TEST_A64FRE_en-us.iso",
					"DownloadType": float64(2),
				},
			},
		}, nil
	}
	dir := t.TempDir()
	manifest := dir + "/image-manifest.json"
	raw := `{
  "version": 1,
  "images": [{
    "id": "win11-client-arm64",
    "url": "https://www.microsoft.com/software-download/windows11arm64",
    "filename": "win11-arm64-multi-edition.iso",
    "sha256": "deadbeef",
    "microsoft_download": {
      "product_edition_id": 3324,
      "referer": "https://www.microsoft.com/en-us/software-download/windows11arm64",
      "guest_arch": "arm64",
      "release_label": "25H2",
      "build_major": 26200
    },
    "qemu": {"guest_arch": "arm64", "supported_host_arch": ["arm64"]}
  }]
}`
	if err := writeFile(manifest, raw); err != nil {
		t.Fatal(err)
	}
	plan, err := PrepareDownload("win11-client-arm64", manifest)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Strategy != "microsoft_picker" {
		t.Fatalf("strategy=%q", plan.Strategy)
	}
	if !strings.Contains(plan.URL, "prss.microsoft.com") {
		t.Fatalf("url=%q", plan.URL)
	}
	if plan.ExpectedSHA256 != "deadbeef" {
		t.Fatalf("sha=%q", plan.ExpectedSHA256)
	}
	if plan.Headers["User-Agent"] == "" || plan.Headers["Referer"] == "" {
		t.Fatalf("headers=%v", plan.Headers)
	}
}

func writeFile(path, body string) error {
	return os.WriteFile(path, []byte(body), 0o644)
}

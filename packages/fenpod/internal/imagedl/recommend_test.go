package imagedl

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRecommendArm64(t *testing.T) {
	dir := t.TempDir()
	manifest := filepath.Join(dir, "image-manifest.json")
	raw := `{
  "version": 1,
  "images": [
    {"id":"ws2022-eval-x64","qemu":{"role":"windows_server_eval_x64","supported_host_arch":["amd64"]}},
    {"id":"win11-client-arm64","qemu":{"role":"windows_11_client_arm64","supported_host_arch":["arm64"]}}
  ]
}`
	if err := os.WriteFile(manifest, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := Recommend(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if res.HostArch == "arm64" && res.RecommendedID != "win11-client-arm64" {
		t.Fatalf("%+v", res)
	}
	if res.HostArch == "amd64" && res.RecommendedID != "ws2022-eval-x64" {
		t.Fatalf("%+v", res)
	}
}

func TestGuide(t *testing.T) {
	dir := t.TempDir()
	manifest := filepath.Join(dir, "image-manifest.json")
	raw := `{"version":1,"images":[{"id":"demo","url":"https://example.test/a.iso","filename":"a.iso","source_page":"https://example.test/","qemu":{"role":"windows_11_client_arm64","supported_host_arch":["arm64","amd64"]}}]}`
	if err := os.WriteFile(manifest, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	g, err := Guide("demo", manifest, true)
	if err != nil || !g.OK || g.ImageID != "demo" {
		t.Fatalf("%+v %v", g, err)
	}
	if g.Text == "" || g.URL == "" {
		t.Fatalf("%+v", g)
	}
}

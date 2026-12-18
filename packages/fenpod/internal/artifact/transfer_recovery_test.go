package artifact

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod-core/transfer"
)

func TestPutFileWithSHARejectsShortBody(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "short.bin")
	body := []byte("partial")
	_, err := putFileWithSHA(dest, bytes.NewReader(body), transfer.HexSHA256(body), 1000)
	if err == nil || !strings.Contains(err.Error(), "short") {
		t.Fatalf("want short upload error, got %v", err)
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatal("short upload must not leave dest file")
	}
}

func TestPutFileWithSHARejectsChecksumMismatch(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "bad.bin")
	body := []byte("payload")
	_, err := putFileWithSHA(dest, bytes.NewReader(body), strings.Repeat("0", 64), int64(len(body)))
	if err == nil || !strings.Contains(err.Error(), "sha256") {
		t.Fatalf("want sha mismatch, got %v", err)
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatal("bad checksum must not leave dest file")
	}
}

func TestVSLayoutPutGoodSHAThenGET(t *testing.T) {
	t.Skip("host /mirror/ is Fenpod Pro")
	cache := t.TempDir()
	t.Setenv("FENPOD_HOST_CACHE_ROOT", cache)
	s := startTestServer(t, Roots{HarnessRoot: t.TempDir()})
	base := "http://127.0.0.1:" + strconv.Itoa(s.Port())
	body := bytes.Repeat([]byte("L"), 8192)
	sum := transfer.HexSHA256(body)
	req, err := http.NewRequest(http.MethodPut, base+"/mirror/toolchain/visual-studio/layout/ok.bin", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.ContentLength = int64(len(body))
	req.Header.Set(transfer.HeaderSHA256, sum)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT %d %s", resp.StatusCode, raw)
	}
	get, err := http.Get(base + "/mirror/toolchain/visual-studio/layout/ok.bin")
	if err != nil {
		t.Fatal(err)
	}
	defer get.Body.Close()
	got, err := io.ReadAll(get.Body)
	if err != nil || !bytes.Equal(got, body) {
		t.Fatalf("get len=%d err=%v", len(got), err)
	}
	if get.Header.Get(transfer.HeaderSHA256) != sum {
		t.Fatalf("sha=%s want=%s", get.Header.Get(transfer.HeaderSHA256), sum)
	}
}

func TestProbePutChecksumMismatchNoStore(t *testing.T) {
	t.Setenv("FENPOD_TRANSFER_PROBE", "1")
	ws := t.TempDir()
	s := startTestServer(t, Roots{HarnessRoot: t.TempDir(), WorkspaceRoot: ws})
	base := "http://127.0.0.1:" + strconv.Itoa(s.Port())
	body := []byte("probe-bytes")
	req, err := http.NewRequest(http.MethodPut, base+"/probe/bad.bin", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.ContentLength = int64(len(body))
	req.Header.Set(transfer.HeaderSHA256, strings.Repeat("0", 64))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status=%d", resp.StatusCode)
	}
	get, err := http.Get(base + "/probe/bad.bin")
	if err != nil {
		t.Fatal(err)
	}
	_ = get.Body.Close()
	if get.StatusCode != http.StatusNotFound {
		t.Fatalf("corrupt upload must not be stored; status=%d", get.StatusCode)
	}
}

func TestServeFileUsesSidecarSHA(t *testing.T) {
	harness := t.TempDir()
	f := filepath.Join(harness, "workspace-zip.bin")
	payload := []byte("sidecar-payload")
	if err := os.WriteFile(f, payload, 0o644); err != nil {
		t.Fatal(err)
	}
	sum := transfer.HexSHA256(payload)
	if err := transfer.WriteSidecar(f, sum); err != nil {
		t.Fatal(err)
	}
	s := startTestServer(t, Roots{HarnessRoot: harness})
	resp, err := http.Get("http://127.0.0.1:" + strconv.Itoa(s.Port()) + "/harness/workspace-zip.bin")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.Header.Get(transfer.HeaderSHA256) != sum {
		t.Fatalf("got %s", resp.Header.Get(transfer.HeaderSHA256))
	}
}

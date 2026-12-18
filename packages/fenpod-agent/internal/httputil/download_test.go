package httputil_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/httputil"
	"github.com/fenpod/fenpod/packages/fenpod-core/transfer"
)

func TestDownloadToFile(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("payload"))
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "artifact.bin")
	if err := httputil.DownloadToFile(context.Background(), srv.URL, dest); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "payload" {
		t.Fatalf("got %q", string(b))
	}
}

func TestDownloadToFileRetriesTruncatedThenOK(t *testing.T) {
	transfer.TestingZeroBackoff(t)
	payload := bytesRepeat('A', 256*1024)
	sum := sha256.Sum256(payload)
	digest := hex.EncodeToString(sum[:])
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n := hits.Add(1)
		w.Header().Set("Content-Length", "262144")
		w.Header().Set(transfer.HeaderSHA256, digest)
		if n == 1 {
			_, _ = w.Write(payload[:1000])
			return
		}
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "big.bin")
	if err := httputil.DownloadToFile(context.Background(), srv.URL, dest); err != nil {
		t.Fatal(err)
	}
	if hits.Load() < 2 {
		t.Fatalf("expected retry, hits=%d", hits.Load())
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(payload) {
		t.Fatalf("len got=%d want=%d", len(got), len(payload))
	}
}

func TestDownloadToFileChecksumMismatchExhaustsRetries(t *testing.T) {
	transfer.TestingZeroBackoff(t)
	payload := []byte("hello-transfer")
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Length", "14")
		w.Header().Set(transfer.HeaderSHA256, strings.Repeat("0", 64))
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "bad.bin")
	err := httputil.DownloadToFile(context.Background(), srv.URL, dest)
	if err == nil {
		t.Fatal("expected checksum error")
	}
	if !strings.Contains(err.Error(), "checksum") && !strings.Contains(err.Error(), "sha256") {
		t.Fatalf("want checksum context: %v", err)
	}
	if hits.Load() != int32(transfer.MaxAttempts) {
		t.Fatalf("hits=%d want=%d", hits.Load(), transfer.MaxAttempts)
	}
	var te *transfer.Error
	if !errors.As(err, &te) {
		t.Fatalf("want transfer.Error, got %T %v", err, err)
	}
}

func TestDownloadToFileVerifiesMatchingSHA(t *testing.T) {
	payload := []byte("verified")
	sum := sha256.Sum256(payload)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set(transfer.HeaderSHA256, hex.EncodeToString(sum[:]))
		_, _ = w.Write(payload)
	}))
	defer srv.Close()
	dest := filepath.Join(t.TempDir(), "ok.bin")
	if err := httputil.DownloadToFile(context.Background(), srv.URL, dest); err != nil {
		t.Fatal(err)
	}
}

func TestDownloadToFileAtomic(t *testing.T) {
	payload := []byte("atomic-ok")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(payload)
	}))
	t.Cleanup(srv.Close)

	dest := filepath.Join(t.TempDir(), "out.bin")
	if err := httputil.DownloadToFileAtomic(context.Background(), srv.URL, dest); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(payload) {
		t.Fatalf("%q", got)
	}
	if _, err := os.Stat(dest + ".part"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("part left behind: %v", err)
	}
}

func bytesRepeat(b byte, n int) []byte {
	out := make([]byte, n)
	for i := range out {
		out[i] = b
	}
	return out
}

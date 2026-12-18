package httputil_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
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

func writeTempBlob(t *testing.T, payload []byte) (path, digest string) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "blob.bin")
	if err := os.WriteFile(path, payload, 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(payload)
	return path, hex.EncodeToString(sum[:])
}

func TestPutFileWithSHAOKAndEcho(t *testing.T) {
	payload := []byte("put-ok")
	path, digest := writeTempBlob(t, payload)
	var gotDigest string
	var gotLen int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		gotDigest = r.Header.Get(transfer.HeaderSHA256)
		body, _ := io.ReadAll(r.Body)
		gotLen = int64(len(body))
		w.Header().Set(transfer.HeaderSHA256, digest)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	err := httputil.PutFileWithSHA(context.Background(), srv.Client(), httputil.PutFileOptions{
		URL: srv.URL, Path: path, Digest: digest, Size: int64(len(payload)),
	})
	if err != nil {
		t.Fatal(err)
	}
	if gotDigest != digest || gotLen != int64(len(payload)) {
		t.Fatalf("digest=%s len=%d", gotDigest, gotLen)
	}
}

func TestPutFileWithSHASkipEchoSHA(t *testing.T) {
	payload := []byte("skip-echo")
	path, digest := writeTempBlob(t, payload)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set(transfer.HeaderSHA256, strings.Repeat("0", 64))
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	err := httputil.PutFileWithSHA(context.Background(), srv.Client(), httputil.PutFileOptions{
		URL: srv.URL, Path: path, Digest: digest, Size: int64(len(payload)),
		SkipEchoSHA: true,
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestPutFileWithSHAEchoMismatch(t *testing.T) {
	payload := []byte("echo-bad")
	path, digest := writeTempBlob(t, payload)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set(transfer.HeaderSHA256, strings.Repeat("ab", 32))
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	err := httputil.PutFileWithSHA(context.Background(), srv.Client(), httputil.PutFileOptions{
		URL: srv.URL, Path: path, Digest: digest, Size: int64(len(payload)),
	})
	var te *transfer.Error
	if !errors.As(err, &te) || te.Kind != transfer.KindChecksumMismatch {
		t.Fatalf("err=%v", err)
	}
}

func TestPutFileWithSHAOnNotFound(t *testing.T) {
	payload := []byte("nf")
	path, digest := writeTempBlob(t, payload)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("missing"))
	}))
	t.Cleanup(srv.Close)

	err := httputil.PutFileWithSHA(context.Background(), srv.Client(), httputil.PutFileOptions{
		URL: srv.URL, Path: path, Digest: digest, Size: int64(len(payload)),
		OnNotFound: httputil.ProbeNotFound,
	})
	if err == nil || !strings.Contains(err.Error(), "FENPOD_TRANSFER_PROBE") {
		t.Fatalf("err=%v", err)
	}
}

func TestPutFileWithSHAChecksumBodyFragsParity(t *testing.T) {
	payload := []byte("frags")
	path, digest := writeTempBlob(t, payload)

	cases := []struct {
		name      string
		frags     []string
		body      string
		wantKind  transfer.Kind
		wantRetry bool
	}{
		// Probe historical: sha256 only — "short" stays hard HTTP.
		{name: "probe-sha256", frags: []string{"sha256"}, body: "sha256 mismatch", wantKind: transfer.KindChecksumMismatch, wantRetry: true},
		{name: "probe-short-http", frags: []string{"sha256"}, body: "short write", wantKind: transfer.KindHTTP, wantRetry: false},
		{name: "probe-checksum-http", frags: []string{"sha256"}, body: "checksum failed", wantKind: transfer.KindHTTP, wantRetry: false},
		// VS historical: sha256 | short — not "checksum".
		{name: "vs-short", frags: []string{"sha256", "short"}, body: "short body", wantKind: transfer.KindChecksumMismatch, wantRetry: true},
		{name: "vs-checksum-http", frags: []string{"sha256", "short"}, body: "checksum failed", wantKind: transfer.KindHTTP, wantRetry: false},
		// Empty frags: never body-classify.
		{name: "empty-frags", frags: nil, body: "sha256 mismatch", wantKind: transfer.KindHTTP, wantRetry: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(tc.body))
			}))
			t.Cleanup(srv.Close)

			err := httputil.PutFileWithSHA(context.Background(), srv.Client(), httputil.PutFileOptions{
				URL: srv.URL, Path: path, Digest: digest, Size: int64(len(payload)),
				ChecksumBodyFrags: tc.frags,
			})
			var te *transfer.Error
			if !errors.As(err, &te) || te.Kind != tc.wantKind {
				t.Fatalf("err=%v wantKind=%s", err, tc.wantKind)
			}
			if transfer.IsTransient(err) != tc.wantRetry {
				t.Fatalf("transient=%v want=%v err=%v", transfer.IsTransient(err), tc.wantRetry, err)
			}
		})
	}
}

func TestPutFileWithSHARetryTransientThenOK(t *testing.T) {
	transfer.TestingZeroBackoff(t)
	payload := []byte("retry-ok")
	path, digest := writeTempBlob(t, payload)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n := hits.Add(1)
		if n == 1 {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte("sha256 mismatch"))
			return
		}
		w.Header().Set(transfer.HeaderSHA256, digest)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	attempts, err := httputil.PutFileWithSHARetry(context.Background(), srv.Client(), httputil.PutFileOptions{
		URL: srv.URL, Path: path, Digest: digest, Size: int64(len(payload)),
		ChecksumBodyFrags: []string{"sha256"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if attempts != 2 || hits.Load() != 2 {
		t.Fatalf("attempts=%d hits=%d", attempts, hits.Load())
	}
}

func TestPutFileWithSHARetryHTTPNoRetry(t *testing.T) {
	transfer.TestingZeroBackoff(t)
	payload := []byte("no-retry")
	path, digest := writeTempBlob(t, payload)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("short write")) // probe frags: sha256 only → HTTP, no retry
	}))
	t.Cleanup(srv.Close)

	attempts, err := httputil.PutFileWithSHARetry(context.Background(), srv.Client(), httputil.PutFileOptions{
		URL: srv.URL, Path: path, Digest: digest, Size: int64(len(payload)),
		ChecksumBodyFrags: []string{"sha256"},
	})
	var te *transfer.Error
	if !errors.As(err, &te) || te.Kind != transfer.KindHTTP {
		t.Fatalf("err=%v", err)
	}
	if attempts != 1 || hits.Load() != 1 {
		t.Fatalf("attempts=%d hits=%d", attempts, hits.Load())
	}
}

func TestPutFileWithSHAOpenFailure(t *testing.T) {
	err := httputil.PutFileWithSHA(context.Background(), http.DefaultClient, httputil.PutFileOptions{
		URL: "http://127.0.0.1:1/x", Path: filepath.Join(t.TempDir(), "missing.bin"),
		Digest: "abc", Size: 1,
	})
	var te *transfer.Error
	if !errors.As(err, &te) || te.Kind != transfer.KindOther {
		t.Fatalf("err=%v", err)
	}
}

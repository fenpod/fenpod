package httputil_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/httputil"
	"github.com/fenpod/fenpod/packages/fenpod-core/transfer"
)

// Failure modes seen in guest↔host transfers over QEMU SLIRP, plus common HTTP faults.
func TestDownloadRecoveryMatrix(t *testing.T) {
	transfer.TestingZeroBackoff(t)

	payload := bytesRepeat('R', 32*1024)
	digest := sha256Hex(payload)

	cases := []struct {
		name        string
		handler     func(hits *atomic.Int32) http.HandlerFunc
		wantOK      bool
		wantHits    int32 // 0 = any
		wantKind    transfer.Kind
		errContains string
	}{
		{
			name: "short_body_then_ok",
			handler: func(hits *atomic.Int32) http.HandlerFunc {
				return func(w http.ResponseWriter, _ *http.Request) {
					n := hits.Add(1)
					w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
					w.Header().Set(transfer.HeaderSHA256, digest)
					if n == 1 {
						_, _ = w.Write(payload[:512])
						return
					}
					_, _ = w.Write(payload)
				}
			},
			wantOK:   true,
			wantHits: 2,
		},
		{
			name: "checksum_wrong_then_ok",
			handler: func(hits *atomic.Int32) http.HandlerFunc {
				return func(w http.ResponseWriter, _ *http.Request) {
					n := hits.Add(1)
					w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
					if n == 1 {
						w.Header().Set(transfer.HeaderSHA256, strings.Repeat("0", 64))
					} else {
						w.Header().Set(transfer.HeaderSHA256, digest)
					}
					_, _ = w.Write(payload)
				}
			},
			wantOK:   true,
			wantHits: 2,
		},
		{
			name: "connection_reset_mid_body_then_ok",
			handler: func(hits *atomic.Int32) http.HandlerFunc {
				return func(w http.ResponseWriter, _ *http.Request) {
					n := hits.Add(1)
					if n == 1 {
						hj, ok := w.(http.Hijacker)
						if !ok {
							http.Error(w, "no hijack", 500)
							return
						}
						conn, bufrw, err := hj.Hijack()
						if err != nil {
							return
						}
						_, _ = bufrw.WriteString("HTTP/1.1 200 OK\r\nContent-Length: " + strconv.Itoa(len(payload)) + "\r\n\r\n")
						_, _ = bufrw.Write(payload[:256])
						_ = bufrw.Flush()
						_ = conn.Close() // EOF mid-body — classic SLIRP truncate
						return
					}
					w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
					w.Header().Set(transfer.HeaderSHA256, digest)
					_, _ = w.Write(payload)
				}
			},
			wantOK:   true,
			wantHits: 2,
		},
		{
			name: "always_short_body_exhausts",
			handler: func(hits *atomic.Int32) http.HandlerFunc {
				return func(w http.ResponseWriter, _ *http.Request) {
					hits.Add(1)
					w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
					w.Header().Set(transfer.HeaderSHA256, digest)
					_, _ = w.Write(payload[:100])
				}
			},
			wantOK:      false,
			wantHits:    int32(transfer.MaxAttempts),
			wantKind:    transfer.KindShortBody,
			errContains: "short_body",
		},
		{
			name: "always_checksum_mismatch_exhausts",
			handler: func(hits *atomic.Int32) http.HandlerFunc {
				return func(w http.ResponseWriter, _ *http.Request) {
					hits.Add(1)
					w.Header().Set(transfer.HeaderSHA256, strings.Repeat("ab", 32))
					_, _ = w.Write(payload)
				}
			},
			wantOK:      false,
			wantHits:    int32(transfer.MaxAttempts),
			wantKind:    transfer.KindChecksumMismatch,
			errContains: "checksum",
		},
		{
			name: "http_404_no_retry",
			handler: func(hits *atomic.Int32) http.HandlerFunc {
				return func(w http.ResponseWriter, _ *http.Request) {
					hits.Add(1)
					http.NotFound(w, nil)
				}
			},
			wantOK:      false,
			wantHits:    1,
			wantKind:    transfer.KindHTTP,
			errContains: "HTTP 404",
		},
		{
			name: "http_500_no_retry",
			handler: func(hits *atomic.Int32) http.HandlerFunc {
				return func(w http.ResponseWriter, _ *http.Request) {
					hits.Add(1)
					http.Error(w, "upstream", http.StatusInternalServerError)
				}
			},
			wantOK:      false,
			wantHits:    1,
			wantKind:    transfer.KindHTTP,
			errContains: "HTTP 500",
		},
		{
			name: "empty_body_with_positive_cl",
			handler: func(hits *atomic.Int32) http.HandlerFunc {
				return func(w http.ResponseWriter, _ *http.Request) {
					hits.Add(1)
					w.Header().Set("Content-Length", "100")
					w.WriteHeader(http.StatusOK)
				}
			},
			wantOK:      false,
			wantHits:    int32(transfer.MaxAttempts),
			errContains: "bytes=",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var hits atomic.Int32
			srv := httptest.NewServer(tc.handler(&hits))
			t.Cleanup(srv.Close)

			dest := filepath.Join(t.TempDir(), "out.bin")
			err := httputil.DownloadToFile(context.Background(), srv.URL, dest)
			if tc.wantOK {
				if err != nil {
					t.Fatalf("unexpected err: %v", err)
				}
				got, rerr := os.ReadFile(dest)
				if rerr != nil || string(got) != string(payload) {
					t.Fatalf("payload mismatch len=%d err=%v", len(got), rerr)
				}
			} else {
				if err == nil {
					t.Fatal("expected error")
				}
				if tc.errContains != "" && !strings.Contains(err.Error(), tc.errContains) {
					t.Fatalf("err=%v want contains %q", err, tc.errContains)
				}
				if tc.wantKind != "" {
					var te *transfer.Error
					if !errors.As(err, &te) {
						t.Fatalf("want transfer.Error got %T %v", err, err)
					}
					if te.Kind != tc.wantKind {
						t.Fatalf("kind=%s want %s", te.Kind, tc.wantKind)
					}
				}
			}
			if tc.wantHits != 0 && hits.Load() != tc.wantHits {
				t.Fatalf("hits=%d want %d", hits.Load(), tc.wantHits)
			}
		})
	}
}

func TestDownloadPreferMirrorFallsBackAfterTruncate(t *testing.T) {
	transfer.TestingZeroBackoff(t)
	payload := []byte("from-public")
	digest := sha256Hex(payload)

	var mirrorHits, publicHits atomic.Int32
	mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mirrorHits.Add(1)
		w.Header().Set("Content-Length", "100")
		_, _ = w.Write([]byte("short"))
	}))
	t.Cleanup(mirror.Close)
	public := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		publicHits.Add(1)
		w.Header().Set(transfer.HeaderSHA256, digest)
		_, _ = w.Write(payload)
	}))
	t.Cleanup(public.Close)

	dest := filepath.Join(t.TempDir(), "m.bin")
	if err := httputil.DownloadToFilePreferMirror(context.Background(), mirror.URL, public.URL, dest); err != nil {
		t.Fatal(err)
	}
	if mirrorHits.Load() < 1 || publicHits.Load() < 1 {
		t.Fatalf("mirror=%d public=%d", mirrorHits.Load(), publicHits.Load())
	}
	got, _ := os.ReadFile(dest)
	if string(got) != string(payload) {
		t.Fatalf("%q", got)
	}
}

func TestDownloadConnectionRefusedIsTransientExhausts(t *testing.T) {
	transfer.TestingZeroBackoff(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	dest := filepath.Join(t.TempDir(), "x.bin")
	err = httputil.DownloadToFile(context.Background(), "http://"+addr+"/x", dest)
	if err == nil {
		t.Fatal("expected error")
	}
	if !transfer.IsTransient(err) && !strings.Contains(strings.ToLower(err.Error()), "refused") {
		t.Fatalf("want refused/transient: %v", err)
	}
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

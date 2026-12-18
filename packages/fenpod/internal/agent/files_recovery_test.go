package agent

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-core/transfer"
)

func TestWriteFileRetryChecksumMismatchThenOK(t *testing.T) {
	transfer.TestingZeroBackoff(t)
	payload := []byte("agent-put-body")
	digest := transfer.HexSHA256(payload)
	var puts atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		case http.MethodPut:
			n := puts.Add(1)
			if r.Header.Get(transfer.HeaderSHA256) != digest {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte("sha256 mismatch"))
				return
			}
			if n == 1 {
				// Simulate torn write / wrong echo (host saw corrupt body).
				w.Header().Set(transfer.HeaderSHA256, strings.Repeat("0", 64))
				w.WriteHeader(http.StatusNoContent)
				return
			}
			w.Header().Set(transfer.HeaderSHA256, digest)
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(ts.Close)

	c := Client{BaseURL: ts.URL, Token: "tok"}
	if err := c.WriteFileRetry(`C:\ProgramData\fenpod\xfer.bin`, payload, time.Second, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	if puts.Load() < 2 {
		t.Fatalf("puts=%d", puts.Load())
	}
}

func TestReadFileChecksumMismatchThenOK(t *testing.T) {
	transfer.TestingZeroBackoff(t)
	payload := []byte("guest-file")
	digest := transfer.HexSHA256(payload)
	var gets atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		n := gets.Add(1)
		w.Header().Set("Content-Type", "application/octet-stream")
		if n == 1 {
			w.Header().Set(transfer.HeaderSHA256, strings.Repeat("f", 64))
			_, _ = w.Write(payload)
			return
		}
		w.Header().Set(transfer.HeaderSHA256, digest)
		_, _ = w.Write(payload)
	}))
	t.Cleanup(ts.Close)

	c := Client{BaseURL: ts.URL, Token: "tok"}
	body, err := c.ReadFile(`C:\ProgramData\fenpod\x.txt`)
	if err != nil || body != string(payload) {
		t.Fatalf("%q %v", body, err)
	}
	if gets.Load() != 2 {
		t.Fatalf("gets=%d", gets.Load())
	}
}

func TestReadFileChecksumMismatchExhausts(t *testing.T) {
	transfer.TestingZeroBackoff(t)
	payload := []byte("corrupt")
	var gets atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gets.Add(1)
		w.Header().Set(transfer.HeaderSHA256, strings.Repeat("a", 64))
		_, _ = w.Write(payload)
	}))
	t.Cleanup(ts.Close)

	c := Client{BaseURL: ts.URL, Token: "tok"}
	_, err := c.ReadFile(`C:\ProgramData\fenpod\x.txt`)
	if err == nil {
		t.Fatal("expected error")
	}
	var te *transfer.Error
	if !errors.As(err, &te) || te.Kind != transfer.KindChecksumMismatch {
		t.Fatalf("%v", err)
	}
	if gets.Load() != int32(transfer.MaxAttempts) {
		t.Fatalf("gets=%d", gets.Load())
	}
}

func TestWriteFileRetryEOFClassErrorThenOK(t *testing.T) {
	transfer.TestingZeroBackoff(t)
	payload := []byte("eof-recover")
	digest := transfer.HexSHA256(payload)
	var puts atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		case http.MethodPut:
			n := puts.Add(1)
			if n == 1 {
				hj, ok := w.(http.Hijacker)
				if !ok {
					http.Error(w, "no hijack", 500)
					return
				}
				conn, _, err := hj.Hijack()
				if err == nil {
					_ = conn.Close()
				}
				return
			}
			if r.Header.Get(transfer.HeaderSHA256) != digest {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.Header().Set(transfer.HeaderSHA256, digest)
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(ts.Close)

	c := Client{BaseURL: ts.URL, Token: "tok"}
	if err := c.WriteFileRetry(`C:\ProgramData\fenpod\eof.bin`, payload, time.Second, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	if puts.Load() < 2 {
		t.Fatalf("puts=%d", puts.Load())
	}
}

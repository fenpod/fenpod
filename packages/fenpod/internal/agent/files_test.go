package agent

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-core/transfer"
)

func TestGuestFileURLPathKeepsSlashes(t *testing.T) {
	got := guestFileURLPath(`C:\ProgramData\fenpod\logs\install-catalog-plan.log`)
	if !strings.HasPrefix(got, "/v1/files/C:") {
		t.Fatalf("%s", got)
	}
	if !strings.Contains(got, "/ProgramData/fenpod/logs/") {
		t.Fatalf("%s", got)
	}
}

func TestWriteFileWithTimeoutBodyFragParity(t *testing.T) {
	payload := []byte("host-put")
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("short write")) // host frags are sha256|checksum only
	}))
	t.Cleanup(ts.Close)

	c := Client{BaseURL: ts.URL, Token: "tok"}
	err := c.WriteFileWithTimeout(`C:\ProgramData\fenpod\x.bin`, payload, time.Second)
	var te *transfer.Error
	if err == nil || !errors.As(err, &te) || te.Kind != transfer.KindHTTP {
		t.Fatalf("err=%v", err)
	}
}

func TestReadWriteFile(t *testing.T) {
	payload := []byte("hello-guest")
	digest := transfer.HexSHA256(payload)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if !strings.Contains(r.URL.Path, "/v1/files/") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		switch r.Method {
		case http.MethodPut:
			if r.Header.Get(transfer.HeaderSHA256) != digest {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte("sha256 mismatch"))
				return
			}
			w.Header().Set(transfer.HeaderSHA256, digest)
			w.WriteHeader(http.StatusNoContent)
		case http.MethodGet:
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set(transfer.HeaderSHA256, digest)
			_, _ = w.Write(payload)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	t.Cleanup(ts.Close)
	c := Client{BaseURL: ts.URL, Token: "tok"}
	if err := c.WriteFile(`C:\ProgramData\fenpod\x.txt`, payload); err != nil {
		t.Fatal(err)
	}
	body, err := c.ReadFile(`C:\ProgramData\fenpod\x.txt`)
	if err != nil || body != string(payload) {
		t.Fatalf("%q %v", body, err)
	}
	if !c.GuestPathExists(`C:\ProgramData\fenpod\x.txt`) {
		t.Fatal("exists")
	}
	_ = time.Second
}

func TestDeleteFile(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(ts.Close)
	c := Client{BaseURL: ts.URL, Token: "tok"}
	if err := c.DeleteFile(`C:\ProgramData\fenpod\catalog-staging\vc_redist.x64.exe`); err != nil {
		t.Fatal(err)
	}
}

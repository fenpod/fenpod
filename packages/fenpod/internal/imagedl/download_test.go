package imagedl

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func TestDownloadResumableFresh(t *testing.T) {
	body := []byte("hello-iso-content")
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
	}))
	t.Cleanup(ts.Close)
	dest := filepath.Join(t.TempDir(), "a.iso")
	res, err := DownloadResumable(ts.URL, dest, nil)
	if err != nil || !res.OK {
		t.Fatalf("%+v %v", res, err)
	}
	got, err := os.ReadFile(dest)
	if err != nil || string(got) != string(body) {
		t.Fatalf("%q %v", got, err)
	}
}

func TestDownloadResumableRange(t *testing.T) {
	full := []byte("ABCDEFGHIJ")
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rng := r.Header.Get("Range")
		if rng == "" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(full)
			return
		}
		// bytes=4-
		w.Header().Set("Content-Range", "bytes 4-9/"+strconv.Itoa(len(full)))
		w.WriteHeader(http.StatusPartialContent)
		_, _ = io.WriteString(w, string(full[4:]))
	}))
	t.Cleanup(ts.Close)
	dest := filepath.Join(t.TempDir(), "b.iso")
	part := dest + ".part"
	if err := os.WriteFile(part, full[:4], 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := DownloadResumable(ts.URL, dest, map[string]string{"User-Agent": "fenpod-test"})
	if err != nil || !res.OK || !res.Resumed {
		t.Fatalf("%+v %v", res, err)
	}
	got, err := os.ReadFile(dest)
	if err != nil || string(got) != string(full) {
		t.Fatalf("%q %v", got, err)
	}
}

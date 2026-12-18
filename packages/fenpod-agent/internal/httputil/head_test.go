package httputil_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/httputil"
	"github.com/fenpod/fenpod/packages/fenpod-core/transfer"
)

func TestHeadObjectOK(t *testing.T) {
	digest := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodHead {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Length", "42")
		w.Header().Set(transfer.HeaderSHA256, digest)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	size, sha, ok := httputil.HeadObject(context.Background(), srv.Client(), srv.URL)
	if !ok || size != 42 || sha != digest {
		t.Fatalf("size=%d sha=%q ok=%v", size, sha, ok)
	}
}

func TestHeadObjectNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)

	_, _, ok := httputil.HeadObject(context.Background(), srv.Client(), srv.URL)
	if ok {
		t.Fatal("expected !ok")
	}
}

func TestHeadObjectBadContentLength(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "nope")
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	_, _, ok := httputil.HeadObject(context.Background(), srv.Client(), srv.URL)
	if ok {
		t.Fatal("expected !ok")
	}
}

func TestEscapeMirrorRel(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"a/b", "a/b"},
		{`a\b`, "a/b"},
		{"a b/c", "a%20b/c"},
		{"x%y/z", "x%25y/z"},
	}
	for _, tc := range cases {
		if got := httputil.EscapeMirrorRel(tc.in); got != tc.want {
			t.Fatalf("EscapeMirrorRel(%q)=%q want %q", tc.in, got, tc.want)
		}
	}
}

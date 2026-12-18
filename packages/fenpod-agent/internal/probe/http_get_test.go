package probe

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestHTTPGetHeadersAndExpectedStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-Key") != "dev" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte("Missing API key!"))
			return
		}
		_, _ = w.Write([]byte(`[{"code":"001"}]`))
	}))
	defer srv.Close()

	if ok, detail := evalHTTPGetWait(httpGetCheck{URL: srv.URL, Status: 401, BodyContains: "Missing API key"}); !ok {
		t.Fatalf("401 check: %s", detail)
	}
	if ok, detail := evalHTTPGetWait(httpGetCheck{URL: srv.URL, Headers: map[string]string{"X-API-Key": "dev"}, BodyContains: "001"}); !ok {
		t.Fatalf("keyed check: %s", detail)
	}
	if ok, _ := evalHTTPGetWait(httpGetCheck{URL: srv.URL}); ok {
		t.Fatal("missing key must not satisfy the default 200 expectation")
	}
}

func TestHTTPGetWaitsForColdStart(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&calls, 1) < 2 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	ok, detail := evalHTTPGetWait(httpGetCheck{URL: srv.URL, Wait: 10 * time.Second})
	if !ok || !strings.Contains(detail, "attempt 2") {
		t.Fatalf("expected success on the second attempt, got ok=%v detail=%q", ok, detail)
	}
	// Without a wait budget the first (failing) answer is final.
	atomic.StoreInt32(&calls, 0)
	if ok, _ := evalHTTPGetWait(httpGetCheck{URL: srv.URL}); ok {
		t.Fatal("single attempt must report the cold-start failure")
	}
}

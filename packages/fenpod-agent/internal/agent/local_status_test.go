package agent_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/agent"
)

func TestLocalStatusLoopbackOnly(t *testing.T) {
	ts, _, _ := testServer(t)
	defer ts.Close()
	handler := ts.Config.Handler

	local := httptest.NewRequest(http.MethodGet, "/local/status", nil)
	local.RemoteAddr = "127.0.0.1:50000"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, local)
	if rec.Code != http.StatusOK {
		t.Fatalf("loopback status = %d: %s", rec.Code, rec.Body.String())
	}
	var st agent.LocalStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if st.Name == "" || st.Version == "" {
		t.Fatalf("status missing identity: %+v", st)
	}

	// The host reaches the guest through NAT: its requests come from the gateway.
	for _, remote := range []string{"10.0.2.2:40000", "192.168.1.20:1234"} {
		req := httptest.NewRequest(http.MethodGet, "/local/status", nil)
		req.RemoteAddr = remote
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("remote %s got %d, want 403", remote, rec.Code)
		}
	}

	post := httptest.NewRequest(http.MethodPost, "/local/status", nil)
	post.RemoteAddr = "127.0.0.1:50000"
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, post)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST got %d", rec.Code)
	}
}

func TestLocalPageLoopbackOnly(t *testing.T) {
	ts, _, _ := testServer(t)
	defer ts.Close()
	handler := ts.Config.Handler

	get := func(path, remote string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.RemoteAddr = remote
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	page := get("/local/", "127.0.0.1:50000")
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "/local/status") {
		t.Fatalf("local page = %d", page.Code)
	}
	if got := get("/local/", "10.0.2.2:40000").Code; got != http.StatusForbidden {
		t.Fatalf("remote page got %d, want 403", got)
	}
	if got := get("/local/other", "127.0.0.1:50000").Code; got != http.StatusNotFound {
		t.Fatalf("unknown local path got %d, want 404", got)
	}
}

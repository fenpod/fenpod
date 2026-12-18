package agent

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-core/protocol"
)

func TestCheckGuestProtocolsOK(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/info" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"version":   "0.1.1",
			"ready":     true,
			"protocols": protocol.Current().Map(),
		})
	}))
	defer srv.Close()
	c := Client{BaseURL: srv.URL, Token: "t"}
	if err := c.CheckGuestProtocols(2 * time.Second); err != nil {
		t.Fatal(err)
	}
}

func TestCheckGuestProtocolsLegacyOK(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"version": "0.1.0",
			"ready":   true,
		})
	}))
	defer srv.Close()
	c := Client{BaseURL: srv.URL, Token: "t"}
	if err := c.CheckGuestProtocols(2 * time.Second); err != nil {
		t.Fatal(err)
	}
}

func TestCheckGuestProtocolsTooOld(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"version": "0.0.1",
			"ready":   true,
		})
	}))
	defer srv.Close()
	c := Client{BaseURL: srv.URL, Token: "t"}
	err := c.CheckGuestProtocols(2 * time.Second)
	if err == nil || !strings.Contains(err.Error(), "below minimum") {
		t.Fatalf("err=%v", err)
	}
}

package apply

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod-core/protocol"
	"github.com/fenpod/fenpod/packages/fenpod/internal/agent"
	"github.com/fenpod/fenpod/packages/fenpod/internal/catalog"
)

func TestMain(m *testing.M) {
	// Most apply unit tests mock task endpoints only. Protocol gate is covered
	// explicitly below and in soft_failure tests that restore the real checker.
	verifyGuestProtocols = func(*agent.Client) error { return nil }
	// The file server the apply step starts must not collide with a Fenpod run
	// that is using the default port on this machine: take a free one.
	if os.Getenv("FENPOD_ARTIFACT_HTTP_PORT") == "" {
		if l, err := net.Listen("tcp", "127.0.0.1:0"); err == nil {
			port := l.Addr().(*net.TCPAddr).Port
			_ = l.Close()
			_ = os.Setenv("FENPOD_ARTIFACT_HTTP_PORT", strconv.Itoa(port))
		}
	}
	os.Exit(m.Run())
}

func TestVerifyGuestProtocolsRejectsOldAgent(t *testing.T) {
	prev := verifyGuestProtocols
	verifyGuestProtocols = defaultVerifyGuestProtocols
	t.Cleanup(func() { verifyGuestProtocols = prev })

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/info" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"version":   "0.0.1",
				"ready":     true,
				"protocols": protocol.Current().Map(),
			})
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(ts.Close)

	c := agent.Client{BaseURL: ts.URL, Token: "tok"}
	res := GuestScriptInstalls(GuestScriptInstallOptions{
		Client: &c,
		Packages: []catalog.ResolvedPackage{{
			PackageID: "x", Provider: "agent_task",
			Install: map[string]any{"task": "fenpod.repo-sync", "payload": map[string]any{}},
		}},
	})
	if res.OK || res.Status != "protocol_error" {
		t.Fatalf("%+v", res)
	}
	if !strings.Contains(res.Message, "below minimum") {
		t.Fatalf("message=%s", res.Message)
	}
}

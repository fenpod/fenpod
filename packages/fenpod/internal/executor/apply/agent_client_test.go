package apply

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod/internal/agent"
)

func TestResolveApplyAgentClientRequiresVMDir(t *testing.T) {
	client, fail := resolveApplyAgentClient(nil, "")
	if client != nil || fail == nil || fail.Status != "agent_error" {
		t.Fatalf("client=%v fail=%+v", client, fail)
	}
	if !strings.Contains(strings.Join(fail.Errors, " "), "pass --vm-dir") {
		t.Fatalf("%v", fail.Errors)
	}
}

func TestResolveApplyAgentClientProtocolGate(t *testing.T) {
	prev := verifyGuestProtocols
	t.Cleanup(func() { verifyGuestProtocols = prev })
	verifyGuestProtocols = defaultVerifyGuestProtocols

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/v1/info") {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"version": "0.0.1", "ready": true,
				"protocols": map[string]any{"guest_control": "0.0.0"},
			})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(ts.Close)

	c := agent.Client{BaseURL: ts.URL, Token: "tok"}
	_, fail := resolveApplyAgentClient(&c, "")
	if fail == nil || fail.Status != "protocol_error" {
		t.Fatalf("fail=%+v", fail)
	}
}

func TestResolveApplyAgentClientOK(t *testing.T) {
	prev := verifyGuestProtocols
	verifyGuestProtocols = func(*agent.Client) error { return nil }
	t.Cleanup(func() { verifyGuestProtocols = prev })

	c := agent.Client{BaseURL: "http://example.invalid", Token: "tok"}
	got, fail := resolveApplyAgentClient(&c, "")
	if fail != nil || got != &c {
		t.Fatalf("got=%v fail=%+v", got, fail)
	}
}

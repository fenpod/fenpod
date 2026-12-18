package ext_test

import (
	"net/http"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod/internal/ext"
)

func TestCommunityDefaults(t *testing.T) {
	if p := ext.GetProvisioningPolicy(); p == nil || p.FailClosed() || p.Name() != "community-warn" {
		t.Fatalf("provisioning policy: %+v", p)
	}
	if h := ext.GetInstallHandoff(); h == nil || h.Name() != "community-minimal" {
		t.Fatalf("handoff: %+v", h)
	}
	if s := ext.GetScratchResume(); s == nil || s.Name() != "community-basic" || s.RichResume() {
		t.Fatalf("scratch: %+v", s)
	}
}

func TestRegisterHostCLI(t *testing.T) {
	called := false
	ext.RegisterHostCLI("test-ext-verb", func(args []string) error {
		called = true
		return nil
	})
	h, ok := ext.LookupHostCLI("test-ext-verb")
	if !ok || h == nil {
		t.Fatal("expected handler")
	}
	if err := h(nil); err != nil || !called {
		t.Fatalf("handler err=%v called=%v", err, called)
	}
}

func TestArtifactRoutes(t *testing.T) {
	var hit bool
	ext.RegisterArtifactRoutes(func(mux *http.ServeMux, host any) {
		hit = true
		_ = mux
		_ = host
	})
	ext.ApplyArtifactRoutes(http.NewServeMux(), nil)
	if !hit {
		t.Fatal("registrar not called")
	}
}

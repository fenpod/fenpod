package qemu

import (
	"strings"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
)

func TestUserNetdevIncludesValidatorAgentAndRDP(t *testing.T) {
	nd := UserNetdevWithForwards(project.StandardNATRules(), "net0")
	for _, want := range []string{
		"hostfwd=tcp::34228-:34228",
		"hostfwd=tcp::18080-:8080",
		"hostfwd=tcp::3389-:3389",
		"id=net0",
	} {
		if !strings.Contains(nd, want) {
			t.Fatalf("missing %s in %s", want, nd)
		}
	}
}

package manual

import (
	"strings"
	"testing"
)

func TestText(t *testing.T) {
	s := Text()
	for _, want := range []string{"setup-host", "create-vm", "Eval Center", "diagnose"} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %q in %s", want, s)
		}
	}
	if len(Commands()) < 5 {
		t.Fatal("commands")
	}
}

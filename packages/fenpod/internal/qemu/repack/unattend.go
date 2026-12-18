package repack

import (
	"fmt"
	"strings"
)

// ValidateAutounattendXML performs a lightweight qemu_install structural check.
// Full ADK XSD validation remains out of scope (same as Python without bundled schema).
func ValidateAutounattendXML(text, source string) error {
	lower := strings.ToLower(text)
	if !strings.Contains(lower, "<unattend") || !strings.Contains(lower, "</unattend>") {
		return fmt.Errorf("%s: missing <unattend> document root", source)
	}
	if strings.Contains(text, "@@FENPOD_") {
		return fmt.Errorf("%s: unresolved @@FENPOD_*@@ tokens — render Autounattend before repack", source)
	}
	if len(strings.TrimSpace(text)) < 32 {
		return fmt.Errorf("%s: Autounattend too short", source)
	}
	return nil
}

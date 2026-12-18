package unattend

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod/internal/paths"
)

const nt6UnattendedName = "win_nt6_unattended.xml"

// TemplateCandidates returns ordered search paths for win_nt6_unattended.xml.
func TemplateCandidates() []string {
	var out []string
	if raw := strings.TrimSpace(os.Getenv("FENPOD_UNATTEND_TEMPLATE")); raw != "" {
		if abs, err := filepath.Abs(raw); err == nil {
			out = append(out, abs)
		} else {
			out = append(out, raw)
		}
	}
	if root, err := paths.ResolveHarnessRoot(""); err == nil {
		vm := filepath.Join(root, paths.WindowsVMRelpath())
		for _, p := range []string{
			filepath.Join(vm, "templates", nt6UnattendedName),
			filepath.Join(vm, "UnattendedTemplates", nt6UnattendedName),
		} {
			abs, _ := filepath.Abs(p)
			dup := false
			for _, e := range out {
				if e == abs {
					dup = true
					break
				}
			}
			if !dup {
				out = append(out, abs)
			}
		}
	}
	return out
}

// ResolveTemplate returns the first existing template path.
func ResolveTemplate() (string, error) {
	cands := TemplateCandidates()
	for _, p := range cands {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, nil
		}
	}
	return "", fmtTemplateMissing(cands)
}

func FormatSearchHint() string {
	cands := TemplateCandidates()
	if len(cands) > 0 {
		return strings.Join(cands, ", ")
	}
	return "set FENPOD_UNATTEND_TEMPLATE=/path/to/win_nt6_unattended.xml " +
		"or restore windows-vm/templates/win_nt6_unattended.xml in the harness checkout"
}

func fmtTemplateMissing(cands []string) error {
	hint := FormatSearchHint()
	if len(cands) > 0 {
		hint = strings.Join(cands, ", ")
	}
	return &TemplateNotFoundError{Hint: hint}
}

// TemplateNotFoundError is returned when no bundled/env template exists.
type TemplateNotFoundError struct{ Hint string }

func (e *TemplateNotFoundError) Error() string {
	return "win_nt6_unattended.xml not found (tried: " + e.Hint + ")"
}

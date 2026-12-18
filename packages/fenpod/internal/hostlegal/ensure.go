package hostlegal

import (
	"fmt"
	"os"
	"strings"
)

// EnsureOpts controls non-interactive acceptance recording.
type EnsureOpts struct {
	Yes              bool
	AcceptLicenseIDs []string
	Path             string // acceptances.json override (tests)
}

// EnsureAcceptance records missing document acceptances or errors if required and unmet.
// Interactive prompts are not implemented in Go; use --yes, --accept-license, or FENPOD_ACCEPT_LICENSES.
func EnsureAcceptance(toolID string, legal *Block, manifestSHA256 string, opts EnsureOpts) error {
	if !AcceptanceRequired(legal) || legal == nil || len(legal.Documents) == 0 {
		return nil
	}
	missing := MissingDocumentIDs(legal.Documents, toolID, manifestSHA256, opts.Path)
	if len(missing) == 0 {
		return nil
	}

	ids := opts.AcceptLicenseIDs
	if len(ids) == 0 {
		if envIDs := strings.TrimSpace(os.Getenv("FENPOD_ACCEPT_LICENSES")); envIDs != "" {
			for _, part := range strings.Split(envIDs, ",") {
				part = strings.TrimSpace(part)
				if part != "" {
					ids = append(ids, part)
				}
			}
		}
	}
	if len(ids) > 0 {
		allowed := map[string]bool{}
		for _, d := range legal.Documents {
			allowed[d.ID] = true
		}
		for _, lid := range ids {
			if !allowed[lid] {
				return fmt.Errorf("unknown license id %q for %s", lid, toolID)
			}
		}
		still := make([]string, 0)
		for _, m := range missing {
			found := false
			for _, lid := range ids {
				if lid == m {
					found = true
					break
				}
			}
			if !found {
				still = append(still, m)
			}
		}
		if len(still) > 0 {
			return fmt.Errorf("missing acceptance for document(s): %s (pass --accept-license for each)", strings.Join(still, ", "))
		}
		_, err := RecordAcceptances(ids, toolID, manifestSHA256, "cli_flag", opts.Path)
		return err
	}

	if opts.Yes {
		_, err := RecordAcceptances(missing, toolID, manifestSHA256, "cli_flag", opts.Path)
		return err
	}

	return fmt.Errorf(
		"license acceptance required for %s: %s. Re-run with --yes, --accept-license, or FENPOD_ACCEPT_LICENSES",
		toolID, strings.Join(missing, ", "),
	)
}

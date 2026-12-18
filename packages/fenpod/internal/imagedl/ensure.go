package imagedl

import (
	"fmt"
	"os"
	"strings"
)

// EnsureISOOptions controls EnsureISODownloaded.
type EnsureISOOptions struct {
	ImageID      string
	ManifestPath string
	Force        bool
	SkipVerify   bool
}

// EnsureISOResult is the outcome of ensuring a local install ISO.
type EnsureISOResult struct {
	OK             bool   `json:"ok"`
	Implementation string `json:"implementation"`
	Path           string `json:"path"`
	Skipped        bool   `json:"skipped,omitempty"`
	Strategy       string `json:"strategy,omitempty"`
	Message        string `json:"message,omitempty"`
}

// EnsureISODownloaded prepares and downloads imageID when not already local.
func EnsureISODownloaded(opts EnsureISOOptions) (EnsureISOResult, error) {
	plan, err := PrepareDownload(opts.ImageID, opts.ManifestPath)
	if err != nil {
		return EnsureISOResult{}, err
	}
	out := EnsureISOResult{OK: true, Implementation: "go", Strategy: plan.Strategy, Message: plan.Message}
	if plan.LocalPath != "" && !opts.Force {
		if plan.ExpectedSHA256 != "" && !opts.SkipVerify {
			if err := VerifySHA256(plan.LocalPath, plan.ExpectedSHA256); err != nil {
				return EnsureISOResult{}, err
			}
		}
		out.Path = plan.LocalPath
		out.Skipped = true
		out.Message = "already local"
		return out, nil
	}
	if plan.URL == "" || plan.Dest == "" {
		return EnsureISOResult{}, fmt.Errorf("cannot download %q: unresolved url/dest", opts.ImageID)
	}
	if st, err := os.Stat(plan.Dest); err == nil && !st.IsDir() && !opts.Force {
		if plan.ExpectedSHA256 != "" && !opts.SkipVerify {
			if err := VerifySHA256(plan.Dest, plan.ExpectedSHA256); err == nil {
				out.Path = plan.Dest
				out.Skipped = true
				out.Message = "already at dest"
				return out, nil
			}
		} else if plan.ExpectedSHA256 == "" {
			out.Path = plan.Dest
			out.Skipped = true
			out.Message = "already at dest"
			return out, nil
		}
	}
	res, err := DownloadResumable(plan.URL, plan.Dest, plan.Headers)
	if err != nil {
		return EnsureISOResult{}, err
	}
	if strings.HasSuffix(res.Path, ".part") {
		return EnsureISOResult{}, fmt.Errorf("incomplete download: %s", res.Message)
	}
	if plan.ExpectedSHA256 != "" && !opts.SkipVerify {
		if err := VerifySHA256(res.Path, plan.ExpectedSHA256); err != nil {
			return EnsureISOResult{}, err
		}
	}
	out.Path = res.Path
	out.Message = res.Message
	return out, nil
}

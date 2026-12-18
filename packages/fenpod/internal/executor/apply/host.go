package apply

import (
	"fmt"
	"runtime"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod/internal/catalog"
	"github.com/fenpod/fenpod/packages/fenpod/internal/imagedl"
)

// HostConvergeOptions drives host-side apply-state (ISO plan + catalog staging).
type HostConvergeOptions struct {
	Doc           map[string]any
	Catalog       map[string]any
	Repo          string
	DryRun        bool
	SkipISO       bool
	ForceDownload bool
}

// HostConvergeResult mirrors Python ApplyConvergenceResult host fields.
type HostConvergeResult struct {
	OK             bool             `json:"ok"`
	Status         string           `json:"status"`
	Message        string           `json:"message"`
	HostSteps      []map[string]any `json:"host_steps"`
	PendingGuest   []map[string]any `json:"pending_guest"`
	Errors         []string         `json:"errors,omitempty"`
	Implementation string           `json:"implementation"`
}

var guestOnlyProviders = map[string]bool{
	"winget": true, "choco_bootstrap": true, "choco": true,
	"scoop_bootstrap": true, "scoop": true, "guest_script": true, "guest_url_catalog": true,
}

// HostConverge plans/downloads Windows ISO + host-stages exe/msi/zip from state.
func HostConverge(opts HostConvergeOptions) HostConvergeResult {
	res := HostConvergeResult{Implementation: "go", HostSteps: []map[string]any{}, PendingGuest: []map[string]any{}}
	if opts.Doc == nil || opts.Catalog == nil {
		return HostConvergeResult{OK: false, Status: "bad_args", Message: "state document and catalog required", Implementation: "go"}
	}
	platform := catalog.HostPlatformFromRaw(runtime.GOOS, runtime.GOARCH)
	resolution := catalog.ResolveStateCatalog(opts.Doc, opts.Catalog, platform)
	var errors []string

	if wi, ok := resolution["windows_image"].(map[string]any); ok {
		if errMsg, has := wi["error"]; has {
			errors = append(errors, fmt.Sprintf("windows image: %v", errMsg))
		} else if mid := strings.TrimSpace(fmt.Sprint(wi["image_manifest_id"])); mid != "" && mid != "<nil>" {
			step := map[string]any{
				"kind": "download_windows_iso", "alias": wi["alias"], "image_manifest_id": mid,
			}
			if opts.DryRun || opts.SkipISO {
				step["status"] = "planned"
				step["detail"] = "fenpod image download " + mid
				res.HostSteps = append(res.HostSteps, step)
			} else {
				ensured, err := imagedl.EnsureISODownloaded(imagedl.EnsureISOOptions{
					ImageID: mid, Force: opts.ForceDownload,
				})
				if err != nil {
					step["status"] = "error"
					step["error"] = err.Error()
					res.HostSteps = append(res.HostSteps, step)
					errors = append(errors, err.Error())
				} else {
					step["status"] = "ok"
					step["path"] = ensured.Path
					if ensured.Skipped {
						step["skipped"] = true
					}
					step["detail"] = ensured.Message
					res.HostSteps = append(res.HostSteps, step)
				}
			}
		}
	}

	specs := catalog.CollectInstallSpecStrings(opts.Doc)
	if len(specs) == 0 {
		return finalizeHost(res, errors)
	}
	pkgs, err := catalog.ResolveInstallSpecs(opts.Catalog, specs, platform)
	if err != nil {
		errors = append(errors, err.Error())
		return finalizeHost(res, errors)
	}

	var downloadSpecs []string
	for _, pkg := range pkgs {
		row := map[string]any{
			"spec": pkg.Spec.Raw, "package_id": pkg.PackageID,
			"provider": pkg.Provider, "version": pkg.Version,
		}
		if guestOnlyProviders[pkg.Provider] {
			row["status"] = "pending_guest"
			if packages, ok := resolution["packages"].([]any); ok {
				for _, p := range packages {
					if m, ok := p.(map[string]any); ok && fmt.Sprint(m["package_id"]) == pkg.PackageID {
						row["guest_action"] = m["guest_action"]
						break
					}
				}
			}
			res.PendingGuest = append(res.PendingGuest, row)
			continue
		}
		if pkg.Provider == "exe" || pkg.Provider == "msi" || pkg.Provider == "zip" {
			if opts.DryRun {
				urls := []string{}
				if u := strings.TrimSpace(fmt.Sprint(pkg.Install["url"])); u != "" && u != "<nil>" {
					urls = append(urls, u)
				}
				row["status"] = "planned"
				row["url"] = urls
				res.HostSteps = append(res.HostSteps, row)
				continue
			}
			downloadSpecs = append(downloadSpecs, pkg.Spec.Raw)
			continue
		}
		row["status"] = "pending_guest"
		row["detail"] = fmt.Sprintf("unsupported provider %q", pkg.Provider)
		res.PendingGuest = append(res.PendingGuest, row)
	}

	if len(downloadSpecs) > 0 && !opts.DryRun {
		out, err := catalog.DownloadArtifacts(catalog.DownloadOptions{
			Repo: opts.Repo, Specs: downloadSpecs, Catalog: opts.Catalog,
			Force: opts.ForceDownload, Platform: platform,
		})
		if rows, ok := out["results"].([]catalog.ArtifactDownloadRow); ok {
			for _, r := range rows {
				row := map[string]any{
					"spec": r.Spec, "package_id": r.PackageID,
					"provider": r.Provider, "version": r.Version,
				}
				if r.Error != "" {
					row["status"] = "error"
					row["error"] = r.Error
					errors = append(errors, r.Error)
				} else {
					row["status"] = "ok"
					row["path"] = r.Path
					if r.CacheHit {
						row["cache_hit"] = true
					}
				}
				res.HostSteps = append(res.HostSteps, row)
			}
		}
		if man, ok := out["manifest"].(string); ok && man != "" {
			res.HostSteps = append(res.HostSteps, map[string]any{
				"kind": "write_staging_manifest", "status": "ok", "path": man,
			})
		}
		if err != nil {
			errors = append(errors, err.Error())
		}
	}

	return finalizeHost(res, errors)
}

func finalizeHost(res HostConvergeResult, errors []string) HostConvergeResult {
	res.Errors = errors
	if len(errors) > 0 {
		res.OK = false
		res.Status = "host_partial_failure"
		res.Message = fmt.Sprintf("%d host step(s) failed", len(errors))
		return res
	}
	if len(res.PendingGuest) > 0 && len(res.HostSteps) == 0 {
		res.OK = false
		res.Status = "guest_only"
		res.Message = "State has guest-only install steps; use --guest after host apply (winget/choco/exe/msi)."
		return res
	}
	if len(res.PendingGuest) > 0 {
		res.OK = true
		res.Status = "host_ok_guest_pending"
		res.Message = "Host steps complete; guest install steps remain (re-run with --guest)."
		return res
	}
	if len(res.HostSteps) == 0 {
		res.OK = true
		res.Status = "noop"
		res.Message = "No catalog host actions in state (add windows.install.image or install: specs)."
		return res
	}
	res.OK = true
	res.Status = "host_ok"
	res.Message = "Host steps complete."
	return res
}

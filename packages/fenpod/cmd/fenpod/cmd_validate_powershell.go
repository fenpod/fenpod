package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod/internal/pwshvalidate"
)

const validatePowershellUsage = `usage: fenpod validate-powershell [--all|--changed|--staged] [--repo-root DIR] [FILE...]
  Validate guest .ps1/.cmd: UTF-8 without BOM, ASCII-only, pwsh parse check (.ps1).
  Default: files changed vs HEAD, or all guest scripts when nothing changed.`

func findRepoRoot(start string) string {
	cur, _ := filepath.Abs(start)
	for {
		if st, err := os.Stat(filepath.Join(cur, "packages", "fenpod", "go.mod")); err == nil && !st.IsDir() {
			return cur
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			abs, _ := filepath.Abs(start)
			return abs
		}
		cur = parent
	}
}

func cmdValidatePowershell(args []string) error {
	scope, repoRoot := "", ""
	var files []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--all" || a == "--changed" || a == "--staged":
			if scope != "" {
				return fmt.Errorf("--all, --changed and --staged are mutually exclusive\n%s", validatePowershellUsage)
			}
			scope = strings.TrimPrefix(a, "--")
		case a == "--repo-root" && i+1 < len(args):
			i++
			repoRoot = args[i]
		case a == "-h" || a == "--help":
			fmt.Println(validatePowershellUsage)
			return nil
		case strings.HasPrefix(a, "-"):
			return fmt.Errorf("unknown flag %s\n%s", a, validatePowershellUsage)
		default:
			files = append(files, a)
		}
	}
	if repoRoot == "" {
		wd, _ := os.Getwd()
		repoRoot = findRepoRoot(wd)
	} else {
		repoRoot = findRepoRoot(repoRoot)
	}

	var targets []string
	switch {
	case len(files) > 0:
		for _, f := range files {
			if !filepath.IsAbs(f) {
				f = filepath.Join(repoRoot, f)
			}
			targets = append(targets, f)
		}
	case scope == "staged":
		if targets = pwshvalidate.GitPaths(repoRoot, true, ""); len(targets) == 0 {
			fmt.Println("validate-powershell: no staged .ps1/.cmd files")
			return nil
		}
	case scope == "changed":
		if targets = pwshvalidate.GitPaths(repoRoot, false, "HEAD"); len(targets) == 0 {
			fmt.Println("validate-powershell: no changed .ps1/.cmd files vs HEAD")
			return nil
		}
	default:
		if scope == "" {
			targets = pwshvalidate.GitPaths(repoRoot, false, "HEAD")
		}
		if len(targets) == 0 {
			var err error
			if targets, err = pwshvalidate.RepoArtifacts(repoRoot); err != nil {
				return err
			}
		}
	}

	v := pwshvalidate.New()
	defer v.Close()
	if v.Pwsh == "" && !v.RequireParse {
		fmt.Fprintln(os.Stderr, "note: pwsh not on PATH — .ps1 parse checks skipped (install PowerShell 7+)")
	}
	issues := v.Files(targets)
	if len(issues) == 0 {
		fmt.Printf("validate-powershell: OK (%d file(s))\n", len(targets))
		return nil
	}
	fmt.Println(pwshvalidate.Format(issues, repoRoot))
	failed := map[string]bool{}
	for _, it := range issues {
		failed[it.Path] = true
	}
	fmt.Fprintf(os.Stderr, "\nvalidate-powershell: %d file(s) failed\n", len(failed))
	os.Exit(1)
	return nil
}

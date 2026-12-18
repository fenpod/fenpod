package apply

import "github.com/fenpod/fenpod/packages/fenpod/internal/workloadhints"

func init() {
	workloadhints.RegisterOverlapSafeWithVisualStudio("demoapp-git")
	workloadhints.RegisterVisualStudioPackage("demoapp-visual-studio")
	workloadhints.RegisterRepoZipHint("tariffproxy-repo.zip",
		"bash scripts/checkout-tariffproxy-repo.sh then scripts/package-guest-repos.sh")
}

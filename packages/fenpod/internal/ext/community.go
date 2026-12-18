package ext

func init() {
	// Community defaults: warn-only SetupComplete policy; minimal handoff/scratch names.
	// Full Pro implementations replace these via Register* from fenpod-pro.
	if GetProvisioningPolicy() == nil {
		RegisterProvisioningPolicy(communityProvisioning{})
	}
	if GetInstallHandoff() == nil {
		RegisterInstallHandoff(communityHandoff{})
	}
	if GetScratchResume() == nil {
		RegisterScratchResume(communityScratch{})
	}
}

type communityProvisioning struct{}

func (communityProvisioning) Name() string     { return "community-warn" }
func (communityProvisioning) FailClosed() bool { return false }

type communityHandoff struct{}

func (communityHandoff) Name() string { return "community-minimal" }

type communityScratch struct{}

func (communityScratch) Name() string     { return "community-basic" }
func (communityScratch) RichResume() bool { return false }

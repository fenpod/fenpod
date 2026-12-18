package platform

type BootstrapOptions struct {
	ConfigPath        string
	TokenPath         string
	InstallService    bool
	ServiceName       string
	ProvisioningRoot  string
	SkipSetupComplete bool
}

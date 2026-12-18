package manual

// Text is the operator reference for discrete Fenpod commands (Go subset + Python deferrals).
func Text() string {
	return `Fenpod manual (Go host)

Host
  fenpod setup-host [--skip-qemu-check] [--install]
  fenpod doctor --format json
  fenpod quickstart [DIR] [--goal dev-minimal] [--yes] [--new-project] [--force]
  fenpod host legal show|accept|list [tool-id]
  fenpod host status [tool-id]
  fenpod host install [tool-id] [--dry-run] [--yes] [--force]
  fenpod setup-host --install [--dry-run]   # brew install missing qemu/xorriso (macOS)
  fenpod update [--write-local] [--catalog-only|--images-only]
  fenpod upgrade --dry-run

Images
  fenpod image list|recommend|guide [--image-id ID]
  fenpod image resolve <id>
  fenpod image download <id>|download-recommended [--force]
  fenpod image verify <id> [--iso PATH]
  fenpod image local list|sync|use <id> --file NAME.iso
  fenpod image fetch-manifest [--write-local]
  fenpod image install-browser [--skip-chromium]
  fenpod unattend render [-o PATH] [--vm-user U] [--vm-password P]
  fenpod image repack --source-iso <retail.iso> --unattend <xml>
  fenpod image repack --source-iso <retail.iso> --attended-minimal
  fenpod create-vm --windows-iso <retail.iso> [--attended-install]
  fenpod image list-local | prune-repacked [--root DIR]
  (Win11 picker / Eval Center fwlink via image download; virtio-win.iso auto-caches)

VM lifecycle
  fenpod create-vm --windows-iso <repacked.iso> --install-iso-repacked
  fenpod create-vm --windows-iso <retail.iso>   # auto-render Autounattend + repack
  fenpod start-vm | stop-vm | list-vms | vm-status | destroy-vm --confirm
  fenpod mark-install-complete
  fenpod automate [--skip-create] [--windows-iso … --install-iso-repacked]
  fenpod project up [--skip-create] [--apply-guest]
  fenpod resume [--apply]

Guest
  fenpod check-guest | guest-logs | guest-inventory | guest-provision-check
  fenpod enable-rdp | guest-agent upgrade | watch-setup [--once]

Diagnostics
  fenpod diagnose [--project DIR] [--vm-name NAME]   (Pro)

Microsoft ISO resolve
  On Sentinel (bot protection): fenpod image download <id> --manual (paste the link), or fenpod image local use.
  Fenpod Pro adds a Chrome/Chromium browser fallback (fenpod image install-browser).

From-scratch (Go)
  fenpod automate --from-scratch --confirm …   # or FENPOD_ALLOW_DESTROY=1
  fenpod project up --from-scratch --confirm [--windows-iso PATH]

Live e2e (gated)
  FENPOD_HOST_IMPL=go FENPOD_E2E_ALLOW_DESTROY=1 ./scripts/e2e-qemu-local.sh --from-scratch …
`
}

func Commands() []string {
	return []string{
		"setup-host", "doctor", "host legal", "host status", "update", "upgrade",
		"image list", "image recommend", "image guide", "image download", "image local", "image verify", "image repack",
		"unattend render", "create-vm", "automate", "project up", "resume",
		"check-guest", "guest-logs", "diagnose",
	}
}

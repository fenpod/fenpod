package resume

import (
	"os/exec"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/agent"
	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu"
	"github.com/fenpod/fenpod/packages/fenpod/internal/scratch"
)

// Snapshot is a thin WorkflowSnapshot subset for non-interactive resume JSON.
type Snapshot struct {
	VMName         string `json:"vm_name"`
	VMDir          string `json:"vm_dir,omitempty"`
	VMExists       bool   `json:"vm_exists"`
	VMRunning      bool   `json:"vm_running"`
	VMState        string `json:"vm_state"`
	QEMUAvailable  bool   `json:"qemu_available"`
	GuestPingOK    *bool  `json:"guest_ping_ok"`
	ApplyRunID     string `json:"apply_run_id,omitempty"`
	ApplyPhase     string `json:"apply_phase,omitempty"`
	ProjectDir     string `json:"project_dir,omitempty"`
	Implementation string `json:"implementation"`
}

type Recommendation struct {
	Label      string         `json:"label"`
	Action     string         `json:"action,omitempty"` // automate | create-vm | none
	AutomateKW map[string]any `json:"automate_kw,omitempty"`
}

type Result struct {
	OK             bool           `json:"ok"`
	Implementation string         `json:"implementation"`
	Snapshot       Snapshot       `json:"snapshot"`
	Recommendation Recommendation `json:"recommendation"`
	Notes          []string       `json:"notes,omitempty"`
}

type Options struct {
	VMName      string
	ProjectDir  string
	HarnessRoot string
	ProbeGuest  bool
	Inspect     func(vmName string) (vmDir string, state qemu.VMState, err error)
	GuestHealth func(vmDir string) bool
	LookPath    func(string) (string, error)
}

func qemuPresent(look func(string) (string, error)) bool {
	if look == nil {
		look = exec.LookPath
	}
	if _, err := look("qemu-system-aarch64"); err == nil {
		return true
	}
	if _, err := look("qemu-system-x86_64"); err == nil {
		return true
	}
	return false
}

func Collect(opts Options) Result {
	vmName := opts.VMName
	if vmName == "" {
		if opts.ProjectDir != "" {
			if proj, err := project.LoadForCLI(opts.ProjectDir); err == nil {
				vmName = project.EffectiveVMName(&proj)
			}
		}
		if vmName == "" {
			vmName = env.DefaultVMName()
		}
	}
	inspect := opts.Inspect
	if inspect == nil {
		inspect = qemu.InspectVM
	}
	guestHealth := opts.GuestHealth
	if guestHealth == nil {
		guestHealth = func(vmDir string) bool {
			c, err := agent.ClientForVMDir(vmDir)
			if err != nil {
				return false
			}
			return c.Health(3 * time.Second)
		}
	}

	snap := Snapshot{
		VMName:         vmName,
		ProjectDir:     opts.ProjectDir,
		Implementation: "go",
		QEMUAvailable:  qemuPresent(opts.LookPath),
	}
	vmDir, state, err := inspect(vmName)
	if err == nil {
		snap.VMDir = vmDir
		snap.VMState = string(state)
		snap.VMExists = state != qemu.VMAbsent
		snap.VMRunning = state == qemu.VMRunning
	} else {
		snap.VMState = "unknown"
	}

	var notes []string
	if opts.ProbeGuest && snap.VMRunning && snap.VMDir != "" {
		ok := guestHealth(snap.VMDir)
		snap.GuestPingOK = &ok
		if !ok {
			notes = append(notes, "guest agent health failed — start VM or check token/NAT")
		}
	} else if snap.VMExists && !snap.VMRunning {
		f := false
		snap.GuestPingOK = &f
	}

	if opts.ProjectDir != "" {
		if proj, err := project.LoadForCLI(opts.ProjectDir); err == nil {
			ctx := scratch.LoadRunContext(&proj)
			if rid, _ := ctx["run_id"].(string); rid != "" {
				snap.ApplyRunID = rid
			}
			if phases, ok := ctx["phases"].([]any); ok && len(phases) > 0 {
				if last, ok := phases[len(phases)-1].(map[string]any); ok {
					if phase, _ := last["phase"].(string); phase != "" {
						snap.ApplyPhase = phase
					}
				}
			}
		}
	}

	rec := Recommend(snap)
	return Result{
		OK: true, Implementation: "go", Snapshot: snap, Recommendation: rec, Notes: notes,
	}
}

func Recommend(s Snapshot) Recommendation {
	if !s.QEMUAvailable {
		return Recommendation{
			Label:  "Install QEMU (brew install qemu on macOS) and ensure it is on PATH.",
			Action: "none",
		}
	}
	if !s.VMExists {
		return Recommendation{
			Label:  "Create the VM: fenpod create-vm --windows-iso <repacked.iso> --install-iso-repacked (or fenpod automate to repack).",
			Action: "create-vm",
		}
	}
	kw := map[string]any{
		"from_scratch": false,
		"skip_create":  false,
		"vm_name":      s.VMName,
	}
	if s.GuestPingOK != nil && !*s.GuestPingOK {
		return Recommendation{
			Label:      "Guest agent not ready — automate will start the VM (if off) and poll until ready.",
			Action:     "automate",
			AutomateKW: kw,
		}
	}
	if !s.VMRunning {
		return Recommendation{
			Label:      "VM is powered off — start existing disk then wait for agent.",
			Action:     "automate",
			AutomateKW: kw,
		}
	}
	return Recommendation{
		Label:      "VM running with guest reachable — continue with apply --guest or project up.",
		Action:     "automate",
		AutomateKW: map[string]any{"skip_create": true, "vm_name": s.VMName},
	}
}

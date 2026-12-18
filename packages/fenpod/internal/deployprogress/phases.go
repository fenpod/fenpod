package deployprogress

import "github.com/fenpod/fenpod/packages/fenpod-core/progress"

// Phase IDs used in DeployProgress.Phase.
const (
	PhaseCreateVM        = "create-vm"
	PhaseWaitGuest       = "wait-guest"
	PhasePostSetupReboot = "post-setup-reboot"
	PhaseCatalogPlan     = "catalog-plan"
	PhaseGuestPackages   = "guest-packages"
	PhaseVerify          = "verify"
)

// PhaseWeight is one weighted segment of a deploy operation.
type PhaseWeight struct {
	ID     string
	Weight int // relative; sum should be 100
}

// FromScratchPhases are host-owned phases for project up --from-scratch.
func FromScratchPhases() []PhaseWeight {
	return []PhaseWeight{
		{ID: PhaseCreateVM, Weight: 5},
		{ID: PhaseWaitGuest, Weight: 25},
		{ID: PhasePostSetupReboot, Weight: 5},
		{ID: PhaseCatalogPlan, Weight: 45}, // catalog packages install inside this step
		{ID: PhaseGuestPackages, Weight: 10},
		{ID: PhaseVerify, Weight: 10},
	}
}

// ApplyGuestPhases are host-owned phases for apply-guest only.
func ApplyGuestPhases() []PhaseWeight {
	return []PhaseWeight{
		{ID: PhaseCatalogPlan, Weight: 75}, // catalog packages install inside this step
		{ID: PhaseGuestPackages, Weight: 15},
		{ID: PhaseVerify, Weight: 10},
	}
}

// PhasesForOperation returns the phase list for a deploy operation.
func PhasesForOperation(op string) []PhaseWeight {
	switch op {
	case progress.OperationFromScratch:
		return FromScratchPhases()
	default:
		return ApplyGuestPhases()
	}
}

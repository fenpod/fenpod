// Package powerpolicy keeps a Fenpod virtual machine awake.
//
// A fresh Windows install turns the display off after a few minutes without input
// and puts the machine to sleep or into hibernation a little later. A VM driven
// through the agent never gets input: its screen would be black in screenshots and
// recordings, and it could go down in the middle of unattended work.
//
// The policy only applies to virtual machines created by Fenpod (QEMU firmware).
// A physical machine that runs the agent keeps its own power settings.
package powerpolicy

import "strings"

// Setting is one powercfg timeout: `powercfg /change <Name> <Minutes>`.
type Setting struct {
	Name    string
	Minutes int
}

// KeepAwakeSettings are the timeouts that keep the display on and the machine up,
// on mains and on battery. 0 means never.
func KeepAwakeSettings() []Setting {
	names := []string{
		"monitor-timeout-ac", "monitor-timeout-dc",
		"standby-timeout-ac", "standby-timeout-dc",
		"hibernate-timeout-ac", "hibernate-timeout-dc",
	}
	out := make([]Setting, 0, len(names))
	for _, name := range names {
		out = append(out, Setting{Name: name, Minutes: 0})
	}
	return out
}

// IsFenpodVM reports whether the firmware manufacturer is the one of the virtual
// machines Fenpod creates.
func IsFenpodVM(systemManufacturer string) bool {
	return strings.EqualFold(strings.TrimSpace(systemManufacturer), "QEMU")
}

// Result says what KeepAwake did.
type Result struct {
	Applied bool     // the timeouts were set
	Reason  string   // why nothing was done, when Applied is false
	Errors  []string // settings that could not be changed
}

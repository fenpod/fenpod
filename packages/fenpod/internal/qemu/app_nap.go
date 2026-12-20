package qemu

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

const appNapKey = "NSAppSleepDisabled"

// macDefaults runs the macOS defaults tool; tests replace it.
var macDefaults = func(args ...string) error {
	return exec.Command("/usr/bin/defaults", args...).Run()
}

// keepWindowAwake turns App Nap off for QEMU before it opens a window on macOS.
// Once the window is hidden or covered, App Nap slows the whole VM down several
// times, and QEMU has no option against it (qemu-project/qemu issue 334). The
// setting belongs to the user and stays; a value that is already there is kept.
func keepWindowAwake(argv []string) {
	if runtime.GOOS == "darwin" {
		disableAppNap(argv)
	}
}

func disableAppNap(argv []string) {
	window := false
	for i := 0; i+1 < len(argv); i++ {
		if argv[i] == "-display" {
			window = strings.HasPrefix(strings.ToLower(argv[i+1]), "cocoa")
		}
	}
	if !window {
		return
	}
	bin := qemuBinaryBasename(argv)
	if macDefaults("read", bin, appNapKey) == nil {
		return
	}
	if err := macDefaults("write", bin, appNapKey, "-bool", "YES"); err != nil {
		fmt.Fprintf(os.Stderr, "fenpod: could not turn App Nap off for %s (%v): the VM can get slow while its window is hidden or covered\n", bin, err)
		return
	}
	fmt.Fprintf(os.Stderr, "fenpod: turned App Nap off for %s in your macOS settings, so the VM stays fast while its window is hidden. To undo: defaults delete %s %s\n", bin, bin, appNapKey)
}

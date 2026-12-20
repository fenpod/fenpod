package qemu

import (
	"errors"
	"strings"
	"testing"
)

func TestDisableAppNap(t *testing.T) {
	const bin = "/opt/homebrew/bin/qemu-system-aarch64"
	write := "write qemu-system-aarch64 NSAppSleepDisabled -bool YES"
	for name, tc := range map[string]struct {
		display string
		isSet   bool
		want    string
	}{
		"window":             {"cocoa,zoom-to-fit=on", false, write},
		"user already chose": {"cocoa", true, ""},
		"no window":          {"none", false, ""},
		"not a macOS window": {"vnc=:1", false, ""},
	} {
		t.Run(name, func(t *testing.T) {
			old := macDefaults
			t.Cleanup(func() { macDefaults = old })
			wrote := ""
			macDefaults = func(args ...string) error {
				if args[0] == "read" {
					if tc.isSet {
						return nil
					}
					return errors.New("does not exist")
				}
				wrote = strings.Join(args, " ")
				return nil
			}
			disableAppNap([]string{bin, "-display", tc.display})
			if wrote != tc.want {
				t.Fatalf("wrote %q want %q", wrote, tc.want)
			}
		})
	}
}

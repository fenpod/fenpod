package handoff

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// QuietMinSec is how long /v1/info quiescence must stay idle before a soft handoff
// (FENPOD_QEMU_INSTALL_HANDOFF_QUIET_SEC, default 60s, floor 15s).
func QuietMinSec() float64 {
	raw := strings.TrimSpace(os.Getenv("FENPOD_QEMU_INSTALL_HANDOFF_QUIET_SEC"))
	if raw == "" {
		return 60
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return 60
	}
	if v < 15 {
		return 15
	}
	return v
}

func GuestQuiescenceVerdict(quiescence map[string]any, minQuietSec float64) (bool, string) {
	if quiescence == nil {
		return false, "agent does not report quiescence"
	}
	if quiescence["windowsSetupComplete"] != true {
		return false, "windows setup not complete"
	}
	if quiescence["quiet"] != true {
		busy := quiescence["busy"]
		reasons := "busy"
		if list, ok := busy.([]any); ok && len(list) > 0 {
			parts := make([]string, 0, len(list))
			for _, b := range list {
				parts = append(parts, fmt.Sprint(b))
			}
			reasons = strings.Join(parts, "; ")
		}
		return false, reasons
	}
	quietFor := 0.0
	switch v := quiescence["quietForSeconds"].(type) {
	case float64:
		quietFor = v
	case int:
		quietFor = float64(v)
	case int64:
		quietFor = float64(v)
	}
	if quietFor < minQuietSec {
		return false, fmt.Sprintf("quiet for %.0fs (need %.0fs)", quietFor, minQuietSec)
	}
	return true, fmt.Sprintf("setup complete, quiet for %.0fs", quietFor)
}

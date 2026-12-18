package probe

import "strings"

// parseDismFeatureTable reads `dism /English /Online /Get-Features /Format:Table`:
//
//	Feature Name                                | State
//	------------------------------------------- | --------
//	IIS-WebServerRole                           | Enabled
//
// and returns feature name (lower-cased) -> state.
func parseDismFeatureTable(out string) map[string]string {
	states := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		name, state, ok := strings.Cut(line, "|")
		if !ok {
			continue
		}
		name, state = strings.TrimSpace(name), strings.TrimSpace(state)
		if name == "" || state == "" || strings.HasPrefix(name, "-") || strings.EqualFold(name, "Feature Name") {
			continue
		}
		states[strings.ToLower(name)] = state
	}
	return states
}

func featureState(states map[string]string, feat string) string {
	if state, ok := states[strings.ToLower(strings.TrimSpace(feat))]; ok {
		return state
	}
	return "unknown"
}

// "Enable Pending" means DISM has done its part and the feature activates on reboot.
func featurePending(state string) bool {
	return strings.EqualFold(strings.TrimSpace(state), "Enable Pending")
}

// classifyFeatures splits the requested features into those still to enable
// ("Name=State"), and those only waiting for a reboot.
func classifyFeatures(features []string, states map[string]string) (missing, pending []string) {
	for _, feat := range features {
		feat = strings.TrimSpace(feat)
		if feat == "" {
			continue
		}
		state := featureState(states, feat)
		switch {
		case strings.EqualFold(state, "Enabled"):
		case featurePending(state):
			pending = append(pending, feat)
		default:
			missing = append(missing, feat+"="+state)
		}
	}
	return missing, pending
}

// dismEnableArgs enables every listed feature in one DISM invocation.
func dismEnableArgs(features []string) []string {
	args := []string{"/English", "/Online", "/Enable-Feature"}
	for _, feat := range features {
		args = append(args, "/FeatureName:"+feat)
	}
	return append(args, "/All", "/NoRestart")
}

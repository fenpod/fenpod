//go:build !windows

package setup

func probeQuiescence() quiescenceSample {
	return quiescenceSample{busy: []string{"quiescence probe unsupported on this OS"}, cpuBusy: -1}
}

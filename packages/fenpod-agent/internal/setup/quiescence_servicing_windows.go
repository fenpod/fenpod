//go:build windows

package setup

import (
	"os"
	"path/filepath"
)

func probeServicingDetail(busy []string) []string {
	if !busySuggestsServicing(busy) {
		return nil
	}
	windir := stringsOr(os.Getenv("SystemRoot"), `C:\Windows`)
	cbs := filepath.Join(windir, "Logs", "CBS", "CBS.log")
	dism := filepath.Join(windir, "Logs", "DISM", "dism.log")

	var out []string
	// Prefer recent DISM lines when dismhost is active; always include CBS for TiWorker.
	out = append(out, servicingDetailFromLog(cbs, "CBS: ", 2)...)
	out = append(out, servicingDetailFromLog(dism, "DISM: ", 2)...)
	if len(out) > servicingDetailMax {
		out = out[len(out)-servicingDetailMax:]
	}
	return out
}

func stringsOr(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}

package guest

import (
	"regexp"
	"strconv"
	"strings"
)

const (
	catalogPlanCompleteMarker  = "Catalog plan complete"
	catalogPlanStartMarker     = "Install-FenpodCatalogPlan start"
	unattendedLibVersionMarker = "fenpod-unattended-lib-version: 3"
)

var (
	catalogPlanEmptyMarkers = []string{
		"Empty plan  - nothing to install",
		"Empty plan - nothing to install",
		"empty catalog plan",
		"no steps to install",
	}
	stepMarkerRe = regexp.MustCompile(`=== step (\d+)/(\d+)`)
)

// CatalogPlanLogStatus mirrors Python catalog_plan_log_status for host polling.
func CatalogPlanLogStatus(logTail string, expectedSteps int) (status, detail string) {
	if logTail == "" || strings.Contains(logTail, "no catalog plan log") {
		return "missing", "catalog plan log not found on guest"
	}
	for _, m := range catalogPlanEmptyMarkers {
		if strings.Contains(logTail, m) {
			return "complete", "empty catalog plan (nothing to install)"
		}
	}
	if strings.Contains(logTail, catalogPlanCompleteMarker) {
		return "complete", "catalog plan finished"
	}
	if strings.Contains(logTail, "Catalog plan done; reboot required") {
		return "reboot", "catalog plan requested reboot"
	}
	matches := stepMarkerRe.FindAllStringSubmatch(logTail, -1)
	if len(matches) > 0 {
		last, _ := strconv.Atoi(matches[len(matches)-1][1])
		total := expectedSteps
		if total == 0 {
			total = last
		}
		if last < total {
			return "partial", "plan stopped after step " + strconv.Itoa(last) + "/" + strconv.Itoa(total) + " (no completion line in log)"
		}
	}
	if strings.Contains(logTail, "ERROR ") {
		return "partial", "plan log contains ERROR lines"
	}
	if strings.Contains(logTail, catalogPlanStartMarker) &&
		strings.Contains(logTail, "loaded helpers") &&
		!strings.Contains(logTail, unattendedLibVersionMarker) {
		return "stale", "guest helpers outdated (re-run apply --guest to refresh staged scripts)"
	}
	if strings.Contains(logTail, catalogPlanStartMarker) && strings.Contains(logTail, "run=") {
		return "running", "catalog plan in progress"
	}
	if strings.Contains(logTail, "catalog plan launch") && strings.Contains(logTail, "run=") {
		if !strings.Contains(logTail, catalogPlanStartMarker) {
			return "launching", "catalog plan staged; install script starting"
		}
		return "running", "catalog plan in progress"
	}
	if strings.Contains(logTail, "Start-Process") && !strings.Contains(logTail, "run=") {
		return "stale", "guest log is from an old run (stale scripts or plan never restarted)"
	}
	if strings.Contains(logTail, catalogPlanStartMarker) {
		return "running", "catalog plan in progress"
	}
	return "missing", "unrecognized catalog plan log"
}

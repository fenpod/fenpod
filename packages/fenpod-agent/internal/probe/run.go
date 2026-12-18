package probe

import (
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/checkreport"
)

func RunPlan(plan Plan, env Env) (Result, error) {
	task := strings.TrimSpace(plan.Task)
	if task == "" {
		task = "fenpod.probe-plan"
	}
	components := map[string]checkreport.ComponentResult{}
	for name, spec := range plan.Components {
		comp := evalComponent(spec, env)
		components[name] = comp
	}
	return checkreport.FromComponents(task, components), nil
}

func evalComponent(spec ComponentSpec, env Env) checkreport.ComponentResult {
	checks := make([]checkreport.Check, 0, len(spec.Checks))
	for _, cs := range spec.Checks {
		checks = append(checks, evalCheck(cs, env))
	}
	ok := aggregateComponentOK(spec.OKRule, checks)
	return checkreport.ComponentResult{OK: ok, Checks: checks}
}

func aggregateComponentOK(rule string, checks []checkreport.Check) bool {
	rule = strings.ToLower(strings.TrimSpace(rule))
	if rule == "any" {
		for _, c := range checks {
			if c.OK {
				return true
			}
		}
		return len(checks) == 0
	}
	for _, c := range checks {
		if c.Warning {
			continue
		}
		if !c.OK {
			return false
		}
	}
	return true
}

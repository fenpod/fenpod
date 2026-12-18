package tasks

import (
	"encoding/json"
	"strings"
)

// subjectKeys are the payload fields that name what a task works on, most specific first.
var subjectKeys = []string{"script_path", "script", "recipe", "project", "package_id", "package", "name", "feature", "mode"}

// taskSubject returns a short human label for a task payload ("Build.ps1", "dotnet-sdk-9"),
// or "" when the payload names nothing. It is shown in status displays, so it only ever
// uses identifying fields, never arguments or environment.
func taskSubject(payload json.RawMessage) string {
	var fields map[string]json.RawMessage
	if json.Unmarshal(payload, &fields) != nil {
		return ""
	}
	for _, key := range subjectKeys {
		var value string
		if raw, ok := fields[key]; !ok || json.Unmarshal(raw, &value) != nil {
			continue
		}
		value = strings.TrimSpace(value)
		if i := strings.LastIndexAny(value, `\/`); i >= 0 {
			value = value[i+1:]
		}
		if value == "" {
			continue
		}
		if len(value) > 80 {
			value = value[:77] + "..."
		}
		return value
	}
	// Plans (probe plans, catalog plans) carry their name one level down.
	for _, key := range []string{"plan", "spec"} {
		if raw, ok := fields[key]; ok {
			var nested struct {
				Task string `json:"task"`
				Name string `json:"name"`
			}
			if json.Unmarshal(raw, &nested) != nil {
				continue
			}
			if v := strings.TrimSpace(nested.Task); v != "" {
				return v
			}
			if v := strings.TrimSpace(nested.Name); v != "" {
				return v
			}
		}
	}
	return ""
}

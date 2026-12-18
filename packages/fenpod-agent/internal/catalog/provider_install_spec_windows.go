//go:build windows

package catalog

import (
	"fmt"
	"strings"
)

func stringFromInstall(in InstallSpec, key, def string) string {
	if v, ok := installString(in, key); ok {
		return v
	}
	return def
}

func installString(in InstallSpec, key string) (string, bool) {
	v, ok := in[key]
	if !ok || v == nil {
		return "", false
	}
	switch t := v.(type) {
	case string:
		return t, true
	default:
		return fmt.Sprint(t), true
	}
}

func stringSliceFromInstall(in InstallSpec, key string) []string {
	v, ok := in[key]
	if !ok || v == nil {
		return nil
	}
	switch t := v.(type) {
	case []any:
		out := make([]string, 0, len(t))
		for _, item := range t {
			out = append(out, fmt.Sprint(item))
		}
		return out
	case []string:
		return t
	case string:
		if t == "" {
			return nil
		}
		return strings.Fields(t)
	default:
		return []string{fmt.Sprint(t)}
	}
}

func mergeArgs(defaults, extra []string) []string {
	seen := make(map[string]bool)
	out := make([]string, 0, len(defaults)+len(extra))
	for _, a := range defaults {
		if a == "" || seen[a] {
			continue
		}
		seen[a] = true
		out = append(out, a)
	}
	for _, a := range extra {
		if a == "" || seen[a] {
			continue
		}
		seen[a] = true
		out = append(out, a)
	}
	return out
}

func boolFromInstall(in InstallSpec, key string, defaultVal bool) bool {
	v, ok := in[key]
	if !ok {
		return defaultVal
	}
	if b, ok := v.(bool); ok {
		return b
	}
	return defaultVal
}

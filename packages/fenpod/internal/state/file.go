package state

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/fenpod/fenpod/packages/fenpod/internal/catalog"
	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
)

const DefaultStateRel = "state/target.yaml"

const templateDev = `# Desired Windows VM stack (Fenpod catalog). Edit by hand or: fenpod state add
schema_version: "1.0"

metadata:
  name: My Windows dev VM
  id: my-windows-dev
  tags: [dev]

runtime:
  hypervisor: qemu
  resource_profile: medium

host:
  tools:
    - qemu

windows:
  ostype: Windows11_64
  install:
    source: iso
    image: win11pro
    unattended: true

install: []

phases: []
`

const templateCatalog = `schema_version: "1.0"

metadata:
  name: Catalog workload VM
  id: catalog-workload-local
  tags: [catalog]

runtime:
  hypervisor: qemu
  resource_profile: large

host:
  tools:
    - qemu

windows:
  install:
    source: iso
    image: ws2022-eval
    unattended: true

dependencies:
  - vc-redist-x86:latest
  - vc-redist-x64:latest
  - ace-32:latest

install: []

phases: []
`

// ResolveStatePath returns the workspace state/target.yaml (or project override).
func ResolveStatePath(proj project.Project) string {
	if strings.TrimSpace(proj.StateFile) != "" {
		p := proj.StateFile
		if !filepath.IsAbs(p) {
			p = filepath.Join(proj.WorkspaceRoot, p)
		}
		abs, err := filepath.Abs(p)
		if err == nil {
			return abs
		}
		return p
	}
	return filepath.Join(proj.WorkspaceRoot, DefaultStateRel)
}

// EnsureStateFile creates state/target.yaml from a template when missing (or force).
func EnsureStateFile(proj project.Project, template string, force bool) (string, error) {
	path := ResolveStatePath(proj)
	if st, err := os.Stat(path); err == nil && !st.IsDir() && !force {
		return path, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	body := templateDev
	switch strings.ToLower(strings.TrimSpace(template)) {
	case "catalog", "sumex":
		body = templateCatalog
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		return "", err
	}
	return path, nil
}

// SaveDocument writes a state document as YAML.
func SaveDocument(path string, doc map[string]any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := yaml.Marshal(doc)
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o644)
}

// LoadProjectState loads (and optionally creates) the workspace state file.
func LoadProjectState(proj project.Project, createIfMissing bool, template string) (string, map[string]any, error) {
	path := ResolveStatePath(proj)
	if _, err := os.Stat(path); err != nil {
		if !createIfMissing {
			return "", nil, fmt.Errorf("no state file at %s — run: fenpod state init", path)
		}
		if _, err := EnsureStateFile(proj, template, false); err != nil {
			return "", nil, err
		}
	}
	doc, err := LoadDocument(path)
	if err != nil {
		return "", nil, err
	}
	return path, doc, nil
}

func normalizeUserRef(text string) string {
	// Accept win-11-pro style; strip accidental :version for alias lookup.
	base := text
	if i := strings.Index(text, ":"); i >= 0 {
		base = text[:i]
	}
	return catalog.NormalizeKey(strings.ReplaceAll(base, ":", "-"))
}

func findWindowsAlias(cat map[string]any, userInput string) string {
	images := mapSection(cat, "windows_images")
	if images == nil {
		return ""
	}
	key := normalizeUserRef(userInput)
	for alias := range images {
		if catalog.NormalizeKey(alias) == key {
			return alias
		}
	}
	return ""
}

func mapSection(root map[string]any, key string) map[string]any {
	m, ok := root[key].(map[string]any)
	if !ok {
		return nil
	}
	return m
}

// AddCatalogRef adds a windows image alias, bundle, or package:version to state.
func AddCatalogRef(doc, cat map[string]any, userInput, hostMachine string) (map[string]any, string, error) {
	raw := strings.TrimSpace(userInput)
	if raw == "" {
		return doc, "", fmt.Errorf("empty catalog reference")
	}
	if strings.HasPrefix(raw, "bundle:") {
		install, _ := doc["install"].([]any)
		if install == nil {
			install = []any{}
		}
		found := false
		for _, x := range install {
			if fmt.Sprint(x) == raw {
				found = true
				break
			}
		}
		if !found {
			install = append(install, raw)
		}
		doc["install"] = install
		return doc, "Added to install: " + raw, nil
	}

	alias := ""
	if !strings.Contains(raw, ":") {
		alias = findWindowsAlias(cat, raw)
	}
	if alias != "" {
		if _, err := catalog.ResolveWindowsImageAlias(cat, alias, hostMachine, runtime.GOOS); err != nil {
			return doc, "", err
		}
		windows, _ := doc["windows"].(map[string]any)
		if windows == nil {
			windows = map[string]any{}
			doc["windows"] = windows
		}
		installBlk, _ := windows["install"].(map[string]any)
		if installBlk == nil {
			installBlk = map[string]any{"source": "iso", "unattended": true}
			windows["install"] = installBlk
		}
		installBlk["image"] = alias
		if _, ok := installBlk["source"]; !ok {
			installBlk["source"] = "iso"
		}
		return doc, "Set windows.install.image: " + alias, nil
	}

	if !strings.Contains(raw, ":") {
		packages := mapSection(cat, "packages")
		key := normalizeUserRef(raw)
		for pid, entryRaw := range packages {
			entry, ok := entryRaw.(map[string]any)
			if !ok {
				continue
			}
			if catalog.NormalizeKey(pid) == key {
				raw = pid + ":latest"
				break
			}
			if disp, _ := entry["display_name"].(string); disp != "" && catalog.NormalizeKey(disp) == key {
				raw = pid + ":latest"
				break
			}
		}
	}

	if _, err := catalog.ParseInstallSpec(raw); err != nil {
		return doc, "", err
	}
	install, _ := doc["install"].([]any)
	if install == nil {
		install = []any{}
	}
	found := false
	for _, x := range install {
		if fmt.Sprint(x) == raw {
			found = true
			break
		}
	}
	if !found {
		install = append(install, raw)
	}
	doc["install"] = install
	return doc, "Added to install: " + raw, nil
}

// RemoveFromState removes a dependency, install ref, or clears windows.install.image.
func RemoveFromState(doc map[string]any, userInput string) (map[string]any, string, error) {
	raw := strings.TrimSpace(userInput)
	if deps, ok := doc["dependencies"].([]any); ok {
		var kept []any
		removed := false
		for _, x := range deps {
			if fmt.Sprint(x) == raw {
				removed = true
				continue
			}
			kept = append(kept, x)
		}
		if removed {
			doc["dependencies"] = kept
			return doc, "Removed dependencies entry: " + raw, nil
		}
	}
	if install, ok := doc["install"].([]any); ok {
		var kept []any
		removed := false
		for _, x := range install {
			if fmt.Sprint(x) == raw {
				removed = true
				continue
			}
			kept = append(kept, x)
		}
		if removed {
			doc["install"] = kept
			return doc, "Removed install entry: " + raw, nil
		}
	}
	if windows, ok := doc["windows"].(map[string]any); ok {
		if inst, ok := windows["install"].(map[string]any); ok {
			if fmt.Sprint(inst["image"]) == raw {
				delete(inst, "image")
				return doc, "Cleared windows.install.image: " + raw, nil
			}
		}
	}
	return doc, "", fmt.Errorf("not found in state: %q", raw)
}

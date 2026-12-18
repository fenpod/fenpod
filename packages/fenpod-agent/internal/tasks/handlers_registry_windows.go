//go:build windows

package tasks

import (
	"encoding/json"

	"fmt"
	"os/exec"
	"strings"

	"golang.org/x/sys/windows/registry"
)

type registrySetPayload struct {
	Key   string `json:"key"`
	Name  string `json:"name"`
	Value any    `json:"value"`
	Type  string `json:"type,omitempty"`
}

func handleRegistrySet(_ *Context, payload json.RawMessage) (TaskResult, error) {
	var req registrySetPayload
	if err := decodePayload(payload, &req); err != nil {
		return SyncFail(400, err.Error()), nil
	}
	root, sub, err := splitRegistryKey(req.Key)
	if err != nil {
		return SyncFail(400, err.Error()), nil
	}
	k, _, err := registry.CreateKey(root, sub, registry.SET_VALUE)
	if err != nil {
		return SyncFail(500, err.Error()), nil
	}
	defer k.Close()
	if err := setRegistryValue(k, req.Name, req.Type, req.Value); err != nil {
		return SyncFail(500, err.Error()), nil
	}
	return SyncOK(map[string]bool{"ok": true}), nil
}

type registryImportPayload struct {
	RegFilePath string `json:"reg_file_path"`
}

func handleRegistryImport(ctx *Context, payload json.RawMessage) (TaskResult, error) {
	var req registryImportPayload
	if err := decodePayload(payload, &req); err != nil {
		return SyncFail(400, err.Error()), nil
	}
	if req.RegFilePath == "" {
		return SyncFail(400, "reg_file_path required"), nil
	}
	regPath, err := resolveTaskPath(ctx, req.RegFilePath)
	if err != nil {
		return SyncFail(400, err.Error()), nil
	}
	cmd := exec.Command("reg.exe", "import", regPath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return SyncFail(1, fmt.Sprintf("reg import: %v: %s", err, strings.TrimSpace(string(out)))), nil
	}
	return SyncOK(map[string]bool{"ok": true}), nil
}

func splitRegistryKey(key string) (registry.Key, string, error) {
	key = strings.TrimSpace(key)
	root := registry.LOCAL_MACHINE
	upper := strings.ToUpper(key)
	if strings.HasPrefix(upper, "HKCU:") || strings.HasPrefix(upper, "HKCU\\") || strings.HasPrefix(upper, "HKEY_CURRENT_USER") {
		root = registry.CURRENT_USER
	}
	key = strings.TrimPrefix(key, `HKLM:\`)
	key = strings.TrimPrefix(key, `HKLM\`)
	key = strings.TrimPrefix(key, `HKCU:\`)
	key = strings.TrimPrefix(key, `HKCU\`)
	key = strings.TrimPrefix(key, `HKEY_LOCAL_MACHINE\`)
	key = strings.TrimPrefix(key, `HKEY_CURRENT_USER\`)
	key = strings.ReplaceAll(key, "/", `\`)
	if key == "" {
		return 0, "", fmt.Errorf("registry key required")
	}
	return root, key, nil
}

func setRegistryValue(k registry.Key, name, typ string, value any) error {
	typ = strings.ToLower(strings.TrimSpace(typ))
	if typ == "" || typ == "dword" {
		switch v := value.(type) {
		case float64:
			return k.SetDWordValue(name, uint32(v))
		case int:
			return k.SetDWordValue(name, uint32(v))
		case json.Number:
			n, _ := v.Int64()
			return k.SetDWordValue(name, uint32(n))
		default:
			return k.SetStringValue(name, fmt.Sprint(value))
		}
	}
	return k.SetStringValue(name, fmt.Sprint(value))
}

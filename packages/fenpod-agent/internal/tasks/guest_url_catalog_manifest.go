package tasks

import (
	"encoding/json"
	"strings"
)

func guestURLCatalogNeedsPowerShell(manifestJSON []byte) (bool, error) {
	var doc struct {
		Items []struct {
			URL         string          `json:"url"`
			Discover    json.RawMessage `json:"discover"`
			InstallOnly bool            `json:"install_only"`
		} `json:"items"`
	}
	if err := json.Unmarshal(manifestJSON, &doc); err != nil {
		return false, err
	}
	for _, item := range doc.Items {
		if strings.TrimSpace(item.URL) == "" {
			return true, nil
		}
		if len(item.Discover) > 0 && string(item.Discover) != "null" {
			return true, nil
		}
		if item.InstallOnly {
			return true, nil
		}
	}
	return false, nil
}

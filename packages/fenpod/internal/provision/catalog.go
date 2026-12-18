package provision

import (
	"encoding/json"
	"os"
	"path/filepath"
)

const (
	isoCatalogInitial    = "catalog-plan-initial.json"
	isoCatalogAdditional = "catalog-plan-additional.json"
)

type CatalogSplit struct {
	InitialPlan    map[string]any
	AdditionalPlan map[string]any
}

// EmptyCatalogSplit returns valid empty initial/additional plans so staging
// validation always has the required catalog-plan JSON files.
func EmptyCatalogSplit() *CatalogSplit {
	return &CatalogSplit{
		InitialPlan:    map[string]any{"version": 1, "role": "initial", "steps": []any{}},
		AdditionalPlan: map[string]any{"version": 1, "role": "additional", "steps": []any{}},
	}
}

func WriteCatalogPlansToStaging(staging string, split *CatalogSplit) error {
	if split == nil {
		split = EmptyCatalogSplit()
	}
	catalogDir := filepath.Join(staging, "catalog")
	if err := os.MkdirAll(catalogDir, 0o755); err != nil {
		return err
	}
	initial := split.InitialPlan
	if initial == nil {
		initial = map[string]any{"version": 1, "role": "initial", "steps": []any{}}
	}
	additional := split.AdditionalPlan
	if additional == nil {
		additional = map[string]any{"version": 1, "role": "additional", "steps": []any{}}
	}
	if err := writeJSON(filepath.Join(catalogDir, isoCatalogInitial), initial); err != nil {
		return err
	}
	return writeJSON(filepath.Join(catalogDir, isoCatalogAdditional), additional)
}

func writeJSON(path string, payload any) error {
	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o644)
}

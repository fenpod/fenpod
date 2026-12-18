package catalog

func sortedKeys(m map[string]any) []string {
	if m == nil {
		return []string{}
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return sortedCopy(keys)
}

func Index(cat map[string]any) map[string]any {
	return map[string]any{
		"windows_images": sortedKeys(mapSection(cat, "windows_images")),
		"packages":       sortedKeys(mapSection(cat, "packages")),
		"bundles":        sortedKeys(mapSection(cat, "bundles")),
		"host_tools":     sortedKeys(mapSection(cat, "host_tools")),
	}
}

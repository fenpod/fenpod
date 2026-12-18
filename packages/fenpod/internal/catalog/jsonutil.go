package catalog

func asMap(v any) (map[string]any, bool) {
	m, ok := v.(map[string]any)
	return m, ok
}

func strOf(v any) string {
	if v == nil {
		return ""
	}
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return s
}

func mapSection(root map[string]any, key string) map[string]any {
	m, ok := asMap(root[key])
	if !ok {
		return nil
	}
	return m
}

package catalog

func wingetArgsHasScope(args []string) bool {
	for i, a := range args {
		if a == "--scope" && i+1 < len(args) {
			return true
		}
	}
	return false
}

func wingetArgsWithoutScope(args []string) []string {
	out := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		if args[i] == "--scope" {
			i++
			continue
		}
		out = append(out, args[i])
	}
	return out
}

package catalog

import "strings"

// installerCommandLine builds a Windows command line for an installer and its catalog
// silent_args.
//
// Arguments that already contain double quotes are passed through untouched: vendor
// bootstrappers such as InstallShield parse their own syntax (/v"/quiet INSTALLDIR=\"C:\x\""),
// and standard argv escaping rewrites those quotes into something they reject.
// Other arguments are quoted only when they contain whitespace.
func installerCommandLine(exePath string, args []string) string {
	parts := []string{quoteArg(exePath)}
	for _, arg := range args {
		switch {
		case strings.Contains(arg, `"`):
			parts = append(parts, arg)
		case arg == "" || strings.ContainsAny(arg, " \t"):
			parts = append(parts, quoteArg(arg))
		default:
			parts = append(parts, arg)
		}
	}
	return strings.Join(parts, " ")
}

// quoteArg wraps a quote-free argument; a trailing backslash is doubled so it does not
// escape the closing quote.
func quoteArg(arg string) string {
	trailing := len(arg) - len(strings.TrimRight(arg, `\`))
	return `"` + arg + strings.Repeat(`\`, trailing) + `"`
}

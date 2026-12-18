package catalog

import "fmt"

type ResolveError struct {
	Msg string
}

func (e *ResolveError) Error() string { return e.Msg }

func resolveErrorf(format string, args ...any) error {
	return &ResolveError{Msg: fmt.Sprintf(format, args...)}
}

type LoadError struct {
	Msg string
}

func (e *LoadError) Error() string { return e.Msg }

func loadErrorf(format string, args ...any) error {
	return &LoadError{Msg: fmt.Sprintf(format, args...)}
}

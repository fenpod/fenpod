// Package recipes is the extension registry for optional guest install recipes
// (Visual Studio and other Pro toolchains). Community ships with an empty
// registry; Pro registers implementations via blank-import.
package recipes

import (
	"context"
	"fmt"
	"sync"
)

// Runner executes a named recipe.
type Runner func(ctx context.Context, recipe string) (map[string]any, error)

var (
	mu      sync.RWMutex
	runners = map[string]Runner{}
)

// Register adds or replaces a recipe runner.
func Register(name string, r Runner) {
	if name == "" || r == nil {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	runners[name] = r
}

// Known returns registered recipe names.
func Known() []string {
	mu.RLock()
	defer mu.RUnlock()
	out := make([]string, 0, len(runners))
	for k := range runners {
		out = append(out, k)
	}
	return out
}

// Run executes a registered recipe or returns a Pro-required error.
func Run(ctx context.Context, recipe string) (map[string]any, error) {
	mu.RLock()
	r, ok := runners[recipe]
	mu.RUnlock()
	if !ok || r == nil {
		return nil, fmt.Errorf("toolchain recipe %q requires Fenpod Pro (not registered in this agent build)", recipe)
	}
	return r(ctx, recipe)
}

// IsKnown reports whether recipe is registered.
func IsKnown(recipe string) bool {
	mu.RLock()
	defer mu.RUnlock()
	_, ok := runners[recipe]
	return ok
}

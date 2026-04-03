package plugin

import (
	"net/http"
	"sync"
)

var (
	mu      sync.RWMutex
	plugins []Plugin
)

// Register adds a plugin to the global registry.
// Typically called from init() in plugin packages.
func Register(p Plugin) {
	mu.Lock()
	defer mu.Unlock()
	plugins = append(plugins, p)
}

// Resolve finds the first plugin that matches the given request.
func Resolve(r *http.Request) (Plugin, bool) {
	mu.RLock()
	defer mu.RUnlock()
	for _, p := range plugins {
		if p.Match(r) {
			return p, true
		}
	}
	return nil, false
}

// All returns all registered plugins.
func All() []Plugin {
	mu.RLock()
	defer mu.RUnlock()
	result := make([]Plugin, len(plugins))
	copy(result, plugins)
	return result
}

// Package registry resolves per-stream configuration (persona, language,
// domain) so one engine serves many independently-configured streams — the
// heart of multi-tenancy (design §10, P3-1). It caches lookups and degrades
// gracefully: an unknown stream falls back to deployment defaults.
package registry

import (
	"context"
	"sync"
)

// StreamConfig is the per-stream configuration the pacer applies.
type StreamConfig struct {
	Domain    string
	PersonaID string
	Language  string
	Tenant    string
}

// Loader fetches config for one stream. ok=false means "not registered".
type Loader func(ctx context.Context, streamID string) (StreamConfig, bool, error)

// Registry caches per-stream config in front of a Loader.
type Registry struct {
	load Loader

	mu    sync.RWMutex
	cache map[string]*StreamConfig // nil value cached as a "miss"
}

// NewWithLoader builds a Registry over a Loader (Postgres in prod, a fake in tests).
func NewWithLoader(load Loader) *Registry {
	return &Registry{load: load, cache: map[string]*StreamConfig{}}
}

// Get returns the config for a stream and whether it is registered. Results
// (including misses) are cached. A loader error returns ok=false so the caller
// safely falls back to defaults.
func (r *Registry) Get(ctx context.Context, streamID string) (StreamConfig, bool) {
	r.mu.RLock()
	if c, seen := r.cache[streamID]; seen {
		r.mu.RUnlock()
		if c == nil {
			return StreamConfig{}, false
		}
		return *c, true
	}
	r.mu.RUnlock()

	cfg, ok, err := r.load(ctx, streamID)
	r.mu.Lock()
	defer r.mu.Unlock()
	if err != nil || !ok {
		r.cache[streamID] = nil
		return StreamConfig{}, false
	}
	r.cache[streamID] = &cfg
	return cfg, true
}

// Invalidate drops a stream from the cache (e.g. after a re-registration).
func (r *Registry) Invalidate(streamID string) {
	r.mu.Lock()
	delete(r.cache, streamID)
	r.mu.Unlock()
}

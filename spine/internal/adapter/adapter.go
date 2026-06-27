// Package adapter defines the contract that maps an external, domain-specific
// schema onto the canonical Event Model (design doc §6, §8.1). Each domain (and
// later, each customer) provides an Adapter. The adapter is required to
// populate the fields the reasoning core operates on: type, actors,
// state_delta, and tags.
package adapter

import (
	commentaryv1 "github.com/kunalkushwaha/commentary-studio/spine/internal/pb/commentary/v1"
)

// Adapter maps one raw input record onto a canonical Event.
type Adapter interface {
	// Domain is the domain tag this adapter emits, e.g. "cricket".
	Domain() string

	// Map converts a single raw JSON record (the integrator's schema) into a
	// canonical Event. It returns ok=false to drop a record that isn't
	// commentable (the adapter declares what's relevant).
	Map(raw []byte) (ev *commentaryv1.Event, ok bool, err error)
}

// Registry resolves adapters by domain.
type Registry struct {
	byDomain map[string]Adapter
}

// NewRegistry builds a registry from the given adapters.
func NewRegistry(adapters ...Adapter) *Registry {
	m := make(map[string]Adapter, len(adapters))
	for _, a := range adapters {
		m[a.Domain()] = a
	}
	return &Registry{byDomain: m}
}

// Get returns the adapter for a domain, or nil if none is registered.
func (r *Registry) Get(domain string) Adapter {
	return r.byDomain[domain]
}

// Package significance scores each event's importance in [0,1] (design doc
// §8.4). The score drives whether an event earns a beat, which intelligence
// tier it gets, and how much energy the delivery carries. Phase 0 uses simple
// domain rules with a light contextual modifier; richer context modeling is
// P1-SIG.
package significance

import (
	commentaryv1 "github.com/kunalkushwaha/commentary-studio/spine/internal/pb/commentary/v1"
)

// Scorer assigns significance to events.
type Scorer struct{}

// New returns a scorer.
func New() *Scorer { return &Scorer{} }

// baseByTag is the static importance of an event type/outcome.
var baseByTag = map[string]float64{
	"wicket":   0.85,
	"six":      0.60,
	"four":     0.50,
	"boundary": 0.45, // fallback if four/six not tagged
	"extras":   0.20,
	"dot":      0.10,
}

// Score returns the significance of ev given the current stream state.
// state holds numeric fields like "runs_required" and "wickets".
func (Scorer) Score(ev *commentaryv1.Event, state map[string]float64) float64 {
	// Base score is the most significant recognized tag; if no tag is
	// recognized (e.g. a scoring single), fall back to a generic delivery.
	base := 0.20
	best, found := 0.0, false
	for _, tag := range ev.Tags {
		if b, ok := baseByTag[tag]; ok && (!found || b > best) {
			best, found = b, true
		}
	}
	if found {
		base = best
	}

	// Contextual modifier: a tight run-chase raises the stakes of every ball
	// (design §8.4 — "a wicket at 9 down chasing 3 runs is enormous").
	score := base + chaseModifier(state)

	return clamp01(score)
}

// chaseModifier adds up to +0.15 as a chase tightens (few runs required).
func chaseModifier(state map[string]float64) float64 {
	req, ok := state["runs_required"]
	if !ok || req <= 0 {
		return 0
	}
	switch {
	case req <= 6:
		return 0.15
	case req <= 12:
		return 0.10
	case req <= 24:
		return 0.05
	default:
		return 0
	}
}

func clamp01(f float64) float64 {
	if f < 0 {
		return 0
	}
	if f > 1 {
		return 1
	}
	return f
}

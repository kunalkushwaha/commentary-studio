// Package significance scores each event's importance in [0,1] (design doc
// §8.4). The score is the engine's central dial: it drives whether an event
// earns a beat, which intelligence tier it gets, how much energy the delivery
// carries, and how much latency budget the beat may spend (design §9). Scoring
// is domain rules blended with contextual modifiers, all configurable per
// integrator (P1-SIG).
package significance

import (
	commentaryv1 "github.com/kunalkushwaha/commentary-studio/spine/internal/pb/commentary/v1"
)

// Config tunes scoring per integrator. Zero value -> sensible cricket defaults.
type Config struct {
	BaseByTag    map[string]float64 // outcome -> base score
	GenericBase  float64            // a scoring single / unremarkable delivery
	Chase        bool               // raise stakes as a run-chase tightens
	DeathOvers   bool               // raise stakes in the closing overs
	DeathOversAt float64            // over (e.g. 16.0) at/after which it's "death"
}

// DefaultConfig returns the built-in cricket scoring config.
func DefaultConfig() Config {
	return Config{
		BaseByTag: map[string]float64{
			// cricket
			"wicket":   0.85,
			"six":      0.60,
			"four":     0.50,
			"boundary": 0.45, // fallback if four/six not tagged
			"extras":   0.20,
			"dot":      0.10,
			// football
			"goal":        0.92,
			"penalty":     0.88,
			"red_card":    0.82,
			"save":        0.55,
			"yellow_card": 0.45,
			"shot":        0.45,
			"whistle":     0.60,
			"corner":      0.30,
		},
		GenericBase:  0.20,
		Chase:        true,
		DeathOvers:   true,
		DeathOversAt: 16.0,
	}
}

// Scorer assigns significance to events.
type Scorer struct {
	cfg Config
}

// New returns a scorer with default config.
func New() *Scorer { return &Scorer{cfg: DefaultConfig()} }

// NewWithConfig returns a scorer with a custom config (missing maps/fields fall
// back to defaults).
func NewWithConfig(cfg Config) *Scorer {
	d := DefaultConfig()
	if cfg.BaseByTag == nil {
		cfg.BaseByTag = d.BaseByTag
	}
	if cfg.GenericBase == 0 {
		cfg.GenericBase = d.GenericBase
	}
	if cfg.DeathOversAt == 0 {
		cfg.DeathOversAt = d.DeathOversAt
	}
	return &Scorer{cfg: cfg}
}

// Score returns the significance of ev given the current stream state.
// state holds numeric fields like "runs_required", "wickets", and "over".
func (s *Scorer) Score(ev *commentaryv1.Event, state map[string]float64) float64 {
	// Base score is the most significant recognized tag; if no tag is
	// recognized (e.g. a scoring single), fall back to a generic delivery.
	base := s.cfg.GenericBase
	best, found := 0.0, false
	for _, tag := range ev.Tags {
		if b, ok := s.cfg.BaseByTag[tag]; ok && (!found || b > best) {
			best, found = b, true
		}
	}
	if found {
		base = best
	}

	score := base
	if s.cfg.Chase {
		score += chaseModifier(state)
	}
	if s.cfg.DeathOvers {
		score += deathOversModifier(state, s.cfg.DeathOversAt)
	}
	// Football: late-game minutes raise the stakes (keys off "minute", a no-op
	// for cricket state which has no such field).
	score += lateGameModifier(state)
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

// deathOversModifier adds up to +0.10 in the closing overs, when every ball
// carries more weight.
func deathOversModifier(state map[string]float64, deathAt float64) float64 {
	over, ok := state["over"]
	if !ok || over < deathAt {
		return 0
	}
	// Ramp from +0.04 at the start of death overs toward +0.10 at the very end.
	return 0.04 + 0.06*clamp01((over-deathAt)/4.0)
}

// lateGameModifier adds up to +0.08 in the closing minutes of a football match.
func lateGameModifier(state map[string]float64) float64 {
	minute, ok := state["minute"]
	if !ok || minute < 80 {
		return 0
	}
	return 0.04 + 0.04*clamp01((minute-80)/15.0)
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

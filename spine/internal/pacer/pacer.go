// Package pacer is the commentary planner/pacer (design doc §8.5): it decides
// what to say, when, and how much. Phase 0 implements the core decision — does
// this event earn a beat, and with what energy/tier — and emits a
// GenerationRequest. Priority preemption, barge-in, and lull filler are P1-PACER.
package pacer

import (
	commentaryv1 "github.com/kunalkushwaha/commentary-studio/spine/internal/pb/commentary/v1"
	"github.com/kunalkushwaha/commentary-studio/spine/internal/significance"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// Options configures planning decisions (all overridable per deployment).
type Options struct {
	SignificanceFloor float64 // events below this earn no beat
	PersonaID         string
	Language          string
	// Phase0SingleTier pins every beat to one intelligence tier (Light-AI) for
	// Phase 0. P2 lets significance select across all four tiers.
	Phase0SingleTier bool
}

// Pacer turns scored events into generation requests.
type Pacer struct {
	scorer *significance.Scorer
	opts   Options
}

// New builds a Pacer.
func New(scorer *significance.Scorer, opts Options) *Pacer {
	return &Pacer{scorer: scorer, opts: opts}
}

// Plan scores ev against the current state and, if it clears the floor, builds
// a GenerationRequest carrying the event, the recent window, and the decided
// persona/tier/energy. It returns ok=false when the event earns no beat.
func (p *Pacer) Plan(ev *commentaryv1.Event, state map[string]float64, window []*commentaryv1.Event) (*commentaryv1.GenerationRequest, bool) {
	score := p.scorer.Score(ev, state)
	if score < p.opts.SignificanceFloor {
		return nil, false
	}

	req := &commentaryv1.GenerationRequest{
		RequestId:    "beat:" + ev.EventId,
		StreamId:     ev.StreamId,
		Event:        ev,
		Window:       window,
		PersonaId:    p.opts.PersonaID,
		Language:     p.opts.Language,
		Tier:         p.tierFor(score),
		Energy:       score, // energy tracks significance for Phase 0
		Significance: score,
		Priority:     uint32(score * 100),
		PlayAfterTs:  timestamppb.Now(),
	}
	return req, true
}

// tierFor maps a significance score to an intelligence tier. In Phase 0 every
// beat is Light-AI; the score→tier mapping (the cost/richness dial) lands in P2.
func (p *Pacer) tierFor(score float64) commentaryv1.IntelligenceTier {
	if p.opts.Phase0SingleTier {
		return commentaryv1.IntelligenceTier_INTELLIGENCE_TIER_LIGHT_AI
	}
	switch {
	case score >= 0.70:
		return commentaryv1.IntelligenceTier_INTELLIGENCE_TIER_FULL_LLM
	case score >= 0.45:
		return commentaryv1.IntelligenceTier_INTELLIGENCE_TIER_ANALYTICAL_HISTORICAL
	case score >= 0.25:
		return commentaryv1.IntelligenceTier_INTELLIGENCE_TIER_LIGHT_AI
	default:
		return commentaryv1.IntelligenceTier_INTELLIGENCE_TIER_TEMPLATE
	}
}

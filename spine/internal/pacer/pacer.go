// Package pacer is the commentary planner/pacer (design doc §8.5): it decides
// what to say, when, and how much. Plan() makes the per-event decision (does
// this earn a beat, with what energy/tier); Scheduler enforces real-time pacing
// and preemption so beats don't talk over the live action.
package pacer

import (
	"fmt"
	"time"

	commentaryv1 "github.com/kunalkushwaha/commentary-studio/spine/internal/pb/commentary/v1"
	"github.com/kunalkushwaha/commentary-studio/spine/internal/significance"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// EstimateDuration estimates how long a beat will occupy the channel from its
// significance: marquee moments earn a longer, richer beat (this is also the
// per-event latency-budget dial from design §9). base is the floor; maxExtra is
// the additional time a significance-1.0 beat gets.
func EstimateDuration(significance float64, base, maxExtra time.Duration) time.Duration {
	if significance < 0 {
		significance = 0
	}
	if significance > 1 {
		significance = 1
	}
	return base + time.Duration(float64(maxExtra)*significance)
}

// Options configures planning decisions (all overridable per deployment).
type Options struct {
	SignificanceFloor float64 // events below this earn no beat
	PersonaID         string
	Language          string
	// Phase0SingleTier pins every beat to one intelligence tier (Light-AI) for
	// Phase 0. P2 lets significance select across all four tiers.
	Phase0SingleTier bool
	// Latency budget bounds (the Broadcast 2–8 s default, design §9). The beat's
	// budget interpolates between these by significance.
	LatencyFloorMs uint32
	LatencyCeilMs  uint32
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
		RequestId:       "beat:" + ev.EventId,
		StreamId:        ev.StreamId,
		Event:           ev,
		Window:          window,
		PersonaId:       p.opts.PersonaID,
		Language:        p.opts.Language,
		Tier:            p.tierFor(score),
		Energy:          score, // energy tracks significance for Phase 0
		Significance:    score,
		Priority:        uint32(score * 100),
		PlayAfterTs:     timestamppb.Now(),
		LatencyBudgetMs: p.latencyBudget(score),
	}
	return req, true
}

// latencyBudget interpolates the per-beat budget between the configured floor
// and ceiling by significance (design §9). Falls back to the Broadcast 2–8 s
// band when unset.
func (p *Pacer) latencyBudget(score float64) uint32 {
	floor, ceil := p.opts.LatencyFloorMs, p.opts.LatencyCeilMs
	if floor == 0 {
		floor = 2000
	}
	if ceil <= floor {
		ceil = 8000
	}
	if score < 0 {
		score = 0
	}
	if score > 1 {
		score = 1
	}
	return floor + uint32(float64(ceil-floor)*score)
}

// Filler builds a low-priority "color" beat for a lull, drawn from the current
// state and recent window (design §8.5). It returns ok=false when there's
// nothing to talk about yet (empty window). Filler priority is low so any real
// event beat preempts it.
func (p *Pacer) Filler(streamID string, state map[string]float64, window []*commentaryv1.Event) (*commentaryv1.GenerationRequest, bool) {
	if len(window) == 0 {
		return nil, false
	}
	latest := window[len(window)-1]
	now := timestamppb.Now()
	return &commentaryv1.GenerationRequest{
		RequestId:       fmt.Sprintf("filler:%s:%d", streamID, now.Seconds),
		StreamId:        streamID,
		Event:           latest,
		Window:          window,
		PersonaId:       p.opts.PersonaID,
		Language:        p.opts.Language,
		Tier:            commentaryv1.IntelligenceTier_INTELLIGENCE_TIER_ANALYTICAL_HISTORICAL,
		Energy:          0.3,
		Significance:    0.3,
		Priority:        10, // below event beats so events barge in
		PlayAfterTs:     now,
		LatencyBudgetMs: p.latencyBudget(0.3),
		Filler:          true,
	}, true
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

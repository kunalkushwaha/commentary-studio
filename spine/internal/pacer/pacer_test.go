package pacer

import (
	"testing"

	commentaryv1 "github.com/kunalkushwaha/commentary-studio/spine/internal/pb/commentary/v1"
	"github.com/kunalkushwaha/commentary-studio/spine/internal/significance"
)

func newPacer(floor float64, singleTier bool) *Pacer {
	return New(significance.New(), Options{
		SignificanceFloor: floor,
		PersonaID:         "neutral-en-anchor",
		Language:          "en",
		Phase0SingleTier:  singleTier,
	})
}

func event(id string, tags ...string) *commentaryv1.Event {
	return &commentaryv1.Event{EventId: id, StreamId: "m1", Type: "delivery", Tags: tags}
}

func TestPlan_DropsBelowFloor(t *testing.T) {
	p := newPacer(0.15, true)
	// A dot ball (0.10) is below the 0.15 floor.
	if _, ok := p.Plan(event("b1", "dot"), nil, nil); ok {
		t.Error("dot ball should not earn a beat below the floor")
	}
}

func TestPlan_EmitsRequestForBoundary(t *testing.T) {
	p := newPacer(0.15, true)
	win := []*commentaryv1.Event{event("b0", "dot")}
	req, ok := p.Plan(event("b1", "boundary", "four"), nil, win)
	if !ok {
		t.Fatal("boundary should earn a beat")
	}
	if req.RequestId != "beat:b1" || req.StreamId != "m1" {
		t.Errorf("bad request header: %+v", req)
	}
	if req.PersonaId != "neutral-en-anchor" || req.Language != "en" {
		t.Errorf("persona/language not propagated: %+v", req)
	}
	if req.Event.EventId != "b1" || len(req.Window) != 1 {
		t.Errorf("event/window not carried: event=%v window=%d", req.Event.EventId, len(req.Window))
	}
	if req.Significance <= 0 || req.Energy != req.Significance {
		t.Errorf("energy should track significance: sig=%.2f energy=%.2f", req.Significance, req.Energy)
	}
}

func TestPlan_LatencyBudgetScalesWithSignificance(t *testing.T) {
	p := newPacer(0.15, true)
	dot, _ := p.Plan(event("b1", "dot"), map[string]float64{"runs_required": 5}, nil) // ~0.25
	wkt, _ := p.Plan(event("b2", "wicket"), nil, nil)                                 // 0.85
	if !(wkt.LatencyBudgetMs > dot.LatencyBudgetMs) {
		t.Errorf("marquee beat should get a bigger budget: wicket=%d dot=%d", wkt.LatencyBudgetMs, dot.LatencyBudgetMs)
	}
	// Within the Broadcast 2–8 s band.
	if dot.LatencyBudgetMs < 2000 || wkt.LatencyBudgetMs > 8000 {
		t.Errorf("budgets out of 2000–8000 band: dot=%d wicket=%d", dot.LatencyBudgetMs, wkt.LatencyBudgetMs)
	}
}

func TestPlan_Phase0PinsLightAI(t *testing.T) {
	p := newPacer(0.15, true)
	req, _ := p.Plan(event("b1", "wicket"), nil, nil)
	if req.Tier != commentaryv1.IntelligenceTier_INTELLIGENCE_TIER_LIGHT_AI {
		t.Errorf("phase 0 should pin Light-AI, got %s", req.Tier)
	}
}

func TestFiller_BuildsLowPriorityBeatFromWindow(t *testing.T) {
	p := newPacer(0.15, true)
	window := []*commentaryv1.Event{event("b1", "dot"), event("b2", "four")}
	req, ok := p.Filler("m1", map[string]float64{"team_score": 142}, window)
	if !ok {
		t.Fatal("filler should build a beat when the window is non-empty")
	}
	if !req.Filler {
		t.Error("filler flag not set")
	}
	if req.Priority >= 50 {
		t.Errorf("filler priority should be low (events preempt it), got %d", req.Priority)
	}
	if req.Event.EventId != "b2" {
		t.Errorf("filler should use the latest window event, got %s", req.Event.EventId)
	}
}

func TestFiller_EmptyWindowNoBeat(t *testing.T) {
	p := newPacer(0.15, true)
	if _, ok := p.Filler("m1", nil, nil); ok {
		t.Error("no filler when there's nothing to talk about")
	}
}

func TestPlan_TieredMappingWhenEnabled(t *testing.T) {
	p := newPacer(0.15, false)
	req, _ := p.Plan(event("b1", "wicket"), nil, nil) // 0.85 -> full LLM
	if req.Tier != commentaryv1.IntelligenceTier_INTELLIGENCE_TIER_FULL_LLM {
		t.Errorf("high significance should map to FULL_LLM, got %s", req.Tier)
	}
}

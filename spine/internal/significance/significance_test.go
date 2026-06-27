package significance

import (
	"testing"

	commentaryv1 "github.com/kunalkushwaha/commentary-studio/spine/internal/pb/commentary/v1"
)

func ev(tags ...string) *commentaryv1.Event {
	return &commentaryv1.Event{Tags: tags}
}

func TestScore_Ordering(t *testing.T) {
	s := New()
	none := map[string]float64{}
	wicket := s.Score(ev("wicket"), none)
	six := s.Score(ev("boundary", "six"), none)
	four := s.Score(ev("boundary", "four"), none)
	dot := s.Score(ev("dot"), none)

	if !(wicket > six && six > four && four > dot) {
		t.Errorf("expected wicket>six>four>dot, got %.2f %.2f %.2f %.2f", wicket, six, four, dot)
	}
	if dot < 0 || wicket > 1 {
		t.Errorf("scores out of [0,1]: dot=%.2f wicket=%.2f", dot, wicket)
	}
}

func TestScore_ChaseRaisesStakes(t *testing.T) {
	s := New()
	loose := s.Score(ev("four"), map[string]float64{"runs_required": 80})
	tight := s.Score(ev("four"), map[string]float64{"runs_required": 4})
	if !(tight > loose) {
		t.Errorf("tight chase should score higher: tight=%.2f loose=%.2f", tight, loose)
	}
}

func TestScore_ClampedAtOne(t *testing.T) {
	s := New()
	got := s.Score(ev("wicket"), map[string]float64{"runs_required": 3})
	if got > 1.0 {
		t.Errorf("score must clamp to 1.0, got %.2f", got)
	}
}

func TestScore_DeathOversRaiseStakes(t *testing.T) {
	s := New()
	early := s.Score(ev("four"), map[string]float64{"over": 8.0})
	death := s.Score(ev("four"), map[string]float64{"over": 19.0})
	if !(death > early) {
		t.Errorf("death overs should score higher: death=%.2f early=%.2f", death, early)
	}
}

func TestScore_ConfigurableWeightsAndToggles(t *testing.T) {
	// Disable modifiers and override the four weight.
	s := NewWithConfig(Config{
		BaseByTag:  map[string]float64{"four": 0.9},
		Chase:      false,
		DeathOvers: false,
	})
	got := s.Score(ev("four"), map[string]float64{"runs_required": 3, "over": 19})
	if got != 0.9 {
		t.Errorf("custom weight w/ modifiers off = %.2f, want 0.90", got)
	}
}

func TestNewWithConfig_FillsDefaults(t *testing.T) {
	// Empty config still scores known tags via default weights.
	s := NewWithConfig(Config{Chase: true})
	if s.Score(ev("wicket"), nil) < 0.8 {
		t.Error("default wicket weight should apply when BaseByTag omitted")
	}
}

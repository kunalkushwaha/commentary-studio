package pacer

import (
	"testing"
	"time"
)

func TestScheduler_EmitsWhenFree(t *testing.T) {
	s := NewScheduler(500*time.Millisecond, 20)
	now := time.Now()
	if d := s.Submit("m1", 50, 3*time.Second, now); d != Emit {
		t.Errorf("first beat = %v, want emit", d)
	}
}

func TestScheduler_DropsLowPriorityCollision(t *testing.T) {
	s := NewScheduler(500*time.Millisecond, 20)
	now := time.Now()
	s.Submit("m1", 50, 3*time.Second, now) // on air until ~now+3.5s
	// A dot ball 1s later, lower priority, should be dropped (don't talk over).
	if d := s.Submit("m1", 20, 3*time.Second, now.Add(1*time.Second)); d != Drop {
		t.Errorf("colliding low-priority beat = %v, want drop", d)
	}
}

func TestScheduler_HighPriorityPreempts(t *testing.T) {
	s := NewScheduler(500*time.Millisecond, 20)
	now := time.Now()
	s.Submit("m1", 50, 3*time.Second, now) // filler-ish, on air
	// A wicket 1s later (priority 95) barges in.
	if d := s.Submit("m1", 95, 3*time.Second, now.Add(1*time.Second)); d != Preempt {
		t.Errorf("high-priority beat = %v, want preempt", d)
	}
}

func TestScheduler_EmitsAfterPreviousFinishes(t *testing.T) {
	s := NewScheduler(500*time.Millisecond, 20)
	now := time.Now()
	s.Submit("m1", 50, 3*time.Second, now)
	// After the beat + gap (3.5s), the channel is free again.
	if d := s.Submit("m1", 30, 3*time.Second, now.Add(4*time.Second)); d != Emit {
		t.Errorf("beat after channel freed = %v, want emit", d)
	}
}

func TestScheduler_StreamsIndependent(t *testing.T) {
	s := NewScheduler(500*time.Millisecond, 20)
	now := time.Now()
	s.Submit("m1", 80, 3*time.Second, now)
	// A different match is unaffected by m1 being on air.
	if d := s.Submit("m2", 20, 3*time.Second, now.Add(500*time.Millisecond)); d != Emit {
		t.Errorf("other stream = %v, want emit", d)
	}
}

func TestScheduler_EqualPriorityDoesNotPreempt(t *testing.T) {
	s := NewScheduler(500*time.Millisecond, 20)
	now := time.Now()
	s.Submit("m1", 60, 3*time.Second, now)
	// Same priority, within margin -> drop (no thrashing on equal beats).
	if d := s.Submit("m1", 60, 3*time.Second, now.Add(time.Second)); d != Drop {
		t.Errorf("equal-priority collision = %v, want drop", d)
	}
}

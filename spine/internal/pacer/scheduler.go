package pacer

import (
	"sync"
	"time"
)

// Decision is what the scheduler decides to do with a candidate beat.
type Decision int

const (
	// Emit the beat now — the channel is free.
	Emit Decision = iota
	// Preempt the in-progress beat (barge-in) because this one is far more
	// important — a goal interrupts filler (design §8.5).
	Preempt
	// Drop the beat — the channel is busy with something at least as important,
	// and talking over the next moment would feel unnatural.
	Drop
)

func (d Decision) String() string {
	switch d {
	case Emit:
		return "emit"
	case Preempt:
		return "preempt"
	default:
		return "drop"
	}
}

// Scheduler enforces real-time pacing per stream: it tracks what is currently
// "on air" (its priority and when it finishes) and decides whether a new beat
// can speak now, must barge in, or should be dropped so we don't talk over the
// live action. Time is injected so the logic is deterministically testable.
type Scheduler struct {
	minGap        time.Duration // breathing room between beats
	preemptMargin uint32        // how much more important a beat must be to barge in

	mu     sync.Mutex
	active map[string]slot // per stream
}

type slot struct {
	priority uint32
	endsAt   time.Time
}

// NewScheduler builds a Scheduler. minGap is the silence left after a beat;
// preemptMargin is the priority gap required to interrupt an in-progress beat.
func NewScheduler(minGap time.Duration, preemptMargin uint32) *Scheduler {
	return &Scheduler{minGap: minGap, preemptMargin: preemptMargin, active: map[string]slot{}}
}

// Submit decides what to do with a candidate beat of the given priority and
// estimated spoken duration at time now, and records the resulting channel
// state. estDuration is how long the beat is expected to occupy the channel.
func (s *Scheduler) Submit(streamID string, priority uint32, estDuration time.Duration, now time.Time) Decision {
	s.mu.Lock()
	defer s.mu.Unlock()

	cur, busy := s.active[streamID]
	busy = busy && now.Before(cur.endsAt)

	if !busy {
		s.active[streamID] = slot{priority: priority, endsAt: now.Add(estDuration + s.minGap)}
		return Emit
	}

	// Channel busy: only a clearly-more-important beat barges in.
	if priority >= cur.priority+s.preemptMargin {
		s.active[streamID] = slot{priority: priority, endsAt: now.Add(estDuration + s.minGap)}
		return Preempt
	}
	return Drop
}

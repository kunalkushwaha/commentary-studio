package delivery

import (
	"testing"

	commentaryv1 "github.com/kunalkushwaha/commentary-studio/spine/internal/pb/commentary/v1"
)

func TestHub_RoutesByStream(t *testing.T) {
	h := NewHub(0)
	_, a, unsubA := h.Subscribe("m1")
	defer unsubA()
	_, b, unsubB := h.Subscribe("m2")
	defer unsubB()

	h.Broadcast(&commentaryv1.Beat{BeatId: "x", StreamId: "m1", Text: "Four!"})

	select {
	case beat := <-a:
		if beat.BeatId != "x" {
			t.Errorf("got %q, want x", beat.BeatId)
		}
	default:
		t.Error("subscriber a (m1) received nothing")
	}
	select {
	case <-b:
		t.Error("subscriber b (m2) should not receive m1's beat")
	default:
	}
}

func TestHub_UnsubscribeStopsDelivery(t *testing.T) {
	h := NewHub(0)
	_, ch, unsub := h.Subscribe("m1")
	if h.SubscriberCount("m1") != 1 {
		t.Fatalf("count = %d, want 1", h.SubscriberCount("m1"))
	}
	unsub()
	if h.SubscriberCount("m1") != 0 {
		t.Errorf("count after unsub = %d, want 0", h.SubscriberCount("m1"))
	}
	if _, open := <-ch; open {
		t.Error("channel should be closed after unsubscribe")
	}
}

func TestHub_ReplaysBacklogToLateSubscriber(t *testing.T) {
	h := NewHub(3)
	// Beats arrive before anyone is connected.
	for _, id := range []string{"b1", "b2", "b3", "b4"} {
		h.Broadcast(&commentaryv1.Beat{BeatId: id, StreamId: "m1"})
	}
	backlog, _, unsub := h.Subscribe("m1")
	defer unsub()
	// Only the last 3 are retained, oldest-first.
	if len(backlog) != 3 || backlog[0].BeatId != "b2" || backlog[2].BeatId != "b4" {
		t.Errorf("backlog = %v, want [b2 b3 b4]", ids(backlog))
	}
}

func ids(beats []*commentaryv1.Beat) []string {
	out := make([]string, len(beats))
	for i, b := range beats {
		out[i] = b.BeatId
	}
	return out
}

func TestHub_SlowSubscriberDropsNotBlocks(t *testing.T) {
	h := NewHub(0)
	_, _, unsub := h.Subscribe("m1") // never drained
	defer unsub()
	// Far more than the 32 buffer; must not block.
	for i := 0; i < 1000; i++ {
		h.Broadcast(&commentaryv1.Beat{BeatId: "b", StreamId: "m1"})
	}
}

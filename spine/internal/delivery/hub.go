// Package delivery streams rendered beats (text + audio refs) to subscribers
// over SSE (design doc §8.9). Text is the leading edge; the audio_ref points at
// object storage and the SDK aligns playback. A Hub fans rendered beats out to
// the clients subscribed to each stream.
package delivery

import (
	"sync"

	commentaryv1 "github.com/kunalkushwaha/commentary-studio/spine/internal/pb/commentary/v1"
)

// Hub tracks subscribers per stream_id and broadcasts beats to them. It also
// keeps a small per-stream ring of recent beats so a client that connects mid-
// or post-match catches up instead of hearing silence (important for the demo
// and for reconnects).
type Hub struct {
	mu      sync.RWMutex
	nextID  int
	subs    map[string]map[int]chan *commentaryv1.Beat // streamID -> subID -> chan
	recent  map[string][]*commentaryv1.Beat            // streamID -> recent beats
	backlog int                                        // recent beats kept per stream
}

// NewHub builds a Hub that replays the last `backlog` beats to new subscribers.
func NewHub(backlog int) *Hub {
	if backlog < 0 {
		backlog = 0
	}
	return &Hub{
		subs:    make(map[string]map[int]chan *commentaryv1.Beat),
		recent:  make(map[string][]*commentaryv1.Beat),
		backlog: backlog,
	}
}

// Subscribe registers a subscriber for streamID and returns the recent-beat
// backlog (oldest-first, for catch-up), its live channel, and an unsubscribe
// func. The channel is buffered so a slow client doesn't block the broadcaster;
// if it fills, beats for that client are dropped (latest-wins).
func (h *Hub) Subscribe(streamID string) ([]*commentaryv1.Beat, <-chan *commentaryv1.Beat, func()) {
	h.mu.Lock()
	defer h.mu.Unlock()

	id := h.nextID
	h.nextID++
	ch := make(chan *commentaryv1.Beat, 64)
	if h.subs[streamID] == nil {
		h.subs[streamID] = make(map[int]chan *commentaryv1.Beat)
	}
	h.subs[streamID][id] = ch

	backlog := append([]*commentaryv1.Beat(nil), h.recent[streamID]...)

	unsub := func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if m := h.subs[streamID]; m != nil {
			if c, ok := m[id]; ok {
				close(c)
				delete(m, id)
			}
			if len(m) == 0 {
				delete(h.subs, streamID)
			}
		}
	}
	return backlog, ch, unsub
}

// Broadcast sends beat to every subscriber of its stream and records it in the
// recent ring for catch-up. Full channels are skipped rather than blocking.
func (h *Hub) Broadcast(beat *commentaryv1.Beat) {
	h.mu.Lock()
	if h.backlog > 0 {
		r := append(h.recent[beat.StreamId], beat)
		if len(r) > h.backlog {
			r = r[len(r)-h.backlog:]
		}
		h.recent[beat.StreamId] = r
	}
	subs := make([]chan *commentaryv1.Beat, 0, len(h.subs[beat.StreamId]))
	for _, ch := range h.subs[beat.StreamId] {
		subs = append(subs, ch)
	}
	h.mu.Unlock()

	for _, ch := range subs {
		select {
		case ch <- beat:
		default: // drop for a slow subscriber
		}
	}
}

// SubscriberCount returns the number of live subscribers for a stream (test aid).
func (h *Hub) SubscriberCount(streamID string) int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.subs[streamID])
}

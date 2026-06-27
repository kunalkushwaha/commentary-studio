// Package delivery streams rendered beats (text + audio refs) to subscribers
// over SSE (design doc §8.9). Text is the leading edge; the audio_ref points at
// object storage and the SDK aligns playback. A Hub fans rendered beats out to
// the clients subscribed to each stream.
package delivery

import (
	"sync"

	commentaryv1 "github.com/kunalkushwaha/commentary-studio/spine/internal/pb/commentary/v1"
)

// Hub tracks subscribers per stream_id and broadcasts beats to them.
type Hub struct {
	mu     sync.RWMutex
	nextID int
	subs   map[string]map[int]chan *commentaryv1.Beat // streamID -> subID -> chan
}

// NewHub builds an empty Hub.
func NewHub() *Hub {
	return &Hub{subs: make(map[string]map[int]chan *commentaryv1.Beat)}
}

// Subscribe registers a subscriber for streamID and returns its channel and an
// unsubscribe func. The channel is buffered so a slow client doesn't block the
// broadcaster; if it fills, beats for that client are dropped (latest-wins
// delivery is acceptable for live commentary).
func (h *Hub) Subscribe(streamID string) (<-chan *commentaryv1.Beat, func()) {
	h.mu.Lock()
	defer h.mu.Unlock()

	id := h.nextID
	h.nextID++
	ch := make(chan *commentaryv1.Beat, 32)
	if h.subs[streamID] == nil {
		h.subs[streamID] = make(map[int]chan *commentaryv1.Beat)
	}
	h.subs[streamID][id] = ch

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
	return ch, unsub
}

// Broadcast sends beat to every subscriber of its stream. Full channels are
// skipped rather than blocking the consumer loop.
func (h *Hub) Broadcast(beat *commentaryv1.Beat) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, ch := range h.subs[beat.StreamId] {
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

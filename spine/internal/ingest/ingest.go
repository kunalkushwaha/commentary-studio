// Package ingest reads raw external records, maps them to canonical Events via
// an adapter, validates and deduplicates them, and publishes them to the
// `cs.events` topic keyed by stream_id (design doc §8.1).
package ingest

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/kunalkushwaha/commentary-studio/spine/internal/adapter"
	commentaryv1 "github.com/kunalkushwaha/commentary-studio/spine/internal/pb/commentary/v1"
	"google.golang.org/protobuf/proto"
)

// Publisher publishes a protobuf message to a topic keyed by stream_id.
// *busio.Producer satisfies this; tests use a fake.
type Publisher interface {
	Publish(ctx context.Context, topic, key string, msg proto.Message) error
}

// Ingestor maps + validates + dedups raw records into canonical Events.
type Ingestor struct {
	ad    adapter.Adapter
	prod  Publisher
	topic string

	// Delay between records when replaying, to mimic real-time cadence
	// (0 = as fast as possible).
	Delay time.Duration

	mu   sync.Mutex
	seen map[string]struct{} // event_id dedup (in-memory for Phase 0)

	// Stats, useful for the replay summary.
	Mapped  int
	Dropped int
	Dupes   int
	Invalid int
}

// New builds an Ingestor.
func New(ad adapter.Adapter, prod Publisher, topic string) *Ingestor {
	return &Ingestor{ad: ad, prod: prod, topic: topic, seen: make(map[string]struct{})}
}

// ProcessRecord maps one raw record and, if valid+new, publishes it. It returns
// the produced Event (or nil if dropped/duplicate) so callers can inspect it.
func (in *Ingestor) ProcessRecord(ctx context.Context, raw []byte) (*commentaryv1.Event, error) {
	ev, ok, err := in.ad.Map(raw)
	if err != nil {
		in.Invalid++
		return nil, err
	}
	if !ok {
		in.Dropped++
		return nil, nil
	}
	if err := validate(ev); err != nil {
		in.Invalid++
		return nil, err
	}
	if in.isDuplicate(ev.EventId) {
		in.Dupes++
		return nil, nil
	}
	if err := in.prod.Publish(ctx, in.topic, ev.StreamId, ev); err != nil {
		return nil, err
	}
	in.Mapped++
	return ev, nil
}

// ProcessJSONL reads newline-delimited JSON records from r and processes each.
// A bad line is reported but does not stop the stream (replays are messy).
func (in *Ingestor) ProcessJSONL(ctx context.Context, r io.Reader, onError func(line int, err error)) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	line := 0
	for sc.Scan() {
		line++
		b := sc.Bytes()
		if len(b) == 0 {
			continue
		}
		// Copy: Publish encodes synchronously but the scanner reuses its buffer.
		rec := make([]byte, len(b))
		copy(rec, b)
		if _, err := in.ProcessRecord(ctx, rec); err != nil && onError != nil {
			onError(line, err)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if in.Delay > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(in.Delay):
			}
		}
	}
	return sc.Err()
}

func (in *Ingestor) isDuplicate(id string) bool {
	in.mu.Lock()
	defer in.mu.Unlock()
	if _, ok := in.seen[id]; ok {
		return true
	}
	in.seen[id] = struct{}{}
	return false
}

// validate enforces the minimum the reasoning core relies on (design §8.1).
func validate(ev *commentaryv1.Event) error {
	switch {
	case ev.EventId == "":
		return fmt.Errorf("validate: missing event_id")
	case ev.StreamId == "":
		return fmt.Errorf("validate: missing stream_id")
	case ev.Type == "":
		return fmt.Errorf("validate: missing type")
	}
	return nil
}

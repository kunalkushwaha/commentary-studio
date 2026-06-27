// Package state maintains the live, structured match state per stream plus a
// rolling window of recent events (design doc §8.3) — the memory the planner
// reads to avoid repetition and build narrative. Backed by Redis (fast,
// ephemeral, snapshot-able) so the spine stays stateless and crash-recoverable.
package state

import (
	"context"
	"fmt"
	"time"

	commentaryv1 "github.com/kunalkushwaha/commentary-studio/spine/internal/pb/commentary/v1"
	"github.com/redis/go-redis/v9"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"
)

// Engine reads/writes per-stream state and the recent-event window in Redis.
type Engine struct {
	rdb    redis.Cmdable
	window int           // max events kept per stream
	ttl    time.Duration // expiry for hot keys
}

// New builds an Engine connected to addr.
func New(addr string, window int) (*Engine, error) {
	rdb := redis.NewClient(&redis.Options{Addr: addr})
	if err := rdb.Ping(context.Background()).Err(); err != nil {
		return nil, fmt.Errorf("state: redis ping: %w", err)
	}
	return NewWithClient(rdb, window), nil
}

// NewWithClient wraps an existing Redis client (used in tests with miniredis).
func NewWithClient(rdb redis.Cmdable, window int) *Engine {
	return &Engine{rdb: rdb, window: window, ttl: 6 * time.Hour}
}

// Snapshot is the running state of a stream plus its recent events.
type Snapshot struct {
	StreamID string
	State    map[string]float64 // numeric fields, e.g. team_score, wickets, runs_required
	Window   []*commentaryv1.Event
}

// Apply folds an event into the stream's state and appends it to the rolling
// window, returning the post-apply snapshot. State fields are taken from the
// event's state_delta (cricket carries absolute values, so latest wins).
func (e *Engine) Apply(ctx context.Context, ev *commentaryv1.Event) (*Snapshot, error) {
	stateKey := "stream:" + ev.StreamId + ":state"
	winKey := "stream:" + ev.StreamId + ":window"

	// Merge numeric state_delta fields into the state hash.
	if ev.StateDelta != nil {
		fields := map[string]any{}
		for k, v := range ev.StateDelta.Fields {
			if n, ok := v.Kind.(*structpb.Value_NumberValue); ok {
				fields[k] = n.NumberValue
			}
		}
		if len(fields) > 0 {
			if err := e.rdb.HSet(ctx, stateKey, fields).Err(); err != nil {
				return nil, fmt.Errorf("state: hset: %w", err)
			}
		}
	}

	// Append the event to the window (most-recent-first), then trim.
	b, err := proto.Marshal(ev)
	if err != nil {
		return nil, fmt.Errorf("state: marshal event: %w", err)
	}
	if err := e.rdb.LPush(ctx, winKey, b).Err(); err != nil {
		return nil, fmt.Errorf("state: lpush: %w", err)
	}
	if err := e.rdb.LTrim(ctx, winKey, 0, int64(e.window-1)).Err(); err != nil {
		return nil, fmt.Errorf("state: ltrim: %w", err)
	}

	// Refresh TTL on the hot keys.
	e.rdb.Expire(ctx, stateKey, e.ttl)
	e.rdb.Expire(ctx, winKey, e.ttl)

	return e.Get(ctx, ev.StreamId)
}

// Get returns the current snapshot for a stream.
func (e *Engine) Get(ctx context.Context, streamID string) (*Snapshot, error) {
	stateKey := "stream:" + streamID + ":state"
	winKey := "stream:" + streamID + ":window"

	raw, err := e.rdb.HGetAll(ctx, stateKey).Result()
	if err != nil {
		return nil, fmt.Errorf("state: hgetall: %w", err)
	}
	st := make(map[string]float64, len(raw))
	for k, v := range raw {
		var f float64
		fmt.Sscanf(v, "%g", &f)
		st[k] = f
	}

	// Window is stored most-recent-first; return oldest-first for narrative.
	items, err := e.rdb.LRange(ctx, winKey, 0, int64(e.window-1)).Result()
	if err != nil {
		return nil, fmt.Errorf("state: lrange: %w", err)
	}
	win := make([]*commentaryv1.Event, 0, len(items))
	for i := len(items) - 1; i >= 0; i-- {
		ev := &commentaryv1.Event{}
		if err := proto.Unmarshal([]byte(items[i]), ev); err != nil {
			return nil, fmt.Errorf("state: unmarshal window event: %w", err)
		}
		win = append(win, ev)
	}

	return &Snapshot{StreamID: streamID, State: st, Window: win}, nil
}

// Close releases the Redis client if it owns one.
func (e *Engine) Close() error {
	if c, ok := e.rdb.(*redis.Client); ok {
		return c.Close()
	}
	return nil
}

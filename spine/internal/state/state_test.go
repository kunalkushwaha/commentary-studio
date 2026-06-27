package state

import (
	"context"
	"testing"

	"github.com/alicebob/miniredis/v2"
	commentaryv1 "github.com/kunalkushwaha/commentary-studio/spine/internal/pb/commentary/v1"
	"github.com/redis/go-redis/v9"
	"google.golang.org/protobuf/types/known/structpb"
)

func newTestEngine(t *testing.T, window int) *Engine {
	t.Helper()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("miniredis: %v", err)
	}
	t.Cleanup(mr.Close)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	return NewWithClient(rdb, window)
}

func ball(stream, id string, score, wickets, req float64, tags ...string) *commentaryv1.Event {
	delta, _ := structpb.NewStruct(map[string]any{
		"team_score":    score,
		"wickets":       wickets,
		"runs_required": req,
	})
	return &commentaryv1.Event{
		EventId: id, StreamId: stream, Domain: "cricket", Type: "delivery",
		StateDelta: delta, Tags: tags,
	}
}

func TestApply_StateAndWindow(t *testing.T) {
	e := newTestEngine(t, 3)
	ctx := context.Background()

	_, _ = e.Apply(ctx, ball("m1", "b1", 139, 3, 11))
	_, _ = e.Apply(ctx, ball("m1", "b2", 143, 3, 7, "boundary", "four"))
	snap, err := e.Apply(ctx, ball("m1", "b3", 143, 4, 7, "wicket"))
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}

	// Latest absolute state wins.
	if snap.State["team_score"] != 143 || snap.State["wickets"] != 4 || snap.State["runs_required"] != 7 {
		t.Errorf("state = %+v, want score 143 wkts 4 req 7", snap.State)
	}
	// Window is oldest-first.
	if len(snap.Window) != 3 || snap.Window[0].EventId != "b1" || snap.Window[2].EventId != "b3" {
		t.Errorf("window order wrong: %v", ids(snap.Window))
	}
}

func TestApply_WindowTrim(t *testing.T) {
	e := newTestEngine(t, 2)
	ctx := context.Background()
	_, _ = e.Apply(ctx, ball("m1", "b1", 1, 0, 0))
	_, _ = e.Apply(ctx, ball("m1", "b2", 2, 0, 0))
	snap, _ := e.Apply(ctx, ball("m1", "b3", 3, 0, 0))

	if len(snap.Window) != 2 {
		t.Fatalf("window len = %d, want 2 (trimmed)", len(snap.Window))
	}
	if snap.Window[0].EventId != "b2" || snap.Window[1].EventId != "b3" {
		t.Errorf("expected newest 2 [b2,b3], got %v", ids(snap.Window))
	}
}

func TestApply_StreamsIsolated(t *testing.T) {
	e := newTestEngine(t, 5)
	ctx := context.Background()
	_, _ = e.Apply(ctx, ball("m1", "a", 50, 1, 0))
	_, _ = e.Apply(ctx, ball("m2", "b", 99, 9, 0))

	s1, _ := e.Get(ctx, "m1")
	s2, _ := e.Get(ctx, "m2")
	if s1.State["team_score"] != 50 || s2.State["team_score"] != 99 {
		t.Errorf("streams leaked: m1=%v m2=%v", s1.State, s2.State)
	}
}

func ids(evs []*commentaryv1.Event) []string {
	out := make([]string, len(evs))
	for i, e := range evs {
		out[i] = e.EventId
	}
	return out
}

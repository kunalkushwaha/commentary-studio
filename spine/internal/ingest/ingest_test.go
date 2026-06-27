package ingest

import (
	"context"
	"strings"
	"testing"

	"github.com/kunalkushwaha/commentary-studio/spine/internal/adapter"
	commentaryv1 "github.com/kunalkushwaha/commentary-studio/spine/internal/pb/commentary/v1"
	"google.golang.org/protobuf/proto"
)

// fakePub records what was published.
type fakePub struct {
	keys   []string
	events []*commentaryv1.Event
}

func (f *fakePub) Publish(_ context.Context, _, key string, msg proto.Message) error {
	f.keys = append(f.keys, key)
	f.events = append(f.events, msg.(*commentaryv1.Event))
	return nil
}

func TestIngest_DedupAndKeying(t *testing.T) {
	pub := &fakePub{}
	in := New(adapter.NewCricketAdapter(), pub, "cs.events")

	// Two distinct balls + a duplicate of the first.
	jsonl := strings.Join([]string{
		`{"match_id":"m1","inning":1,"over":18,"ball":4,"batter":"V Kohli","bowler":"J Bumrah","runs_batter":4,"team":"RCB","team_score":142,"team_wickets":3}`,
		`{"match_id":"m1","inning":1,"over":18,"ball":5,"batter":"V Kohli","bowler":"J Bumrah","runs_batter":0,"team":"RCB","team_score":142,"team_wickets":3}`,
		`{"match_id":"m1","inning":1,"over":18,"ball":4,"batter":"V Kohli","bowler":"J Bumrah","runs_batter":4,"team":"RCB","team_score":142,"team_wickets":3}`,
	}, "\n")

	if err := in.ProcessJSONL(context.Background(), strings.NewReader(jsonl), nil); err != nil {
		t.Fatalf("ProcessJSONL: %v", err)
	}
	if in.Mapped != 2 {
		t.Errorf("mapped = %d, want 2", in.Mapped)
	}
	if in.Dupes != 1 {
		t.Errorf("dupes = %d, want 1", in.Dupes)
	}
	if len(pub.events) != 2 {
		t.Fatalf("published %d events, want 2", len(pub.events))
	}
	// All keyed by stream_id for per-match ordering.
	for _, k := range pub.keys {
		if k != "m1" {
			t.Errorf("key = %q, want m1 (stream_id)", k)
		}
	}
}

func TestIngest_InvalidLineDoesNotStop(t *testing.T) {
	pub := &fakePub{}
	in := New(adapter.NewCricketAdapter(), pub, "cs.events")
	jsonl := strings.Join([]string{
		`garbage`,
		`{"match_id":"m1","inning":1,"over":1,"ball":1,"batter":"A","bowler":"B","runs_batter":1,"team":"X","team_score":1,"team_wickets":0}`,
	}, "\n")

	var errLines int
	err := in.ProcessJSONL(context.Background(), strings.NewReader(jsonl), func(int, error) { errLines++ })
	if err != nil {
		t.Fatalf("ProcessJSONL returned error: %v", err)
	}
	if errLines != 1 {
		t.Errorf("error callbacks = %d, want 1", errLines)
	}
	if in.Mapped != 1 {
		t.Errorf("mapped = %d, want 1 (stream continues past bad line)", in.Mapped)
	}
}

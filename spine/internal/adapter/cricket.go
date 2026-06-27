package adapter

import (
	"encoding/json"
	"fmt"
	"time"

	commentaryv1 "github.com/kunalkushwaha/commentary-studio/spine/internal/pb/commentary/v1"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// rawCricketBall is the integrator's ball-by-ball schema (a simplified
// cricsheet-like shape). The cricket adapter maps this onto the Event Model.
type rawCricketBall struct {
	MatchID     string `json:"match_id"`
	Inning      int    `json:"inning"`
	Over        int    `json:"over"`
	Ball        int    `json:"ball"`
	Batter      string `json:"batter"`
	Bowler      string `json:"bowler"`
	RunsBatter  int    `json:"runs_batter"`
	RunsExtras  int    `json:"runs_extras"`
	Wicket      string `json:"wicket"` // "" if no wicket, else kind e.g. "bowled"
	Shot        string `json:"shot"`   // optional, e.g. "cover-drive"
	Team        string `json:"team"`
	TeamScore   int    `json:"team_score"`   // running team total after this ball
	TeamWickets int    `json:"team_wickets"` // running wickets after this ball
	Timestamp   string `json:"timestamp"`    // RFC3339; optional
	Target      *int   `json:"target"`       // optional chase target
}

// CricketAdapter maps the cricket ball-by-ball schema to canonical Events.
type CricketAdapter struct{}

// NewCricketAdapter returns a cricket adapter.
func NewCricketAdapter() *CricketAdapter { return &CricketAdapter{} }

// Domain implements Adapter.
func (CricketAdapter) Domain() string { return "cricket" }

// Map implements Adapter.
func (CricketAdapter) Map(raw []byte) (*commentaryv1.Event, bool, error) {
	var b rawCricketBall
	if err := json.Unmarshal(raw, &b); err != nil {
		return nil, false, fmt.Errorf("cricket adapter: bad record: %w", err)
	}
	if b.MatchID == "" {
		return nil, false, fmt.Errorf("cricket adapter: missing match_id")
	}

	// Deterministic event_id so re-delivery of the same ball dedups cleanly.
	eventID := fmt.Sprintf("%s:%d:%d.%d", b.MatchID, b.Inning, b.Over, b.Ball)

	ts := timestamppb.Now()
	if b.Timestamp != "" {
		if t, err := time.Parse(time.RFC3339, b.Timestamp); err == nil {
			ts = timestamppb.New(t)
		}
	}

	evType := "delivery"
	if b.Wicket != "" {
		evType = "wicket"
	}

	// overFloat encodes "over.ball" the way cricket scoreboards read, e.g. 18.4.
	overFloat := float64(b.Over) + float64(b.Ball)/10.0

	payload, err := structpb.NewStruct(map[string]any{
		"runs_batter": float64(b.RunsBatter),
		"runs_extras": float64(b.RunsExtras),
		"shot":        b.Shot,
		"wicket_kind": b.Wicket,
		"inning":      float64(b.Inning),
	})
	if err != nil {
		return nil, false, fmt.Errorf("cricket adapter: payload: %w", err)
	}

	deltaFields := map[string]any{
		"team":       b.Team,
		"team_score": float64(b.TeamScore),
		"wickets":    float64(b.TeamWickets),
		"over":       overFloat,
	}
	if b.Target != nil {
		deltaFields["target"] = float64(*b.Target)
		deltaFields["runs_required"] = float64(*b.Target - b.TeamScore)
	}
	stateDelta, err := structpb.NewStruct(deltaFields)
	if err != nil {
		return nil, false, fmt.Errorf("cricket adapter: state_delta: %w", err)
	}

	ev := &commentaryv1.Event{
		EventId:  eventID,
		StreamId: b.MatchID,
		Domain:   "cricket",
		Ts:       ts,
		Type:     evType,
		Actors: []*commentaryv1.Actor{
			{Id: actorID(b.Batter), Role: "batter", DisplayName: b.Batter},
			{Id: actorID(b.Bowler), Role: "bowler", DisplayName: b.Bowler},
		},
		Payload:    payload,
		StateDelta: stateDelta,
		Tags:       cricketTags(b),
	}
	return ev, true, nil
}

// cricketTags derives the labels the reasoning core keys off.
func cricketTags(b rawCricketBall) []string {
	var tags []string
	switch {
	case b.Wicket != "":
		tags = append(tags, "wicket")
	case b.RunsBatter == 6:
		tags = append(tags, "boundary", "six")
	case b.RunsBatter == 4:
		tags = append(tags, "boundary", "four")
	case b.RunsBatter == 0 && b.RunsExtras == 0:
		tags = append(tags, "dot")
	}
	if b.RunsExtras > 0 {
		tags = append(tags, "extras")
	}
	return tags
}

// actorID makes a stable-ish id from a display name (good enough for Phase 0).
func actorID(name string) string {
	id := make([]rune, 0, len(name))
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			id = append(id, r)
		case r >= 'A' && r <= 'Z':
			id = append(id, r+('a'-'A'))
		case r == ' ' || r == '-' || r == '.':
			id = append(id, '_')
		}
	}
	return "p_" + string(id)
}

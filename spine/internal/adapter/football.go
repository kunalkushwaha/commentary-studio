package adapter

import (
	"encoding/json"
	"fmt"
	"time"

	commentaryv1 "github.com/kunalkushwaha/commentary-studio/spine/internal/pb/commentary/v1"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// rawFootballEvent is the integrator's football event schema. The football
// adapter maps it onto the same canonical Event Model the cricket adapter uses
// — demonstrating the domain-agnostic core (one reasoning pipeline, many
// adapters).
type rawFootballEvent struct {
	MatchID   string `json:"match_id"`
	Minute    int    `json:"minute"`
	Second    int    `json:"second"`
	Type      string `json:"type"` // goal, shot, save, yellow_card, red_card, penalty_goal, substitution, corner, fulltime
	Team      string `json:"team"` // the team the event belongs to
	Player    string `json:"player"`
	AssistBy  string `json:"assist_by"`
	HomeTeam  string `json:"home_team"`
	AwayTeam  string `json:"away_team"`
	HomeScore int    `json:"home_score"`
	AwayScore int    `json:"away_score"`
	Timestamp string `json:"timestamp"`
}

// FootballAdapter maps the football event schema to canonical Events.
type FootballAdapter struct{}

// NewFootballAdapter returns a football adapter.
func NewFootballAdapter() *FootballAdapter { return &FootballAdapter{} }

// Domain implements Adapter.
func (FootballAdapter) Domain() string { return "football" }

// Map implements Adapter.
func (FootballAdapter) Map(raw []byte) (*commentaryv1.Event, bool, error) {
	var f rawFootballEvent
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, false, fmt.Errorf("football adapter: bad record: %w", err)
	}
	if f.MatchID == "" || f.Type == "" {
		return nil, false, fmt.Errorf("football adapter: missing match_id or type")
	}

	eventID := fmt.Sprintf("%s:%d:%d:%s", f.MatchID, f.Minute, f.Second, f.Type)

	ts := timestamppb.Now()
	if f.Timestamp != "" {
		if t, err := time.Parse(time.RFC3339, f.Timestamp); err == nil {
			ts = timestamppb.New(t)
		}
	}

	actors := []*commentaryv1.Actor{}
	if f.Player != "" {
		actors = append(actors, &commentaryv1.Actor{
			Id: actorID(f.Player), Role: actorRole(f.Type), DisplayName: f.Player,
		})
	}
	if f.AssistBy != "" {
		actors = append(actors, &commentaryv1.Actor{
			Id: actorID(f.AssistBy), Role: "assist", DisplayName: f.AssistBy,
		})
	}

	payload, err := structpb.NewStruct(map[string]any{
		"team":      f.Team,
		"home_team": f.HomeTeam,
		"away_team": f.AwayTeam,
	})
	if err != nil {
		return nil, false, fmt.Errorf("football adapter: payload: %w", err)
	}

	stateDelta, err := structpb.NewStruct(map[string]any{
		"home_score": float64(f.HomeScore),
		"away_score": float64(f.AwayScore),
		"minute":     float64(f.Minute),
	})
	if err != nil {
		return nil, false, fmt.Errorf("football adapter: state_delta: %w", err)
	}

	return &commentaryv1.Event{
		EventId:    eventID,
		StreamId:   f.MatchID,
		Domain:     "football",
		Ts:         ts,
		Type:       f.Type,
		Actors:     actors,
		Payload:    payload,
		StateDelta: stateDelta,
		Tags:       footballTags(f.Type),
	}, true, nil
}

// actorRole maps an event type to the primary actor's role.
func actorRole(evType string) string {
	switch evType {
	case "goal", "penalty_goal":
		return "scorer"
	case "shot":
		return "shooter"
	case "save":
		return "keeper"
	case "yellow_card", "red_card":
		return "booked"
	default:
		return "player"
	}
}

// footballTags derives the labels the reasoning core keys off.
func footballTags(evType string) []string {
	switch evType {
	case "goal":
		return []string{"goal"}
	case "penalty_goal":
		return []string{"goal", "penalty"}
	case "red_card":
		return []string{"red_card", "card"}
	case "yellow_card":
		return []string{"yellow_card", "card"}
	case "shot":
		return []string{"shot"}
	case "save":
		return []string{"save"}
	case "fulltime", "halftime":
		return []string{"whistle", evType}
	default:
		return []string{evType}
	}
}

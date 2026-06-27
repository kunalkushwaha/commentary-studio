package adapter

import "testing"

func TestCricketAdapter_Boundary(t *testing.T) {
	raw := []byte(`{
		"match_id":"m1","inning":1,"over":18,"ball":4,
		"batter":"V Kohli","bowler":"J Bumrah",
		"runs_batter":4,"runs_extras":0,"shot":"cover-drive",
		"team":"RCB","team_score":142,"team_wickets":3
	}`)

	ev, ok, err := CricketAdapter{}.Map(raw)
	if err != nil || !ok {
		t.Fatalf("Map failed: ok=%v err=%v", ok, err)
	}
	if ev.EventId != "m1:1:18.4" {
		t.Errorf("event_id = %q, want m1:1:18.4", ev.EventId)
	}
	if ev.StreamId != "m1" || ev.Domain != "cricket" || ev.Type != "delivery" {
		t.Errorf("unexpected header: stream=%q domain=%q type=%q", ev.StreamId, ev.Domain, ev.Type)
	}
	if !hasTag(ev.Tags, "boundary") || !hasTag(ev.Tags, "four") {
		t.Errorf("tags = %v, want boundary+four", ev.Tags)
	}
	if len(ev.Actors) != 2 || ev.Actors[0].Role != "batter" || ev.Actors[1].Role != "bowler" {
		t.Errorf("actors wrong: %+v", ev.Actors)
	}
	if got := ev.StateDelta.Fields["over"].GetNumberValue(); got != 18.4 {
		t.Errorf("over = %v, want 18.4", got)
	}
	if got := ev.StateDelta.Fields["team_score"].GetNumberValue(); got != 142 {
		t.Errorf("team_score = %v, want 142", got)
	}
}

func TestCricketAdapter_Wicket(t *testing.T) {
	raw := []byte(`{"match_id":"m1","inning":1,"over":19,"ball":1,
		"batter":"V Kohli","bowler":"J Bumrah","wicket":"bowled",
		"team":"RCB","team_score":142,"team_wickets":4}`)
	ev, ok, err := CricketAdapter{}.Map(raw)
	if err != nil || !ok {
		t.Fatalf("Map failed: ok=%v err=%v", ok, err)
	}
	if ev.Type != "wicket" {
		t.Errorf("type = %q, want wicket", ev.Type)
	}
	if !hasTag(ev.Tags, "wicket") {
		t.Errorf("tags = %v, want wicket", ev.Tags)
	}
	if got := ev.Payload.Fields["wicket_kind"].GetStringValue(); got != "bowled" {
		t.Errorf("wicket_kind = %q, want bowled", got)
	}
}

func TestCricketAdapter_Chase(t *testing.T) {
	target := 150
	raw := []byte(`{"match_id":"m1","inning":2,"over":19,"ball":2,
		"batter":"V Kohli","bowler":"J Bumrah","runs_batter":2,
		"team":"RCB","team_score":147,"team_wickets":4,"target":150}`)
	_ = target
	ev, ok, err := CricketAdapter{}.Map(raw)
	if err != nil || !ok {
		t.Fatalf("Map failed: ok=%v err=%v", ok, err)
	}
	if got := ev.StateDelta.Fields["runs_required"].GetNumberValue(); got != 3 {
		t.Errorf("runs_required = %v, want 3", got)
	}
}

func TestCricketAdapter_BadRecord(t *testing.T) {
	if _, _, err := (CricketAdapter{}).Map([]byte(`not json`)); err == nil {
		t.Error("expected error for bad json")
	}
	if _, _, err := (CricketAdapter{}).Map([]byte(`{"inning":1}`)); err == nil {
		t.Error("expected error for missing match_id")
	}
}

func hasTag(tags []string, want string) bool {
	for _, t := range tags {
		if t == want {
			return true
		}
	}
	return false
}

package adapter

import "testing"

func TestFootballAdapter_Goal(t *testing.T) {
	raw := []byte(`{
		"match_id":"epl-1","minute":78,"second":12,"type":"goal",
		"team":"Arsenal","player":"B Saka","assist_by":"M Odegaard",
		"home_team":"Arsenal","away_team":"Chelsea","home_score":2,"away_score":1
	}`)
	ev, ok, err := FootballAdapter{}.Map(raw)
	if err != nil || !ok {
		t.Fatalf("Map failed: ok=%v err=%v", ok, err)
	}
	if ev.EventId != "epl-1:78:12:goal" || ev.StreamId != "epl-1" || ev.Domain != "football" {
		t.Errorf("bad header: id=%q stream=%q domain=%q", ev.EventId, ev.StreamId, ev.Domain)
	}
	if ev.Type != "goal" || !hasTag(ev.Tags, "goal") {
		t.Errorf("type/tags wrong: %s %v", ev.Type, ev.Tags)
	}
	if len(ev.Actors) != 2 || ev.Actors[0].Role != "scorer" || ev.Actors[1].Role != "assist" {
		t.Errorf("actors wrong: %+v", ev.Actors)
	}
	if got := ev.StateDelta.Fields["home_score"].GetNumberValue(); got != 2 {
		t.Errorf("home_score = %v, want 2", got)
	}
	if got := ev.Payload.Fields["away_team"].GetStringValue(); got != "Chelsea" {
		t.Errorf("away_team = %q, want Chelsea", got)
	}
}

func TestFootballAdapter_RedCard(t *testing.T) {
	raw := []byte(`{"match_id":"epl-1","minute":85,"second":3,"type":"red_card",
		"team":"Chelsea","player":"R James","home_team":"Arsenal","away_team":"Chelsea","home_score":2,"away_score":1}`)
	ev, ok, err := FootballAdapter{}.Map(raw)
	if err != nil || !ok {
		t.Fatalf("Map failed: ok=%v err=%v", ok, err)
	}
	if !hasTag(ev.Tags, "red_card") || !hasTag(ev.Tags, "card") {
		t.Errorf("tags = %v, want red_card+card", ev.Tags)
	}
	if ev.Actors[0].Role != "booked" {
		t.Errorf("role = %q, want booked", ev.Actors[0].Role)
	}
}

func TestFootballAdapter_BadRecord(t *testing.T) {
	if _, _, err := (FootballAdapter{}).Map([]byte(`{"minute":1}`)); err == nil {
		t.Error("expected error for missing match_id/type")
	}
}

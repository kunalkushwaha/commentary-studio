package adapter

import "testing"

const tennisSpec = `{
  "domain": "tennis",
  "stream_id_field": "match_id",
  "event_id_template": "{match_id}:{game}:{point}",
  "type_field": "type",
  "actors": [
    {"name_field": "server", "role": "server"},
    {"name_field": "receiver", "role": "receiver"}
  ],
  "state_delta_fields": ["set", "games_a", "games_b"],
  "payload_fields": ["speed_kmh", "shot"],
  "tags_field": "type",
  "tag_rules": {"ace": "highlight", "break_point": "highlight"}
}`

func TestDeclarativeAdapter_Tennis(t *testing.T) {
	spec, err := LoadSpec([]byte(tennisSpec))
	if err != nil {
		t.Fatalf("LoadSpec: %v", err)
	}
	ad, err := NewDeclarativeAdapter(spec)
	if err != nil {
		t.Fatalf("NewDeclarativeAdapter: %v", err)
	}
	if ad.Domain() != "tennis" {
		t.Errorf("domain = %q", ad.Domain())
	}

	raw := []byte(`{"match_id":"w-final","game":9,"point":4,"type":"ace",
		"server":"C Alcaraz","receiver":"N Djokovic","set":3,"games_a":5,"games_b":4,"speed_kmh":212,"shot":"flat"}`)
	ev, ok, err := ad.Map(raw)
	if err != nil || !ok {
		t.Fatalf("Map failed: ok=%v err=%v", ok, err)
	}
	if ev.EventId != "w-final:9:4" {
		t.Errorf("event_id = %q, want w-final:9:4", ev.EventId)
	}
	if ev.StreamId != "w-final" || ev.Domain != "tennis" || ev.Type != "ace" {
		t.Errorf("header wrong: %+v", ev)
	}
	if len(ev.Actors) != 2 || ev.Actors[0].Role != "server" || ev.Actors[0].DisplayName != "C Alcaraz" {
		t.Errorf("actors wrong: %+v", ev.Actors)
	}
	if got := ev.StateDelta.Fields["games_a"].GetNumberValue(); got != 5 {
		t.Errorf("games_a = %v, want 5", got)
	}
	if got := ev.Payload.Fields["speed_kmh"].GetNumberValue(); got != 212 {
		t.Errorf("speed_kmh = %v, want 212", got)
	}
	if !hasTag(ev.Tags, "ace") || !hasTag(ev.Tags, "highlight") {
		t.Errorf("tags = %v, want ace+highlight", ev.Tags)
	}
}

func TestDeclarativeAdapter_RequiresStreamID(t *testing.T) {
	spec, _ := LoadSpec([]byte(tennisSpec))
	ad, _ := NewDeclarativeAdapter(spec)
	if _, _, err := ad.Map([]byte(`{"game":1}`)); err == nil {
		t.Error("expected error when stream_id field missing")
	}
}

func TestNewDeclarativeAdapter_Validates(t *testing.T) {
	if _, err := NewDeclarativeAdapter(Spec{}); err == nil {
		t.Error("expected validation error for empty spec")
	}
}

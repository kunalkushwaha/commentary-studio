package adapter

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	commentaryv1 "github.com/kunalkushwaha/commentary-studio/spine/internal/pb/commentary/v1"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// Spec is a declarative mapping from an integrator's JSON schema onto the
// canonical Event Model — no Go code, no recompile (design §10, P3-5). Authors
// describe which raw fields become the event_id, stream_id, type, actors,
// state, and tags; the engine does the rest.
type Spec struct {
	Domain          string            `json:"domain"`
	StreamIDField   string            `json:"stream_id_field"`
	EventIDTemplate string            `json:"event_id_template"` // e.g. "{match_id}:{game}:{point}"
	TypeField       string            `json:"type_field"`
	Actors          []ActorMapping    `json:"actors"`
	StateNumFields  []string          `json:"state_delta_fields"` // numeric fields → state_delta
	PayloadFields   []string          `json:"payload_fields"`     // copied verbatim → payload
	TagsField       string            `json:"tags_field"`         // its value becomes a tag
	TagRules        map[string]string `json:"tag_rules"`          // optional: fieldValue → extra tag
}

// ActorMapping declares one actor pulled from a raw field.
type ActorMapping struct {
	NameField string `json:"name_field"`
	Role      string `json:"role"`
}

var tmplVar = regexp.MustCompile(`\{([a-zA-Z0-9_]+)\}`)

// DeclarativeAdapter maps raw records using a Spec.
type DeclarativeAdapter struct{ spec Spec }

// NewDeclarativeAdapter builds an adapter from a spec.
func NewDeclarativeAdapter(spec Spec) (*DeclarativeAdapter, error) {
	if spec.Domain == "" || spec.StreamIDField == "" {
		return nil, fmt.Errorf("declarative adapter: domain and stream_id_field are required")
	}
	return &DeclarativeAdapter{spec: spec}, nil
}

// LoadSpec parses a Spec from JSON.
func LoadSpec(data []byte) (Spec, error) {
	var s Spec
	if err := json.Unmarshal(data, &s); err != nil {
		return Spec{}, fmt.Errorf("declarative adapter: bad spec: %w", err)
	}
	return s, nil
}

// Domain implements Adapter.
func (d *DeclarativeAdapter) Domain() string { return d.spec.Domain }

// Map implements Adapter.
func (d *DeclarativeAdapter) Map(raw []byte) (*commentaryv1.Event, bool, error) {
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, false, fmt.Errorf("declarative adapter: bad record: %w", err)
	}

	streamID := asString(m[d.spec.StreamIDField])
	if streamID == "" {
		return nil, false, fmt.Errorf("declarative adapter: missing %s", d.spec.StreamIDField)
	}
	eventID := d.renderTemplate(m)

	actors := make([]*commentaryv1.Actor, 0, len(d.spec.Actors))
	for _, am := range d.spec.Actors {
		if name := asString(m[am.NameField]); name != "" {
			actors = append(actors, &commentaryv1.Actor{Id: actorID(name), Role: am.Role, DisplayName: name})
		}
	}

	stateFields := map[string]any{}
	for _, f := range d.spec.StateNumFields {
		if n, ok := asNumber(m[f]); ok {
			stateFields[f] = n
		}
	}
	stateDelta, err := structpb.NewStruct(stateFields)
	if err != nil {
		return nil, false, err
	}

	payloadFields := map[string]any{}
	for _, f := range d.spec.PayloadFields {
		if v, ok := m[f]; ok {
			payloadFields[f] = v
		}
	}
	payload, err := structpb.NewStruct(payloadFields)
	if err != nil {
		return nil, false, err
	}

	evType := asString(m[d.spec.TypeField])
	tags := d.tags(m, evType)

	return &commentaryv1.Event{
		EventId:    eventID,
		StreamId:   streamID,
		Domain:     d.spec.Domain,
		Ts:         timestamppb.Now(),
		Type:       evType,
		Actors:     actors,
		Payload:    payload,
		StateDelta: stateDelta,
		Tags:       tags,
	}, true, nil
}

func (d *DeclarativeAdapter) renderTemplate(m map[string]any) string {
	if d.spec.EventIDTemplate == "" {
		return asString(m[d.spec.StreamIDField])
	}
	return tmplVar.ReplaceAllStringFunc(d.spec.EventIDTemplate, func(tok string) string {
		field := strings.Trim(tok, "{}")
		return asString(m[field])
	})
}

func (d *DeclarativeAdapter) tags(m map[string]any, evType string) []string {
	var tags []string
	if d.spec.TagsField != "" {
		if v := asString(m[d.spec.TagsField]); v != "" {
			tags = append(tags, v)
		}
	}
	if extra, ok := d.spec.TagRules[evType]; ok {
		tags = append(tags, extra)
	}
	return tags
}

func asString(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case float64:
		return fmt.Sprintf("%g", t)
	case bool:
		return fmt.Sprintf("%t", t)
	case nil:
		return ""
	default:
		return fmt.Sprintf("%v", t)
	}
}

func asNumber(v any) (float64, bool) {
	switch t := v.(type) {
	case float64:
		return t, true
	case int:
		return float64(t), true
	default:
		return 0, false
	}
}

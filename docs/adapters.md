# Authoring a domain adapter

Adapters are how Commentary Studio stays **domain-agnostic**: the reasoning core
(state, significance, pacing, generation, voice, delivery) never changes — a new
sport or data source is just a new adapter plus a little scoring and phrasing.
This guide walks through adding one, using the cricket and football adapters as
worked examples.

> The single most important developer-facing surface is the adapter contract
> (design §8.1). It must be trivial to author. A v0 is ~120 lines of Go.

## The 3 places a domain touches the code

| Where | What you add | Required? |
|---|---|---|
| `spine/internal/adapter/<domain>.go` | Map your raw schema → canonical `Event` | **Yes** |
| `spine/internal/significance/significance.go` | Base weights for your tags (+ optional modifiers) | Recommended |
| `generation/commentary_studio/prompt.py` | Fact extraction + a deterministic template line | Recommended |

If you skip the last two, beats still flow — they just score with the generic
default and fall back to a generic line. Add them for good commentary.

## 1. The Go adapter

Implement the `Adapter` interface (`spine/internal/adapter/adapter.go`):

```go
type Adapter interface {
    Domain() string
    Map(raw []byte) (ev *commentaryv1.Event, ok bool, err error)
}
```

Map your raw record onto the **canonical Event Model**. Populate the fields the
reasoning core reads — `type`, `actors`, `state_delta`, `tags` — plus a
**deterministic `event_id`** (so re-delivered events dedup):

```go
func (TennisAdapter) Map(raw []byte) (*commentaryv1.Event, bool, error) {
    var p rawPoint
    if err := json.Unmarshal(raw, &p); err != nil {
        return nil, false, err
    }
    // payload (domain-specific, open) and state_delta (numeric state the engine
    // folds) are built with structpb.NewStruct — handle its error like the
    // cricket/football adapters do.
    payload, err := structpb.NewStruct(map[string]any{"speed_kmh": float64(p.SpeedKmh)})
    if err != nil {
        return nil, false, err
    }
    stateDelta, err := structpb.NewStruct(map[string]any{
        "set": float64(p.Set), "games_a": float64(p.GamesA), "games_b": float64(p.GamesB),
    })
    if err != nil {
        return nil, false, err
    }
    ev := &commentaryv1.Event{
        EventId:    fmt.Sprintf("%s:%d:%d", p.MatchID, p.Game, p.Point), // dedup key
        StreamId:   p.MatchID,                                           // Kafka partition key
        Domain:     "tennis",
        Ts:         timestamppb.Now(),
        Type:       p.Type,                                              // "ace", "break_point", ...
        Actors:     []*commentaryv1.Actor{{Id: actorID(p.Server), Role: "server", DisplayName: p.Server}},
        Payload:    payload,
        StateDelta: stateDelta,
        Tags:       []string{p.Type},                                    // what significance keys off
    }
    return ev, true, nil
}
```

Rules of thumb:
- **`event_id` is the idempotency key** — derive it deterministically from the source, never random.
- **Key everything by `stream_id`** (one contest = one stream) — the spine does this for you once `StreamId` is set.
- **`payload` and `state_delta` are open** (`google.protobuf.Struct`); put numeric state in `state_delta` so the state engine can fold it.
- Return `ok=false` to **drop** an uncommentable record; return an error only for malformed input.
- `actorID` (in `cricket.go`) is a handy helper for stable ids from names.

Then **register** it in both ingest paths:

```go
// spine/internal/runner/ingest.go  and  ingest_serve.go
reg := adapter.NewRegistry(adapter.NewCricketAdapter(), adapter.NewFootballAdapter(), adapter.NewTennisAdapter())
```

(and add `"tennis"` to the `ingest-serve` domain loop).

## 2. Significance weights

Give your tags base importance in `significance.go` `DefaultConfig().BaseByTag`:

```go
"ace": 0.55, "break_point": 0.75, "match_point": 0.95,
```

Optional **contextual modifiers** (the part that makes scoring smart) key off
`state_delta` numbers — see `chaseModifier` (cricket, `runs_required`) and
`lateGameModifier` (football, `minute`). They return 0 for domains without those
fields, so they're safe to leave on. Weights and toggles are overridable per
integrator via `significance.NewWithConfig`.

## 3. Generation: facts + template

In `generation/commentary_studio/prompt.py`, `extract_facts` and `template_line`
**dispatch on `event.domain`**. Add a `_tennis_facts(ev)` that returns a `Facts`
with:
- `allowed_numbers` — every number the beat may state (guards hallucination),
- `template` — a deterministic grounded line (the offline fallback / scaffold),
- `prompt_lines` — bullet facts handed to the LLM.

Follow `_football_facts` / `_football_template` as the pattern. That's it — the
LLM handles phrasing for any language, the filter grounds the numbers, and the
beat flows through the same pipeline.

## Testing your adapter

- **Go:** table-test `Map` for your key event types + a bad record (see
  `football_test.go`).
- **Python:** assert your template + `allowed_numbers` (see `test_football.py`).
- **End-to-end:** drop a sample in `data/samples/`, then
  `spine ingest --domain tennis --file data/samples/...` and watch `make demo`.

## Roadmap

Today adapters are Go code. The planned **adapter SDK** (design §10, tech-stack)
adds a declarative mapping (CUE/JSON-Schema) with optional sandboxed **WASM**
code hooks, so most adapters need no recompile and can be authored by
integrators. The Go interface above remains the escape hatch for complex cases.

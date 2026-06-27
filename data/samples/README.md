# Sample replay data

Small, **hand-authored** ball-by-ball files used to drive the Phase-0 pipeline
end-to-end with deterministic timing. They are *not* recorded from a real feed —
they are fictional overs crafted to exercise the interesting paths (boundaries,
wickets, a tight run-chase). Real recorded/licensed match files are kept out of
git (see `.gitignore`); integrators bring their own feeds via an adapter.

| File | What it exercises |
|---|---|
| `cricket_over.jsonl` | One over of a chase: single, dot, four, wicket, six, scores level. |
| `ipl_final_over.jsonl` | Tense final over: single, four, wicket, six, wicket, winning four. |

Schema is the cricket adapter's input (see `spine/internal/adapter/cricket.go`).

## Replaying

```bash
# As fast as possible:
spine ingest --file data/samples/ipl_final_over.jsonl

# At a live-like cadence (e.g. one ball every 4s):
spine ingest --file data/samples/ipl_final_over.jsonl --delay 4s
```

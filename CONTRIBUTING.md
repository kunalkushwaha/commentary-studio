# Contributing

Thanks for your interest in Commentary Studio! This is a polyglot monorepo —
**Go** for the real-time spine, **Python** for the model services, **TypeScript**
for the SDK — wired together by **protobuf** contracts.

## Dev setup

```bash
make up                       # local stack (Redpanda, Redis, Postgres, MinIO)

# Go spine
cd spine && go build ./... && go test ./...

# Python generation (3.9 venv)
cd generation && python3 -m venv .venv && .venv/bin/pip install -e '.[dev]'
.venv/bin/python -m pytest

# SDK
cd sdk && npm install && npm run build
```

`make demo-live` runs the whole thing end-to-end (see [docs/demo.md](docs/demo.md)).

## Working style

Every change follows a tight loop: **code → test/validate → review → commit.**

- Add/extend tests for behaviour you change; keep the suites green
  (`go test ./...`, `pytest`, `npm run build`).
- Format & lint: `gofmt`/`go vet` (Go), `ruff` (Python), `tsc` (TS).
- The `TASKS.md` log is the source of truth for execution status — tick the task
  and add a dated changelog line **in the same change**.

## Editing the contracts

`proto/` is the single source of truth for the `Event`/`Beat` models. After
editing:

```bash
make proto-gen        # regenerate Go/Python/TS types (needs buf + protoc-gen-go)
```

Generated code is committed so the repo builds without `buf`.

## Common extensions

- **A new sport/domain** → write an adapter: see [docs/adapters.md](docs/adapters.md).
- **A new LLM backend** → implement `LLMProvider.generate` in
  `generation/commentary_studio/llm/` and register it in the factory.
- **A new TTS backend** → implement `TTSProvider.synthesize` in
  `generation/commentary_studio/tts/` and register it in the factory.
- **A new persona** → add a preset in `generation/commentary_studio/personas.py`.

## Guardrails

- **No hallucinated facts** — the generator may only state facts present in the
  event/context; the safety filter enforces this. Don't weaken it without a test.
- **Configuration over constants** — anything that varies by scale/cost/customer
  is an env var / Helm value with a safe default, never hardcoded.
- **Typed seams** — services talk only through protobuf + the Kafka log, so any
  one can be rewritten in another language without touching its neighbours.

## License

By contributing you agree your contributions are licensed under the [MIT License](LICENSE).

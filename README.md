# Commentary Studio

A real-time, domain-agnostic commentary engine. It ingests structured event
streams (a cricket ball, a football goal, a stock tick), reasons over a recent
window plus historical context, and emits **synchronized live text and audio
commentary** in any language and persona.

> **Status:** Phase 0 (Spine). See [`TASKS.md`](TASKS.md) for the build plan.

## Documents

| Doc | What it is |
|---|---|
| [`Commentary-Studio-Design.md`](Commentary-Studio-Design.md) | Problem/solution design — *what* each component does. |
| [`Commentary-Studio-Tech-Stack.md`](Commentary-Studio-Tech-Stack.md) | Locked technology + deployment decisions — *how*. |
| [`Commentary-Studio-Architecture.mermaid`](Commentary-Studio-Architecture.mermaid) | Pipeline flowchart. |
| [`TASKS.md`](TASKS.md) | Phase-wise build task log + changelog. |
| [`CLAUDE.md`](CLAUDE.md) | Orientation for Claude Code instances. |
| [`docs/adapters.md`](docs/adapters.md) | How to author a new domain adapter. |
| [`docs/topics.md`](docs/topics.md) | Kafka topics & keying. |

## Repository layout

```
spine/         Go service — ingest, adapter, state, significance, pacer, delivery
generation/    Python service — prompt builder, LLM (claude -p) + TTS (Kokoro) abstractions
sdk/           TypeScript client/widget — subscription, synced text+audio playback
proto/         protobuf contracts (Event, Beat) — the single source of truth for the seams
deploy/        deployment artifacts
  local/       docker-compose stack for laptop dev (Redpanda, Redis, Postgres, MinIO)
data/          recorded match files for replay (git-ignored except .gitkeep)
scripts/       dev/replay helpers
docs/          additional notes
```

Why this split: the real-time spine is concurrency-heavy systems work (**Go**),
the model work lives where the ML ecosystem is (**Python**), and integrators
meet us through a **TypeScript** SDK. The services communicate only through
typed contracts — protobuf over the Kafka/Redpanda log and gRPC — so any service
can be rewritten in another language without touching its neighbours.

## Quick start (local dev)

Prerequisites: Docker (running), Go 1.23+, Python 3.9+, Node 16+.

```bash
make up      # start Redpanda + Redis + Postgres(pgvector) + MinIO
make ps      # check status
make down    # stop (keeps data);  make nuke  removes volumes too
```

Web consoles once up: Redpanda → http://localhost:8080 · MinIO → http://localhost:9001
(`minioadmin`/`minioadmin`).

Run `make help` for all targets.

## Local stack endpoints

| Service | Host endpoint | Notes |
|---|---|---|
| Redpanda (Kafka API) | `localhost:19092` | broker; key topics by `stream_id` |
| Redis | `localhost:6379` | live context / rolling window |
| Postgres + pgvector | `localhost:5432` | `studio`/`studio`/`studio`; historical store |
| MinIO (S3 API) | `localhost:9000` | generated audio objects |

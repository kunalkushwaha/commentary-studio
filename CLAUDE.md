# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Current state

**Phases 0–4 substantially built and validated** (see `TASKS.md` for the per-task log). The engine is multi-domain (cricket + football), multi-tenant (per-stream registry + API-key auth), tiered (4 intelligence tiers), enriched (pgvector knowledge store), multilingual, observable (Prometheus), containerized (Dockerfiles + Helm), and cost-aware (tier routing + autoscaling + audio caching). LLM backends: template / `claude -p` / Claude API / Gemini. TTS: tone fallback / Kokoro.

**What's left is gated, not unbuilt:** streaming-TTS audio cut + CosyVoice2 + voice cloning need a **GPU**; GKE needs **cloud**; and the v1 live-demo **feed provider** + "convincing" quality bar are **product decisions** (open decisions in `TASKS.md`). `make up` + `make demo` runs the whole pipeline on a laptop.

Working chain: `spine ingest → cs.events → spine pace (state+significance+pacer) → cs.beats → generation (prompt→LLM→filter→TTS→MinIO) → cs.beats.rendered → spine deliver (SSE) → SDK/browser demo`.

Run it:
- `make up` — start the local stack.
- `make demo` — replay a match end-to-end, print the live transcript (`DELAY=0` for fast; `CS_LLM_BACKEND=claude_cli` for the real LLM).
- `make demo-ui` — serve the browser demo at http://localhost:8000.
- `make proto-gen` — regenerate Go/Python/TS types after editing `proto/` (needs `buf` + `protoc-gen-go` on PATH; both via `go install`).

Per-service tests: `cd spine && go test ./...` · `cd generation && .venv/bin/python -m pytest` · `cd sdk && npm run build`.

It also contains three planning documents:

- `Commentary-Studio-Design.md` — the problem/solution design doc (the product spec and component architecture).
- `Commentary-Studio-Tech-Stack.md` — the technology and deployment decisions (the "how we build it" companion).
- `Commentary-Studio-Architecture.mermaid` — the pipeline flowchart (mirrors §7 of the design doc).
- `TASKS.md` — the **build task log**: phase-wise tasks, status, open decisions, and a changelog.

When implementation begins, read both `.md` design files in full first — the design doc defines *what* each component does and the tech-stack doc records *locked decisions* about *how*. This file summarizes the load-bearing decisions so they aren't re-litigated.

**Keep `TASKS.md` current.** It is the source of truth for execution status. When you complete a task, tick its checkbox and add a dated line to the changelog *in the same change* — never let the log drift from reality. Task IDs (e.g. `P0-CONTRACTS-2`) are stable; reference them in commits.

## What the system is

Commentary Studio is a real-time, domain-agnostic commentary engine: it ingests structured event streams (a cricket ball, a football goal, a stock tick), reasons over a recent window plus historical context, and emits **synchronized live text and audio commentary** in any language and persona. It ships as a hosted API, an embeddable SDK, and a self-hostable Helm package, with domain behavior delivered as pluggable **adapters**.

The **v1 success metric** is a single end-to-end live demo: a real or replayed cricket/football match streamed through the system producing convincing live audio + text.

## Pipeline architecture

A streaming chain (see the mermaid file for the full graph):

```
Ingest → Normalize (Adapter) → State & Significance → Commentary Planner/Pacer → Generation (LLM) → Voice (TTS) → Delivery (text + audio)
```

Two shared stores feed the reasoning stages: **Live Context/Memory** (hot, per-stream rolling window) and **Historical & Knowledge Store** (stats/records for enrichment).

Key domain vocabulary (defined in design doc §6): **Event** (atomic structured data point), **Adapter** (maps external schema → canonical Event Model), **Significance score** (0–1 importance that drives whether/how richly an event is narrated), **Beat** (one unit of commentary = text + audio), **Persona profile**, **Intelligence tier**.

## Locked technical decisions

These are settled (tech-stack doc §"Decisions locked") — implement against them, don't reopen them without cause:

- **Languages — Go-first.** Go for the real-time spine (ingestion, state engine, planner/pacer, delivery, audio pacing); Python for model services (prompt building, LLM/TTS abstractions, dedup); TypeScript for the SDK. **Rust is a last resort** for a specific hot path Go genuinely can't hit — not a default.
- **Service seams are typed contracts.** **protobuf** is the single source of truth for the Canonical Event Model and Beat model (generates Go/Python/TS types). Internal request/response uses **gRPC**; the async event/beat flow and durable history ride the message bus. Edge-facing transport is WebSocket/SSE/HLS. Any service must be rewritable in another language without touching neighbors.
- **Messaging — Kafka API everywhere, broker per environment.** Redpanda for local/dev/CI/self-host; Google Cloud Managed Service for Apache Kafka for GKE/production. Partition-key by `stream_id` to preserve per-match event ordering. Do **not** use Pub/Sub (breaks one-API portability and self-host).
- **LLM backends (behind one abstraction):** start with `claude -p` (Claude CLI, headless, zero infra) for local/dev → **Claude Messages API (streaming)** for production → Gemini later. Keep prompt-builder output identical across backends so switching is a config change, not a prompt rewrite.
- **TTS — open-source, local-first:** Kokoro-82M (CPU, no GPU, brings the chain up) → CosyVoice2 (~150 ms streaming, real-time default) → F5-TTS/Fish Speech (voice cloning). Whisper is ASR (speech-to-text) and is explicitly **not** used.
- **Data stores:** Redis (live context/memory) · PostgreSQL + pgvector or Qdrant (historical/knowledge + semantic retrieval) · object storage S3/GCS (cached audio) · Postgres + object storage (config/personas/adapters).
- **Deployment:** OCI containers on Kubernetes, distributed as a single **Helm chart**. GKE is the default hosted target; Cloud Run is preferred for stateless edge services (mind its 60-min WebSocket cap → client reconnection). **Everything must also run on plain k8s** for the self-host tier — never let a service depend on a Cloud-Run-only feature.
- **Latency target:** **Broadcast tier (2–8 s)** is the v1 default. Latency budget and intelligence tier are two views of the same per-stream/per-event dial; the significance scorer "spends" extra budget on marquee moments.

## Cross-cutting principles

- **Configuration over constants.** Anything that varies by scale, cost, or customer (concurrency, Kafka partitions/retention, GPU sizing, beat rate, significance threshold, intelligence tier/latency budget) is a config value with a safe default — never hardcoded. The same artifacts must run from a laptop to a hosted GKE cluster without forking.
- **No hallucinated facts.** The generator may only state facts present in the event/context/retrieval payload; the style/safety/dedup filter rejects unsupported claims. This is called out as the single biggest quality risk.
- **Text leads, audio follows.** TTS adds synthesis time, so the delivery layer treats text as the leading edge and audio as a time-synced follower; the SDK aligns captions to audio playback.
- **Adapter DX is make-or-break.** Schema mapping should be declarative (CUE/JSON-Schema) with optional sandboxed WASM code hooks — trivial to author.

## Suggested v1 starting point (from tech-stack doc)

Don't build the full polyglot mesh to prove the concept. For Phase 0–1, stand up a **two-binary system in docker-compose on a laptop** (no GPU, no cloud, no k8s):

1. One **Go** service: ingest + state + pacer + delivery.
2. One **Python** service: generation + TTS, using `claude -p` for the LLM and Kokoro-82M for TTS, behind the provider abstractions.
3. **Redpanda** between them; **Redis** for live state; **Postgres/pgvector** for history.
4. A **TypeScript** demo client for synced text + audio playback.

The protobuf contracts let you later peel ingest/delivery/pacer into separate Go services without a rewrite elsewhere. Promote to GKE (Managed Kafka, CosyVoice2 on GPU, Claude API) only once the local loop is convincing.

## Roadmap phases

Phase 0 (Spine, replayed data) → Phase 1 (Live demo — the v1 success criterion) → Phase 2 (Breadth: football adapter, all 4 intelligence tiers, historical retrieval, any-language, voice cloning) → Phase 3 (Productize: multi-tenant API, SDK/widget, self-host package, adapter SDK) → Phase 4 (Scale, observability, cost controls). See design doc §12.

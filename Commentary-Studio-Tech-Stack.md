# Commentary Studio — Tech Stack & Deployment

**Status:** Draft v0.1 (companion to Commentary-Studio-Design.md)
**Date:** 27 June 2026

## Guiding principle

The pipeline has two very different kinds of work, and one stack does not serve both well:

1. **The real-time I/O + orchestration spine** — accept connections, normalize events, hold state, schedule beats, fan out text/audio. This is concurrency-heavy, latency-sensitive, and CPU/network-bound. **Systems languages win here (Go, selectively Rust).**
2. **The model work** — LLM inference, TTS synthesis, retrieval/embeddings. This lives where the ML ecosystem lives. **Python (and GPU runtimes) win here.**

So the answer is **polyglot, but disciplined**: Go for the spine, Python for the model services, TypeScript for the SDK, and Rust only where profiling proves a hot path needs it. Mixed is fine *as long as the seams are typed contracts* — gRPC + protobuf internally, WebSocket/SSE/HLS at the edge — so any service can be rewritten in another language without touching its neighbors.

## Per-component language recommendation

| Component (from design doc) | Language | Why |
|---|---|---|
| Ingestion (webhook/ws/polling) | **Go** | Goroutines handle thousands of concurrent connections cheaply; best-in-class networking; fast enough; easy to maintain and hire for. |
| Adapter / schema mapper | **Go** core + **declarative config** (CUE/JSON-Schema); optional **WASM** hooks | Customers author mappings declaratively; code hooks compile to WASM so adapters stay sandboxed and language-neutral. |
| Match State / Context Engine | **Go** (v1) → **Rust** if profiling demands | Hot path but mostly orchestration + Redis I/O; Go is plenty for v1. Move to Rust only if GC pauses or tail latency become real. |
| Significance Scorer | **Go** (rules) + **Python** (optional ML model later) | Rules are simple and live on the hot path; an ML scorer, if added, is a separate Python service called async. |
| Commentary Planner / Pacer | **Go** (v1) → **Rust** for the scheduler if needed | Real-time scheduling with preemption; Go channels model this naturally. Rust is the upgrade path for microsecond-tight pacing. |
| Prompt & Persona Builder | **Python** | Lives next to the LLM tooling; prompt assembly + retrieval glue is Python's home turf. |
| LLM Provider Abstraction | **Python** | Backends: `claude -p` (local), Claude Messages API (prod), Gemini (later) — see Model Stack below. |
| Style / Safety / Dedup filter | **Python** | Co-located with generation; uses embeddings for near-duplicate detection. |
| TTS Provider Abstraction + Voice | **Python** (+ **Rust/C++** for audio DSP) | Open-source TTS (Kokoro → CosyVoice2/F5-TTS); low-level audio pacing/crossfade can drop to Go/Rust if needed. |
| Audio Pacing & Crossfade | **Go** or **Rust** | Streaming audio chunks + barge-in is systems work; keep it off the Python GIL. |
| Delivery (text/audio fan-out) | **Go** | Massive concurrent subscriber fan-out over ws/SSE/HLS — Go's sweet spot. |
| SDK / widget | **TypeScript** (web) → **Kotlin/Swift** or **Flutter/RN** (mobile) | Meet integrators where they are; TS first. |

**Net: ~3 primary languages for v1 — Go (spine), Python (models), TypeScript (SDK).** **Go-first is the policy:** if Go can do the job acceptably, we use Go — even on the hot paths (state engine, pacer, audio). Rust stays on the bench as a last-resort, profile-driven escalation for a specific path that Go genuinely can't hit, not a default. This keeps the codebase to fewer languages and an easier hiring/maintenance story.

## Model stack (local-first)

Both LLM and TTS sit behind the vendor-agnostic abstractions from the design doc, so each is a **list of backends selected by config**, and we deliberately start with the backend that's easiest to run on a laptop.

### LLM
| Stage | Backend | Notes |
|---|---|---|
| **Local / dev (start here)** | **`claude -p`** (Claude CLI, headless) | Zero infra — shell out to the CLI to get the pipeline working end-to-end. |
| **Production (real-time)** | **Claude Messages API (streaming)** | Same prompts; swap the subprocess for a streaming API call. Per-beat subprocess spawn doesn't scale or stream, so this is the real-time path. |
| **Later** | **Gemini API** | Second backend behind the same interface; route per tier/cost. |

> Design note: keep the prompt-builder output identical across backends so moving `claude -p` → Claude API → Gemini is a config change, not a prompt rewrite. Open-source/self-hosted LLM (vLLM/TGI) remains a future backend for the fully-self-host tier.

### TTS (open-source)
| Stage | Model | Why |
|---|---|---|
| **Local / dev (start here)** | **Kokoro-82M** | 82M params, <1 GB, runs fast even on CPU — get the event→text→audio chain working on a laptop with no GPU. Limit: no voice cloning, fewer languages. |
| **Real-time default** | **CosyVoice2** | ~150 ms streaming latency — directly serves live commentary; multilingual. |
| **Voice cloning** | **F5-TTS / Fish Speech** | Strong zero-shot cloning with commercial-friendly licensing for named personalities/voices. |
| **Avoid for shipping** | ~~XTTS-v2~~ | Excellent quality but restrictive commercial license and the maintaining company shut down in 2024 — fine for experiments only. |

> Note on terminology: **Whisper is speech-to-text (ASR), not TTS** — it's the wrong direction for generating commentary audio. (It could appear later only if we ever ingest *audio* input, which isn't in scope.)

## Messaging backbone

The pipeline is a streaming chain of stages, so decouple them with a message bus rather than direct calls — this also lets you scale, replay, and self-host stages independently.

**Decision: standardize on the Kafka API; swap the broker per environment.** We commit to the **Kafka protocol** for its durable, replayable log and mature ecosystem (stream processing, connectors, broad client support) — valuable because the historical/knowledge layer benefits from replaying the full event log, and integrators/broadcasters often already speak Kafka. The key property: **GKE has no native message bus**, and every Kafka-compatible broker speaks the same wire protocol, so *which broker we run is a deployment config, not a code change.*

| Environment | Broker | Why |
|---|---|---|
| Local / dev / CI | **Redpanda** | Single C++ binary, no JVM/ZooKeeper, boots in seconds on a laptop or in CI — ideal for fast local testing. |
| **GKE / production (default)** | **Google Cloud Managed Service for Apache Kafka** | GCP-native, GA, real Kafka API; Google runs the brokers. ~$0.09/vCPU-hr + $0.02/GiB-RAM, with committed-use discounts up to 40%. No ops burden on us. |
| **Self-host tier** | **Redpanda** (or Apache Kafka) in the Helm chart | Lightweight, no external cloud dependency; customers run it in their own cluster. |

Why **not Pub/Sub** (GCP's other native option): it's a *different* API, not self-hostable, and not Kafka-replayable in the same way — adopting it would break the one-API portability and undercut the self-host requirement. **Pub/Sub Lite is irrelevant — it is being turned down June 30, 2026.** Managed Service for Apache Kafka is precisely Google's recommended migration target away from Pub/Sub Lite, which reinforces it as the GCP-native default here.

Trade-off we're accepting: Kafka/Redpanda has somewhat higher end-to-end latency than a NATS-class bus (single-digit-ms vs sub-ms differences at p99). That's well within the 2–8 s Broadcast budget, so durability and replayability win here. Keep **per-partition keying by `stream_id`** so each match preserves event ordering, and tune for low-latency (small `linger.ms`, modest batching) rather than max throughput.

Internal request/response between services (e.g. planner → generation) uses **gRPC + protobuf** for typed, low-latency calls; the Kafka/Redpanda log carries the async event/beat flow and the durable history.

## Data stores

- **Live Context / Memory** → **Redis** (keyed per stream; rolling window + recent beats; fast, ephemeral, snapshot-able).
- **Historical & Knowledge Store** → **PostgreSQL** for stats/records, **pgvector** (or **Qdrant**) for semantic retrieval of context.
- **Generated audio** → **object storage** (S3/GCS) for replay/caching; live audio streams directly.
- **Config/personas/adapters** → Postgres + object storage.

## Contracts & schema

- **protobuf** as the single source of truth for the Canonical Event Model and the Beat model — generates Go, Python, and TS types so the seams stay honest across languages.
- **CUE or JSON-Schema** for the customer-facing adapter mapping (declarative, validatable, no recompile).

## Containerization & deployment topology

Everything ships as **OCI containers**, orchestrated by **Kubernetes**, distributed as a **Helm chart** (or Operator). Kubernetes is the primary target for one decisive reason: **self-hosting is a hard requirement**, and a Helm chart is the cleanest "run it in your own infra" artifact — it also gives you GPU node pools and StatefulSets for the latency-sensitive, stateful parts.

Split services by their runtime profile:

**Stateless, bursty (scale-to-zero friendly):** ingestion, generation orchestration, delivery edge. These run happily on **Cloud Run** *or* k8s Deployments. Cloud Run is a great quick-start/hosted-edge option — it now has GA GPU support (NVIDIA L4) and native WebSocket streaming — **but** WebSocket/streaming connections are capped at a 60-minute request timeout, so any long-lived subscriber stream needs client reconnection logic or belongs on k8s. Use **KEDA** (k8s) or Cloud Run's built-in autoscaler, scaling on queue depth / concurrent connections rather than CPU.

**Stateful / latency-sensitive (k8s only):** the State/Context engine, NATS JetStream, Redis. Run as **StatefulSets** with anti-affinity; these don't belong on scale-to-zero serverless.

**GPU workloads (self-hosted LLM/TTS):** k8s **GPU node pools** with the NVIDIA device plugin; serve open models via **vLLM/TGI** (LLM) and a TTS server. Cloud Run GPUs (L4, GA, limited regions incl. Mumbai) work for bursty/stateless inference, but heavy multi-model GPU serving is better pinned to k8s nodes you control.

### Recommended split (decisions locked)
- **GKE is the default hosted target.** Stateful spine (state engine, Redpanda, Redis) + GPU serving run as GKE workloads.
- **Cloud Run is the preferred edge** for the stateless services (ingestion, generation orchestration, delivery edge) to get scale-to-zero economics and low ops — with the 60-min WebSocket cap handled by client reconnection. Where a Cloud Run constraint bites (long-lived stateful streams), that service falls back to GKE.
- **Everything must also deploy to plain k8s.** The same containers ship as a single **Helm chart** so the whole system (including the Cloud-Run-preferred services running as ordinary k8s Deployments) comes up on any conformant cluster for the self-host tier, with provider abstractions pointed at open-source LLM/TTS so the customer needs no cloud AI dependency. Practical rule: **don't let a service depend on a Cloud-Run-only feature** — keep them portable so the GKE/self-host path is always a config switch, not a rewrite.

### Cross-cutting
- **Observability:** OpenTelemetry tracing across the chain (you'll need per-beat latency breakdowns to defend the 2–8s budget), Prometheus + Grafana, structured logs.
- **CI/CD:** container build per service, image scanning, Helm-based GitOps (Argo CD/Flux).
- **Cost control:** tier routing (cheap model for low-significance beats) + GPU autoscaling + audio caching are the three biggest levers.

## Pragmatic "start here" for the v1 live demo

Don't build the full polyglot mesh to prove the concept. For Phase 0–1:

1. **One Go service** for ingest + state + pacer + delivery (split later).
2. **One Python service** for generation + TTS — **`claude -p`** for the LLM and **Kokoro-82M** for TTS (both run with no GPU), behind the provider abstractions.
3. **Redpanda** (Kafka API) between them; **Redis** for live state; **Postgres/pgvector** for history.
4. **TypeScript** demo client for synced text + audio playback.
5. **Run the whole thing in docker-compose on a laptop first** — no GPU, no cloud, no k8s. Everything here (Redpanda, `claude -p`, Kokoro) is laptop-friendly by design. Promote to GKE (Managed Kafka, CosyVoice2 on a GPU node, Claude API) only once the local loop is convincing.

That's a two-binary system you can stand up fast, and the protobuf contracts mean you can later peel ingest, delivery, and the pacer into separate Go services — or rewrite the pacer in Rust — without a rewrite elsewhere.

## Decisions locked (this session)

- **Messaging:** **Kafka API everywhere**; broker per environment — **Redpanda** for local/dev/self-host, **Google Cloud Managed Service for Apache Kafka** as the GKE/production default. Pub/Sub avoided (breaks portability); Pub/Sub Lite dead June 2026. ✔
- **LLM:** start with **`claude -p`** (local), move to **Claude Messages API** (streaming) for prod, **Gemini** later — all behind one abstraction. ✔
- **TTS:** **open-source**, local-first: **Kokoro-82M** to bring the pipeline up, **CosyVoice2** (~150ms streaming) as the real-time default, **F5-TTS/Fish Speech** for voice cloning. (Whisper is ASR, not TTS — not used.) ✔
- **Primary hosted target:** **GKE**. ✔
- **Edge:** **Cloud Run preferred** for stateless services, **but everything also deploys to k8s** via one Helm chart — no Cloud-Run-only dependencies. ✔
- **Languages:** **Go-first**; Python for model services; TS for SDK. **Rust only as a last resort** if Go can't meet a specific hot-path target. ✔
- **Operational params (concurrency, Kafka partitions/retention, GPU sizing, beat rate, tier/latency):** **all configurable with defaults**, never hardcoded — same artifacts scale from laptop to GKE. ✔

## Configurable operational parameters

Both concurrency and retention are **config-driven, not hardcoded** — exposed per deployment (and where it makes sense, per stream/tenant) via Helm values + runtime config, with safe defaults so the laptop demo and a large hosted cluster use the same code.

| Parameter | Scope | Default (starting point) | Notes |
|---|---|---|---|
| **Concurrent streams** | deployment | small (laptop/demo) | Drives autoscaling targets; no fixed cap in code. |
| **Kafka partitions per topic** | deployment / topic | modest, keyed by `stream_id` | Raise to scale concurrency; ordering preserved per stream. |
| **Consumer/worker replicas** | per service | KEDA/HPA on queue depth & connections | Scales ingestion, generation, delivery independently. |
| **GPU node pool size** | deployment | 0 locally (CPU TTS) / 1+ on GKE | Sized to TTS/LLM load; autoscaled. |
| **Event-log retention** | deployment / topic | e.g. 7 days hot on Kafka | Beyond retention, archive to object storage for long-term replay/history. |
| **Per-stream beat rate / significance threshold** | per stream/tenant | medium | Controls commentary volume and cost. |
| **Intelligence tier & latency budget** | per stream/event | Broadcast (2–8s) | The cost/richness dial from the design doc. |

Principle: anything that varies by scale, cost, or customer is a **configuration value with a default**, never a code constant — so the same artifacts run from laptop to hosted GKE without forking.

## Remaining questions (for next session)

- None blocking. Specific *default values* for the table above get tuned once we see real load from the v1 demo.

---

Sources: [Cloud Run GPU GA](https://cloud.google.com/blog/products/serverless/cloud-run-gpus-are-now-generally-available), [Cloud Run WebSockets](https://docs.cloud.google.com/run/docs/triggering/websockets), [Cloud Run request timeout](https://docs.cloud.google.com/run/docs/configuring/request-timeout), [Cloud Run GPU docs](https://docs.cloud.google.com/run/docs/configuring/services/gpu), [NATS vs Kafka vs Redis Streams 2026](https://dev.to/young_gao/real-time-event-streaming-kafka-vs-redis-streams-vs-nats-in-2026-34o1), [NATS and Kafka compared](https://www.synadia.com/blog/nats-and-kafka-compared)

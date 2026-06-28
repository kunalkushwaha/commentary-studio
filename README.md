<div align="center">

# 🎙️ Commentary Studio

**A real-time, domain-agnostic commentary engine.**
Feed it a structured event stream (a cricket ball, a football goal, a stock tick) and it produces **synchronized live text + audio commentary** — in any language, any persona, any voice.

[![Commentary Studio demo](docs/assets/demo.gif)](docs/assets/demo.mp4)

🔊 **[▶ Watch the highlights with sound](docs/assets/demo.mp4)** — real AI commentary, *spoken* (massy-english persona · Kokoro voice · `claude -p` text)

</div>

---

Live sport (and any event feed) generates rich structured data, but turning that data into *engaging, human-feeling narration* is hard, expensive, and bespoke. Commentary Studio is the missing **orchestration layer** between a live feed and modern LLM/TTS models: it handles windowing, context retrieval, significance scoring, pacing, persona, and synchronized text+audio delivery in real time.

It runs end-to-end **on a laptop** — no GPU, no cloud — and ships as the same artifacts you self-host on Kubernetes.

```bash
make up          # start the local stack (Redpanda, Redis, Postgres, MinIO)
make demo-live   # replay a match → live spoken commentary in your browser
# open http://localhost:8000  →  click Connect / ▶ Play feed
```

> 🎧 The demo speaks real commentary like:
> *"OH, HE'S DONE IT! Kohli rocks back and pulls Bumrah into the heavens — that's six, glorious six, sailing into a roaring full house! 182 for 5, just four runs required now!"*

---

## ✨ What it does

- **Domain-agnostic core** — cricket and football today, *anything* structured via a small adapter. One reasoning pipeline, many adapters.
- **Synchronized text + audio**, both first-class. Captions lead; audio follows and stays in sync.
- **Tiered intelligence** — Template → Light-AI → Analytical+Historical → Full-LLM, auto-selected by how big the moment is.
- **Significance-aware pacing** — a real-time scheduler that lets a wicket *barge in* over filler and drops beats that would talk over the live action.
- **Personas & emotion** — measured anchor, hype-man, or a *massy* Ashes-style entertainer; voice modulates excited / dramatic / tense / disappointed by the moment.
- **Any language on demand** — validated in English, Hindi, Spanish (no per-language build).
- **No hallucinated facts** — a grounding filter rejects any stat not present in the event/context.
- **Pluggable everything** — LLM and TTS sit behind narrow interfaces; swap a backend with one env var.

## 🧱 Architecture

A streaming chain decoupled by a Kafka-API log (Redpanda locally), with a Go spine for the real-time work and a Python service for the model work:

```
                    ┌──────────────────────── Go spine (one binary, subcommands) ────────────────────────┐
 raw feed ──▶ ingest/adapter ──▶ cs.events ──▶ state + significance + pacer ──▶ cs.beats
   (webhook / file / replay)        (Redpanda)      (Redis · score · schedule)        │
                                                                                        ▼
                                                              Python generation: prompt → LLM → safety
                                                              filter → TTS → object store (MinIO)
                                                                                        │
 browser ◀── SSE delivery ◀── cs.beats.rendered ◀──────────────────────────────────────┘
   (SDK / demo page)            (Go spine)
```

| Stage | Language | What it does |
|---|---|---|
| Ingest · Adapter · State · Significance · Pacer · Delivery | **Go** | concurrency-heavy real-time spine |
| Prompt · LLM · Safety filter · TTS · Storage | **Python** | the model work (LLM + TTS abstractions, retrieval) |
| Client / widget | **TypeScript** | SSE subscription, synced text + audio playback |

Service seams are **protobuf** contracts (`Event`, `Beat`) so any service is rewritable in another language without touching its neighbours.

## 🚀 Quickstart

**Prereqs:** Docker (running), Go 1.25+, Python 3.9+, Node 16+. (macOS gives you the free `say` voice out of the box.)

```bash
make up            # boot Redpanda + Redis + Postgres(pgvector) + MinIO
make demo-live     # replay a match end-to-end → spoken commentary in the browser
# → open http://localhost:8000, click Connect, then ▶ Play feed
make down          # stop (keeps data) ·  make nuke removes volumes too
```

`make help` lists every target. The full demo runbook (all backends, voices, personas, real match data, troubleshooting) is in **[docs/demo.md](docs/demo.md)**.

## 🎛️ The live demo — pick your flavor

Everything is an env var in front of `make demo-live`:

```bash
# Fast & local (instant text, real spoken voice via macOS `say`):
make demo-live

# Rich commentary via the Claude CLI, fast local Kokoro voice, longer calls:
CS_LLM_BACKEND=claude_cli CS_TTS_BACKEND=kokoro CS_BEAT_TARGET_WORDS=45 make demo-live

# Replay a REAL recorded match (England v Sri Lanka T20, from Cricsheet):
SAMPLE=data/samples/real_eng_sl_finish.jsonl STREAM=real-1490677 make demo-live
```

| Knob | Options | Default | Effect |
|---|---|---|---|
| `CS_LLM_BACKEND` | `template` · `claude_cli` · `claude_api` · `ollama` · `gemini` | `template` | who writes the words |
| `CS_TTS_BACKEND` | `say` · `kokoro` · `qwen3` · `tone` · `cosyvoice2` · `f5` | `auto` (→ `say` on macOS) | the voice |
| `CS_BEAT_TARGET_WORDS` | `0` … `~70` | `0` | `0`=one-liner; bigger = richer multi-sentence calls |
| `CS_SINGLE_TIER` | `true` · `false` | `true` | `false` lets marquee moments get the longest/Full-LLM calls |
| `DELAY` | e.g. `8s` | `3s` | replay cadence (one ball every N) |
| `SAMPLE` / `STREAM` | a `.jsonl` + its stream id | the demo over | which match to replay |

**Personas** (per-stream, in the `streams` registry table): `neutral-en-anchor`, `excited-en-hype`, `massy-english` (Ashes-style entertainer), `excited-hi-anchor` (Hindi), `massy-indian`, `legend-clone`.

**Audition a voice** without the full pipeline: `make tts-test BACKEND=kokoro` (or `say` / `qwen3`).

See **[docs/demo.md](docs/demo.md)** for the TTS comparison (speed vs quality), the Kokoro/Qwen3 one-time setup, persona switching, and the "I can't hear sound" checklist.

## 📂 Repository layout

```
spine/         Go service — ingest, adapter, state, significance, pacer, delivery, auth, registry, metrics
generation/    Python service — prompt builder, LLM + TTS provider abstractions, safety filter, retrieval
sdk/           TypeScript client/widget + the browser demo page
proto/         protobuf contracts (Event, Beat) — the single source of truth for the seams
deploy/        docker-compose (local) + Helm chart (self-host) + GKE overlay
data/samples/  replay data (hand-authored + real Cricsheet matches)
scripts/       demo-live, tts-test, cricsheet converter
docs/          architecture, adapters, demo runbook, topics
```

## 🧪 Testing

```bash
cd spine && go test ./...                          # Go (build + vet + unit)
cd generation && .venv/bin/python -m pytest        # Python
cd sdk && npm run build                            # TypeScript typecheck/build
```

## 📦 Deployment & self-host

Everything ships as OCI containers in a single **Helm chart** — the same artifacts run from a laptop to a hosted cluster, with provider abstractions pointed at open-source LLM/TTS so no cloud AI dependency is required.

```bash
make images        # build spine + generation images
make helm-lint     # lint + render the chart
# Local self-host on kind:  see deploy/local/k8s-infra.yaml + docs/deploy.md
```

GKE overlay (Managed Kafka, GPU node pool, Cloud SQL/Memorystore/GCS) lives in `deploy/helm/commentary-studio/values-gke.yaml`.

## 📌 Project status

All five phases are built and validated locally — see **[TASKS.md](TASKS.md)** for the per-task log and changelog.

| Phase | What |  |
|---|---|---|
| 0 Spine | replayed pipeline → text + audio | ✅ |
| 1 Live demo | live ingestion, pacer preemption, latency budget, personas, emotion, real recorded data | ✅ |
| 2 Breadth | football, 4 intelligence tiers, pgvector retrieval, any-language, Kokoro/Qwen3/CosyVoice2/F5 backends | ✅ |
| 3 Productize | multi-tenant auth + registry, SDK, Helm, adapter guide, Claude-API/Gemini/Ollama backends | ✅ |
| 4 Scale | Prometheus metrics, tier-routing + audio-cache cost levers, KEDA autoscaling | ✅ |

Gated only on external inputs: a GPU (CosyVoice2/F5/local-Qwen at speed), a cloud cluster (apply the GKE overlay), a production feed provider, and a few product/licensing decisions.

## 📚 Docs

| Doc | What |
|---|---|
| [docs/sdk.md](docs/sdk.md) | **SDK & developer guide** — consume it as a library (TS SDK + raw API) |
| [docs/demo.md](docs/demo.md) | Full demo runbook — every backend, voice, persona, troubleshooting |
| [docs/deploy.md](docs/deploy.md) | Deployment & self-host — docker-compose, Helm on k8s, GKE overlay |
| [docs/adapters.md](docs/adapters.md) | How to author a new domain adapter |
| [docs/topics.md](docs/topics.md) | Kafka topics & keying |
| [Commentary-Studio-Design.md](Commentary-Studio-Design.md) | Problem/solution design doc |
| [Commentary-Studio-Tech-Stack.md](Commentary-Studio-Tech-Stack.md) | Locked technology + deployment decisions |
| [TASKS.md](TASKS.md) | Build task log + changelog |

## License

MIT — see [LICENSE](LICENSE).

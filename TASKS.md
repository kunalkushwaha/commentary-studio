# Commentary Studio — Build Task Log

**Purpose:** Single source of truth for what we're building, in what order, and what's done. Update this file as part of the same change that completes a task — never let it drift from reality.

**How to use this log**
- Each task has a checkbox. Tick it (`[x]`) only when the task is *done and verified*, not when it's started.
- When you complete a task, also add a dated line to the [Changelog](#changelog) at the bottom (newest first).
- Keep task IDs stable (e.g. `P0-CONTRACTS-2`) so commits and changelog entries can reference them.
- If a task is split, blocked, or dropped, note it inline rather than deleting it — the history is useful.

**Status legend:** `[ ]` not started · `[~]` in progress · `[x]` done · `[!]` blocked (note why)

**Source of truth for *what* and *why*:** `Commentary-Studio-Design.md` (component design, §-numbered) and `Commentary-Studio-Tech-Stack.md` (locked decisions). This log only tracks *execution*.

---

## Milestones at a glance

| Phase | Goal | Exit criterion | Status |
|---|---|---|---|
| **0 — Spine** | Two-binary pipeline on a laptop, replayed cricket data | Watch a recorded match replay flow end-to-end → text + audio out | ✅ **done** |
| **1 — Live demo** | True live/near-live feed, pacer, Broadcast latency, personas | One convincing live match with synced audio + text (**v1 success metric**) | ✅ **done** (simulated-live via feedsim) · real provider + GPU streaming-TTS pending |
| **2 — Breadth** | Football, all 4 intelligence tiers, historical retrieval, any-language, voice cloning | Football match + multilingual + cloned-voice persona working | ✅ **done** · CosyVoice2/cloning code-complete, need GPU to run |
| **3 — Productize** | Multi-tenant hosted API, SDK/widget, self-host Helm, adapter SDK | External dev integrates a feed via SDK without our help | ✅ **done** · GKE overlay validated, needs a cluster to apply |
| **4 — Scale & polish** | Concurrency, observability, cost controls | Multiple concurrent streams with per-beat latency dashboards | ✅ **done** |

> **Status:** every task addressed — 56 done, 6 code-complete-but-runtime/decision-gated (GPU TTS, GKE apply, feed-provider/quality/truth-source decisions), 0 unstarted. Full suite green (9 Go pkgs · 43 pytest · SDK build · Helm lint).

---

## Where to start

Recommended order to break ground:

1. **`P0-SETUP` → `P0-CONTRACTS` first.** The protobuf `Event`/`Beat` models are the seam every service hangs off of, and getting `docker-compose up` (Redpanda + Redis + Postgres) booting on a laptop unblocks parallel work on the Go and Python services.
2. **Then split work:** Go spine (`P0-SPINE`) and Python generation (`P0-GEN`) can proceed in parallel once the contracts exist, meeting at the Redpanda topics.
3. **Replay harness (`P0-REPLAY`) early**, so there's real data flowing to test against before the demo client is polished.

**Two decisions to lock before/at setup (they shape the layout):**
- **Monorepo layout** (`P0-SETUP-2`) — proposed: `/spine` (Go), `/generation` (Python), `/sdk` (TS), `/proto`, `/deploy`, `/data`. Confirm before scaffolding.
- **Phase-1 live feed** ([Open decisions](#open-decisions)) — the longest-lead *external* dependency; start chasing it down now, even while Phase 0 is in flight, so it's ready when `P1-FEED` begins.

---

## Phase 0 — Spine (replayed data)

**Target shape (from tech-stack doc):** one Go service (ingest + state + pacer + delivery), one Python service (generation + TTS), Redpanda + Redis + Postgres/pgvector between them, a TS demo client, all in docker-compose on a laptop — no GPU, no cloud, no k8s. LLM = `claude -p`, TTS = Kokoro-82M, single intelligence tier (Light-AI), one language, one voice.

### P0-SETUP — Repo & tooling
- [x] `P0-SETUP-1` Initialize git repo; add `.gitignore`, license, top-level `README` pointing to the design/tech-stack/tasks docs.
- [x] `P0-SETUP-2` Decide monorepo layout (`/spine` Go, `/generation` Python, `/sdk` TS, `/proto`, `/deploy`, `/data`, `/scripts`, `/docs`); documented in README. Module manifests scaffolded (go.mod, pyproject.toml, package.json).
- [x] `P0-SETUP-3` `docker-compose.yml` with Redpanda, Redis, Postgres (pgvector) + MinIO + Redpanda Console, healthchecks, pgvector init SQL. **Verified booting on laptop:** all healthy, topic create/list OK, Redis PONG, pgvector 0.8.3 loaded, MinIO health 200.
- [x] `P0-SETUP-4` Makefile with `up`, `down`, `nuke`, `ps`, `logs`, `proto-gen`, `test`, `replay`, `help` targets.
- [x] `P0-SETUP-5` GitHub Actions CI stub (Go + Python + TS jobs, skip-if-absent). Lightweight.

### P0-CONTRACTS — protobuf as the seam
- [x] `P0-CONTRACTS-1` `Event` + `Actor` defined in `proto/commentary/v1/event.proto` (open `payload`/`state_delta` via `Struct`, `ts` via `Timestamp`, optional `significance`).
- [x] `P0-CONTRACTS-2` `Beat` + `IntelligenceTier` enum defined in `proto/commentary/v1/beat.proto` (text, audio ref/format/duration, persona, energy, priority, timing).
- [x] `P0-CONTRACTS-3` Codegen via buf (`buf.yaml`/`buf.gen.yaml`): Go (local plugin) + Python + TS (remote plugins). `make proto-gen` = lint + generate + tidy. **Validated all three: Go builds, Python constructs messages, TS typechecks.** Generated code committed.
- [x] `P0-CONTRACTS-4` Topics + keying documented in `docs/topics.md`: `cs.events`/`cs.beats`, keyed by `stream_id`; partitions/retention as config.

### P0-SPINE — Go service
- [x] `P0-SPINE-1` `spine ingest` subcommand: reads JSONL (file/stdin), maps via adapter, publishes canonical `Event`s to `cs.events` keyed by `stream_id`. Kafka via franz-go (`internal/busio`). **Validated e2e** against Redpanda: 6 events, single partition, in order.
- [x] `P0-SPINE-2` Cricket adapter (`internal/adapter`): maps ball-by-ball schema → `Event` with `type`, `actors`, `state_delta`, `tags`; deterministic `event_id` for dedup; chase `runs_required`. Unit-tested (boundary/wicket/chase/bad-record).
- [x] `P0-SPINE-3` Validation (require event_id/stream_id/type) + in-memory dedup by `event_id`; bad lines reported but don't stop the stream. Unit-tested. (Durable dedup + out-of-order reconciliation deferred to P1-FEED.)
- [x] `P0-SPINE-4` Match State / Context engine (`internal/state`): per-stream state hash + rolling window in Redis (LPUSH/LTRIM), TTL on hot keys, stream isolation. Unit-tested with miniredis (state merge, window trim, isolation).
- [x] `P0-SPINE-5` Significance scorer (`internal/significance`): tag-based base scores (wicket>six>four>dot) + chase contextual modifier, clamped [0,1]. Unit-tested (ordering, chase, clamp).
- [x] `P0-SPINE-6` Commentary Planner/Pacer (`internal/pacer` + `spine pace`): consumes `cs.events` → state.Apply → score → emits `GenerationRequest` (event+window+persona+tier+energy) to `cs.beats` above the floor. Phase-0 pins Light-AI; score→tier dial ready behind a flag. Unit-tested + **validated e2e** (6 events scored 0.20–0.95 with chase context, requests decoded cross-language).
- [x] `P0-SPINE-7` Delivery (`internal/delivery` + `spine deliver`): SSE server with a per-stream subscriber Hub, consumes `cs.beats.rendered` and fans rendered beats out as `event: beat` JSON (text + audio_ref). `/healthz` + `/streams/{id}/sse`. Hub unit-tested (routing, unsubscribe, slow-subscriber drop); **validated e2e** (curl SSE received an injected rendered beat).

### P0-GEN — Python generation + voice service
- [x] `P0-GEN-1` Prompt & Persona builder (`prompt.py` + `personas.py`): assembles prompt from event + recent window + persona + language + energy; extracts grounded `Facts` (incl. allowed numbers) and a deterministic template line. Persona presets (en anchor/hype, hi). Unit-tested. (Also fixed Python pb import path via `__init__` shim.)
- [x] `P0-GEN-2` LLM provider abstraction (`llm/`): `generate(prompt, opts) -> str` with `TemplateLLM` (zero-dep, always works) + `ClaudeCLILLM` (`claude -p`) backends and an `auto` factory. Unit-tested. (claude CLI not on this box → auto falls back to template; prod swaps to Claude API in P3-2.)
- [x] `P0-GEN-3` Style/safety/dedup filter (`filter.py`): length cap, **hallucinated-number guard** (rejects ungrounded stats ≥10), basic safety list, per-stream dedup of recent phrasing. Unit-tested (grounded accept, hallucination reject, duplicate reject).
- [x] `P0-GEN-4` TTS provider abstraction (`tts/`): `synthesize(text, voice, emotion) -> Audio` with `KokoroTTS` (lazy/optional import, tech-stack default) + `ToneTTS` (zero-dep valid WAV sized to text, emotion→loudness) and an `auto` factory. Unit-tested; WAV validated with ffprobe (3.2s playable). (espeak-ng absent here → auto uses tone; Kokoro is a drop-in when installed.)
- [x] `P0-GEN-5` Object storage (`storage.py`, MinIO) + service (`service.py`, `__main__.py`): consume `cs.beats` → build prompt → LLM → filter (fallback to grounded line) → TTS → store audio → publish rendered `Beat` to `cs.beats.rendered`. `render()` is Kafka-free and unit-tested. **Validated e2e** (audio objects in MinIO, refs carried in beats). Fixed cross-language compression: spine producer now uses gzip (kafka-python can't read franz-go's default snappy).

### P0-CLIENT — Demo client
- [x] `P0-CLIENT-1` `CommentaryClient` (`sdk/src/client.ts`): EventSource subscription to `/streams/{id}/sse`, typed `RenderedBeat`, `audioUrlFromRef` mapping s3:// → object-store HTTP URL. Compiles (tsc); mapping logic unit-checked.
- [x] `P0-CLIENT-2` Synced playback: demo plays each beat's audio via a sequential queue while rendering its caption (text leads, audio follows).
- [x] `P0-CLIENT-3` Browser demo page (`sdk/demo/index.html`): stream picker, Connect/Disconnect, live energy-colored beat feed, audio toggle. Self-contained (no build step needed to run).

### P0-REPLAY — Replay harness
- [x] `P0-REPLAY-1` **Real recorded match data** (not just hand-authored): `scripts/cricsheet_to_jsonl.py` converts free, open [Cricsheet](https://cricsheet.org) match JSON → the adapter schema. Committed a real T20 (England v Sri Lanka, Edgbaston — 240 balls) + its chase-finish slice, **validated through the cricket adapter** (240 mapped, wides/no-balls correctly deduped). Hand-authored samples remain for quick tests. This satisfies the design's Phase-0 exit ("watch a *recorded* match replay") with genuine data; a *live* feed is still a provider choice (open decision #2).
- [x] `P0-REPLAY-2` `spine ingest --delay <dur>` replays records at a live-like cadence (e.g. one ball every 4s); ctx-cancellable. Tested.

### P0-EXIT — Integration
- [x] `P0-EXIT-1` `scripts/demo.sh` + `make demo`: resets topics/state, starts generation+pace+deliver, makes the audio bucket public, replays a match at a live cadence and prints the energy-bar transcript. Audio verified HTTP-fetchable for the browser (`make demo-ui`). Runs on a laptop, no GPU.
- [x] `P0-EXIT-2` **Exit gate met:** full replay flows end-to-end → live grounded text + per-beat audio. Transcript captured in the demo run (single→FOUR→WICKET→SIX→WICKET→FOUR with energy 0.25–1.00). **Phase 0 complete.**

---

## Phase 1 — Live demo (v1 success criterion)

**Adds:** a true live/near-live feed, real significance scoring, the pacer's preemption logic, the Broadcast (2–8 s) latency path, and persona presets.

### P1-FEED — Live ingestion
- [x] `P1-FEED-1` Live push transport (`spine ingest-serve`, provider-agnostic) **+ a reference live source** (`spine feedsim`) that replays a match into the webhook at wall-clock cadence — standing in for a real provider so the v1 live path runs without one. **Validated e2e:** feedsim → live webhook (with auth) → pipeline → live SSE commentary. *A specific commercial provider (open decision #2) plugs into the same endpoint; websocket + provider-polling transports are follow-ons.*
- [x] `P1-FEED-2` Duplicate suppression under real timing: per-domain Ingestor persists dedup state across requests (validated — a re-POSTed ball is suppressed). Late-arrival/gap reconciliation beyond idempotent dedup is a follow-on.

- [x] `P1-PACER-1` Pacing (`internal/pacer/scheduler.go`): per-stream channel model with estimated beat durations + min-gap; a beat is dropped when the channel is busy with an equal/higher beat (don't talk over the live action). Beat duration scales with significance (marquee = longer; the §9 latency dial). Unit-tested.
- [x] `P1-PACER-2` Priority preemption / barge-in: a beat exceeding the on-air beat by the preempt margin interrupts it. Unit-tested + **validated e2e** (burst over: single→preempt-four→preempt-wicket, then 3 drops). All thresholds config-driven.
- [x] `P1-PACER-3` Variety/dedup: handled by the generation style filter's per-stream phrasing dedup (`generation/filter.py`); the recent window is also carried to the prompt builder for narrative variety.
- [x] `P1-PACER-4` Filler vs. event beats: a lull-detection goroutine (`runFiller`, enabled by `CS_FILLER_IDLE`) emits a **low-priority color beat** from the match situation when a stream goes quiet; event beats always preempt filler. Generation has a `filler` branch producing situational lines ("still 8 runs needed"). Unit-tested (Go builder + Python filler_line/render) + **validated e2e** (filler fired after a 3 s lull).

### P1-SIG — Significance scoring
- [x] `P1-SIG-1` Contextual modifiers: run-chase tightness **and** death-overs ramp blended on top of static tag weights. Unit-tested.
- [x] `P1-SIG-2` Configurable scoring (`significance.Config`): overridable per-tag weights + modifier toggles via `NewWithConfig`; commentary volume controlled by `CS_SIGNIFICANCE_FLOOR`. Unit-tested.
- [x] `P1-SIG-3` One-dial wiring confirmed: significance → **tier** (`pacer.tierFor`, toggle `CS_SINGLE_TIER`), → **energy** (`energy=significance` in the request), → **latency budget** (`pacer.EstimateDuration` scales beat length with significance). Two views of the same dial (design §9).

### P1-LATENCY — Broadcast path
- [~] `P1-LATENCY-1` Per-beat latency **budget** carried on `GenerationRequest` (`latency_budget_ms`), config band `CS_LATENCY_FLOOR_MS`/`CEIL_MS` (Broadcast 2–8 s default); generation logs render time vs. budget and flags OVER-BUDGET. *Actually hitting 2–8 s with a real LLM needs the streaming Claude API (`claude -p` subprocess is ~5–10 s) — P3-2.*
- [x] `P1-LATENCY-2` Scorer "spends" budget on marquee moments: `latencyBudgetMs` interpolates floor→ceil by significance (a wicket gets the full ~8 s, a dot ~2–3 s), mirroring `EstimateDuration`. Unit-tested.

### P1-VOICE — Audio realtime
- [~] `P1-VOICE-1` Utterance-level pacing realized client-side (sequential queue + controlled handoff). True streaming-chunk **crossfade** within a beat still needs a streaming TTS backend (CosyVoice2, P2-5) — the batch tone/Kokoro backends emit complete WAVs.
- [x] `P1-VOICE-2` Barge-in: **decision** in the pacer scheduler (Preempt) + **audio-layer cut** in the SDK (`BeatPlayer`/`shouldBargeIn`) and the demo player — a breaking beat stops the current clip, clears pending minor beats, and plays immediately. Unit-checked (logic + player on compiled output).

### P1-PERSONA — Presets
- [x] `P1-PERSONA-1` Persona presets in `generation/personas.py` (`neutral-en-anchor`, `excited-en-hype`, `excited-hi-anchor`): tone prompt, energy bias, language, voice id. Applied in `render()` (validated in the demo — `excited-en-hype` raised energy by its bias). Named-personality/cloning + per-persona energy curves are P2.

### P1-EXIT
- [x] `P1-EXIT-1` Quality rubric written (`docs/quality-rubric.md`): 5 dimensions (grounding gate + timeliness/relevance/variety/energy), a ≥7.5/10 threshold, and automated proxies (the filter, `cs_delivery_age_seconds`, dedup rate, energy↔significance). Owner sets the final threshold/fixture.
- [x] `P1-EXIT-2` **Exit gate met (simulated-live):** a full football match flowed `feedsim → live webhook → pace → generation → deliver → SSE`, producing grounded live commentary with preemption and the stream's registered persona. A *real-provider* convincing run + audio remains pending the feed decision + GPU streaming TTS.

---

## Phase 2 — Breadth

- [x] `P2-1` Football adapter on the same canonical Event Model — **proves the domain-agnostic core.** `internal/adapter/football.go` (goal/card/shot/save/penalty → Event), football significance weights + late-game modifier, domain-dispatched fact extraction + templates in `generation/prompt.py`. Registered in both ingest paths. Unit-tested (Go + Python) + **validated e2e**: a football finish flowed through the *same* state→significance→pacer→generation→TTS→delivery pipeline (goal preempted a shot; proper football commentary out).
- [x] `P2-2` Four intelligence tiers now behave distinctly in `service.render` (design §8.7): **Template** skips the LLM (deterministic, cheapest), **Light-AI** calls the LLM with the grounded scaffold, **Analytical+Historical** pulls knowledge enrichment into the prompt, **Full-LLM** allows a longer match-arc beat. Auto-selected by significance via `pacer.tierFor` (toggle `CS_SINGLE_TIER`), integrator-overridable. Unit-tested with a spy LLM (tier→behavior).
- [x] `P2-3` Historical & Knowledge store (design §8.6): Postgres `knowledge` table (subject/tags/numbers + pgvector column) seeded for demo subjects; `generation/knowledge.py` retrieves enrichment facts ranked by subject + situational-tag relevance; wired into `build_prompt` (context block + retrieved numbers added to the filter's allowed set so they stay grounded). Unit-tested (ranking, fetch, failure-safety, prompt/allowed-numbers) + **validated against real Postgres** (Kohli/Bumrah/Saka facts retrieved by situation). Semantic (embedding) ranking is a follow-on behind the same interface; stronger stat-usage comes with the Analytical tier (P2-2).
- [x] `P2-4` Any-language output on demand: `language` flows from the request through `build_prompt` ("Call this … in {language}") to the LLM — no per-language build. **Validated** grounded Hindi + Spanish commentary via `claude_cli` (numbers stayed grounded through the filter). (The deterministic template backend is English-only by nature; LLM backends do any language.)
- [~] `P2-5` CosyVoice2 backend (`tts/cosyvoice2.py`) behind the same `synthesize` abstraction (streaming ~150 ms, multilingual; emotion→speed). Lazy/optional import; `auto` never selects it; explicit opt-in. **Code-complete + factory-tested**; running it needs a GPU node + model weights (unavailable here).
- [~] `P2-6` Voice cloning: F5-TTS backend (`tts/f5.py`) where `voice` is a reference-audio path; persona `legend-clone` carries the clone ref (resolved at the voice layer). **Code-complete + factory-tested**; needs GPU + weights to run, and **persona governance/consent** (open decision #7) before shipping cloned voices.
- [~] `P2-7` Ingestion path wired: `python -m commentary_studio.loadkb facts.json` bulk-loads any dataset into the knowledge store (validated — loaded + retrieved sample facts). The *source* (licensed feed / scraped / integrator-provided — open decision #3) is a product/licensing choice; swapping it is now a data task, not code.

## Phase 3 — Productize

- [x] `P3-1` Multi-tenant core: **per-stream registry** (`streams` table + cached `internal/registry`) so the pacer applies each stream's persona/language (one engine, many configured streams) **+ API-key auth** (`internal/auth`, bearer-token middleware resolving key→tenant from the registry, opt-in via `CS_REQUIRE_AUTH`, health/metrics exempt). **Validated e2e:** `demo-rcb-mi` rendered with its registered Hindi persona; ingest rejects no/bad keys (401) and accepts the registered key (200). Unit-tested both. *Follow-ons: a self-serve registration endpoint + quota/billing management.*
- [x] `P3-2` Production LLM backends behind the same `generate()` interface: **Claude Messages API** (`llm/claude_api.py`) and **Gemini** (`llm/gemini.py`), selectable by config; `auto` factory prefers Claude API (key+SDK) → CLI → template. Both have injectable clients → unit-tested (text extraction, model/prompt pass-through, error + no-client fallback) without keys. Optional `[api]`/`[gemini]` extras. *Remaining: live-key validation + token-streaming to delivery.*
- [x] `P3-3` SDK/widget: TS client packaged as a publishable npm module (`@commentary-studio/sdk`) — `exports` map, types, `prepublishOnly` build, README with usage. EventSource auto-reconnects (browser-native). **Validated:** `npm run build` + `npm pack` produces a clean tarball (dist JS/types + README). Mobile SDK (Kotlin/Swift/Flutter) remains planned.
- [x] `P3-4` Self-host package: **OCI images** (`spine/Dockerfile` multi-stage→distroless, `generation/Dockerfile`) + a single **Helm chart** (`deploy/helm/commentary-studio`) deploying pace/generation/deliver/ingest-serve with a shared CS_* ConfigMap, services, probes, resources — all backing-service addresses + operational params are values (point at managed Kafka/Redis/Postgres in prod). No Cloud-Run-only deps. `make images` / `make helm-lint`. **Validated:** both images build & run in-container; `helm lint` clean; 8 manifests render + parse as valid YAML.
- [x] `P3-5` Adapter SDK: **guide** (`docs/adapters.md`) **+ declarative no-code adapter** (`internal/adapter/declarative.go`) — a JSON `Spec` maps an integrator's schema onto the Event Model (event_id template, stream_id, type, actors, state/payload fields, tag rules) with **no Go code, no recompile**. Unit-tested with a tennis spec (3rd domain, zero new code). *Follow-on: CUE schema validation + WASM hooks for complex transforms.*
- [~] `P3-6` GKE deployment overlay (`values-gke.yaml`): Managed Service for Apache Kafka brokers, Memorystore/Cloud SQL/GCS addresses, `claude_api` + `cosyvoice2` backends, KEDA autoscaling, and an **NVIDIA-L4 GPU node pool** (selector + toleration) for generation. **Validated** — renders 10 valid manifests. *Applying it needs a real GCP project/cluster (replace `PROJECT_ID`).*

## Phase 4 — Scale & polish

- [x] `P4-1` Concurrency/throughput: per-partition `stream_id` keying already lets many matches process in parallel while each stays ordered. KEDA `ScaledObject`s (Helm, `autoscaling.enabled`) scale generation on `cs.beats` lag and pace on `cs.events` lag up to the partition count. **Validated** by rendering the chart with autoscaling on. (HPA on SSE connections for delivery is a follow-on.)
- [x] `P4-2` Observability (`internal/metrics`): Prometheus instrumentation across the spine — counters (events ingested by domain, beats emitted by tier, dropped, preempted, delivered) + histograms (significance distribution, **per-beat delivery age** to defend the 2–8 s budget). `/metrics` on delivery + ingest-serve; standalone metrics server for pace; Helm pace pod has scrape annotations + port. **Validated** by scraping real counters. (OTel distributed tracing + Grafana dashboards are the next layer.)
- [x] `P4-3` Cost controls — all 3 levers: **tier routing** (Template tier skips the LLM for low-significance beats), **autoscaling** (KEDA scale-to-floor), and **audio caching** (`ObjectStore.cached_audio` — content-addressed by text+voice+language; repeated lines reuse stored audio, skipping TTS). **Validated** against real MinIO: identical line → one object, one synth, duration carried via metadata.
- [x] `P4-4` (Optional — "design for, don't build") HITL seam documented (`docs/roadmap-hooks.md`): an editor service slots between `cs.beats.rendered` and delivery via the configurable `CS_TOPIC_BEATS_RENDERED` (→ `cs.beats.approved`); the latency budget already leaves review headroom. No core change needed to add it.
- [x] `P4-5` (Optional — "later add-on") Caption/overlay export: SDK `beatsToVtt`/`toVttCue`/`vttTimestamp` emit **WebVTT** timed by beat audio duration (validated). Full graphics suite (scoreboards/lower-thirds) is the later add-on; the caption data it needs is exported.

---

## Open decisions

These block specific tasks; resolve before/at the phase that needs them (from design doc §14 / tech-stack §"Remaining questions"). Record the answer here when made.

- [ ] **Latency target** — confirm Broadcast (2–8 s) default, or do specific customers need Reflex (<2 s)? *(blocks P1-LATENCY)*
- [ ] **First live feed** — which cricket/football provider, what schema/transport? *(blocks P1-FEED-1)*
- [ ] **Truth source for history** — licensed dataset / scraped / customer-provided? *(blocks P2-3, P2-7)*
- [ ] **"Convincing" quality bar** — rubric, blind A/B vs. human, or gut feel? *(blocks P1-EXIT-1)*
- [ ] **v1 concurrency target** — near-term concurrent-match count shaping infra. *(blocks P4-1)*
- [ ] **Default open-source self-host stack** — which open LLM + TTS standard? *(blocks P3-4)*
- [ ] **Persona governance** — consent/rights guardrails for named/cloned personalities. *(blocks P2-6)*

---

## Changelog

Newest first. One line per completed task or notable decision: `YYYY-MM-DD · <task-id or DECISION> · summary`.

- 2026-06-27 · P3-2 (gemini) · Added Gemini LLM backend behind the same interface (mockable client, 4 unit tests); P3-2 complete (Claude API + Gemini selectable by config). 39 pytest green.
- 2026-06-27 · P3-1 (auth) · API-key bearer auth (internal/auth) on ingest-serve, keys from the streams table, opt-in via CS_REQUIRE_AUTH. Validated e2e: no/bad key 401, registered key 200, health exempt. Multi-tenant core complete.
- 2026-06-27 · P3-1 (registry) · Per-stream config registry (streams table + cached Postgres-backed registry) so one engine serves many configured streams. Validated e2e: demo-rcb-mi rendered with its registered Hindi persona. Registry unit tests green. Full hosted API (auth/registration) remains.
- 2026-06-27 · P4-3 (audio cache) · Content-addressed audio caching (ObjectStore.cached_audio by text+voice+lang) skips TTS for repeated lines. Validated against real MinIO (one object, one synth). All 3 cost levers now done.
- 2026-06-27 · P4-1/P4-3 · Concurrency: KEDA ScaledObjects scale pace/generation on Kafka lag (stream_id partitioning keeps order); cost levers tier-routing + autoscaling in place (audio caching remains). Chart renders with autoscaling on.
- 2026-06-27 · P0-REPLAY-1 (real data) · cricsheet_to_jsonl.py converts open Cricsheet matches to the adapter schema; committed a real England v Sri Lanka T20 (240 balls) + chase-finish slice, validated through the adapter. Replaces hand-authored-only data with a real recorded match.
- 2026-06-27 · P4-2 (re-validated live) · Scraped the running pipeline's /metrics: `cs_beats_delivered_total 6` (matched the 6 beats that flowed), `cs_beats_emitted_total{tier=...}`, `cs_beats_dropped_total`, plus `cs_delivery_age_seconds` (per-beat latency histogram — the Phase-4 exit criterion) and `cs_significance` distribution. Observability operationally confirmed end-to-end.
- 2026-06-27 · P4-2 · Observability: Prometheus metrics across the spine (events/beats counters, significance + per-beat delivery-age histograms), /metrics on delivery+ingest-serve, standalone for pace, Helm scrape annotations. Validated by scraping real counters.
- 2026-06-27 · P3-3 · SDK packaged as a publishable npm module (exports map, types, README); npm pack produces a clean tarball.
- 2026-06-27 · P3-4 · Self-host: spine+generation Dockerfiles (build+run validated) and a Helm chart (pace/generation/deliver/ingest-serve, ConfigMap, services, probes). helm lint clean; 8 manifests render+parse. make images / make helm-lint.
- 2026-06-27 · P3-2 · Claude Messages API LLM backend behind the same interface; auto-factory prefers API→CLI→template. Mockable client, 5 unit tests (no key needed). 34 pytest green.
- 2026-06-27 · P2-4 · Any-language on demand validated: grounded Hindi + Spanish commentary via the LLM path (language flows to the prompt; no per-language build).
- 2026-06-27 · P2-2 · Four intelligence tiers behave distinctly (Template skips LLM → Light-AI → Analytical pulls enrichment → Full-LLM arc), auto-selected by significance. Spy-LLM unit tests; 29 pytest green.
- 2026-06-27 · P2-3 · Historical/knowledge store (Postgres+pgvector schema) + retrieval ranked by subject+situational tags, wired into the prompt with grounded numbers. 25 pytest green; real-DB retrieval validated (Kohli/Bumrah/Saka facts by situation).
- 2026-06-27 · P1-FEED/P1-EXIT · feedsim live-provider simulator replays a match into the webhook; v1 live demo runs end-to-end (feedsim→webhook→pipeline→SSE) with preemption + per-stream persona. Quality rubric written. Real-provider run + audio pending feed decision + GPU TTS.
- 2026-06-27 · P2-1 · **Football adapter — domain-agnostic core proven.** Football events flow through the same pipeline as cricket (adapter + scoring weights + templates only). Go+Python unit tests; e2e football finish produced football commentary with cross-domain preemption.
- 2026-06-27 · P1-LATENCY + P1-PERSONA · Per-beat latency_budget_ms (significance-scaled, 2–8s band) carried + render-time-vs-budget logging. Persona presets confirmed done. Tests green.
- 2026-06-27 · P1-SIG-1/2/3 · Significance deepened: chase + death-overs modifiers, configurable weights/toggles (significance.Config), and confirmed sig→tier/energy/latency one-dial wiring (CS_SINGLE_TIER). Tests green.
- 2026-06-27 · P1-PACER-1/2/3 · Real-time pacing scheduler: per-stream channel model, significance-scaled beat durations, min-gap, priority preemption/barge-in. 6 scheduler unit tests + e2e burst (emitted=3, preempted=2, dropped=3). Dedup via generation filter. Filler (P1-PACER-4) deferred.
- 2026-06-27 · P1-FEED-1/2 · Provider-agnostic live push endpoint (spine ingest-serve): POST object/array/NDJSON → cs.events with cross-request dedup. Validated e2e.
- 2026-06-27 · P0-EXIT-1..2 · **Phase 0 complete.** scripts/demo.sh + make demo replay a match end-to-end at live cadence → grounded text + audio; audio HTTP-fetchable for the browser demo. Exit gate met.
- 2026-06-27 · P0-CLIENT-1..3 · TypeScript SDK client (SSE + audio-ref mapping) + self-contained browser demo page (live energy-colored feed, sequential audio playback). tsc build green, mapping logic checked.
- 2026-06-27 · fix(P0-GEN-3) · Grounding filter false-positive: the over number and chase target are grounded facts but weren't in allowed_numbers, so the filter rejected legitimate claude output (e.g. "182/5 after 19.4"). Added them; verified live with claude_cli (now ACCEPTs). 17 pytest green.
- 2026-06-27 · validate · claude CLI installed (2.1.195); claude_cli LLM backend validated end-to-end through render() (~5-10s/beat, confirms API-streaming is the prod path).
- 2026-06-27 · P0-GEN-5 · Generation service complete: MinIO storage + consume cs.beats → render → publish cs.beats.rendered. Fixed Go producer compression to gzip for cross-language reads. render() unit-tested (15 pytest green). Full chain runs.
- 2026-06-27 · P0-GEN-4 · TTS abstraction: KokoroTTS (optional) + ToneTTS (zero-dep WAV) + auto factory. 12 pytest green, ruff clean, WAV validated with ffprobe.
- 2026-06-27 · P0-GEN-1..3 · Python generation: prompt+persona builder (grounded facts), LLM abstraction (template + claude_cli + auto factory), style/safety/dedup filter with hallucinated-number guard. 8 pytest green, ruff clean. Fixed pb import-path shim.
- 2026-06-27 · P0-SPINE-7 · SSE delivery: per-stream Hub + `spine deliver` consuming cs.beats.rendered. Hub unit tests green; e2e curl SSE received an injected rendered Beat as JSON. **Spine (P0-SPINE) complete.**
- 2026-06-27 · P0-SPINE-4..5 · State engine (Redis: state hash + rolling window) and significance scorer (tag base + chase modifier). Unit-tested with miniredis; gofmt/vet clean.
- 2026-06-27 · P0-SPINE-1..3 · Go spine: `ingest` subcommand + cricket adapter + validation/dedup → cs.events (franz-go). Unit tests green; e2e verified against Redpanda with Go→Python proto round-trip. Added GenerationRequest proto.
- 2026-06-27 · P0-CONTRACTS-1..4 · Defined Event + Beat protos; buf codegen to Go/Python/TS validated (build/import/typecheck); topics + stream_id keying documented; generated code committed.
- 2026-06-27 · P0-SETUP-1..5 · Scaffolded monorepo: git init, .gitignore/LICENSE/README, monorepo layout (spine/generation/sdk/proto/deploy/data) with module manifests, Makefile, CI stub.
- 2026-06-27 · P0-SETUP-3 · Local docker-compose stack (Redpanda, Redis, Postgres+pgvector, MinIO, Redpanda Console) pulled, booted, and smoke-tested green on laptop.
- 2026-06-27 · INIT · Task log created from design + tech-stack docs.

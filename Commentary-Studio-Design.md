# Commentary Studio — Problem & Solution Design Document

**Status:** Draft v0.1 (discovery)
**Date:** 27 June 2026
**Owner:** Kunal
**Purpose:** Capture the full problem context and a proposed solution architecture so the team can move into detailed design and a v1 build.

---

## 1. One-line summary

Commentary Studio is a **real-time, domain-agnostic commentary engine**: it ingests structured event streams (a cricket ball, a football goal, a stock tick, a game kill-feed), reasons over the recent window plus historical context, and emits **live text and audio commentary** in any language and any persona. It ships as a hosted API, an embeddable SDK, and a self-hostable package, with domain behavior delivered as pluggable adapters.

---

## 2. Problem statement

Live events generate rich structured data, but turning that data into *engaging human-feeling narration* is hard, expensive, and bespoke. Today this is solved by:

- **Human commentators** — high quality but costly, not scalable to long-tail events (lower-league matches, regional sports, niche esports), and unavailable in most languages.
- **Hard-coded templates** — "Player X scored in minute Y." Cheap but robotic, repetitive, and blind to context or narrative arc.

There is no general-purpose layer that any product can plug an event feed into and get commentary that is **timely, contextual, multilingual, and stylistically controllable** — for both reading and listening.

### Why now
LLMs can now generate fluent, context-aware narrative cheaply, and modern TTS produces near-broadcast-quality speech with controllable emotion and low latency. The missing piece is the **orchestration layer** between a live data feed and these models that handles windowing, context retrieval, pacing, deduplication, persona, and synchronized text+audio delivery in real time. That layer is Commentary Studio.

---

## 3. Goals and non-goals

### Goals (v1)
- Convert a live structured event stream into **synchronized text and audio commentary**, both first-class.
- Be **domain-agnostic at the core**: sports first (cricket, football) but extensible to general events (finance, gaming, IoT) via adapters.
- **Configurable intelligence depth** (tiered) so integrators trade cost/latency against richness.
- **Fully customizable persona/style** including tone, energy, named personalities, and voice.
- **Any-language, on-demand** output without a per-language build.
- Deliver as **hosted SaaS API + embeddable SDK + self-hostable**, with a **pluggable, vendor-agnostic** model/voice backend.
- **Primary success metric for v1:** one end-to-end live demo — a real (or replayed) cricket/football match streamed through the system producing convincing live audio + text.

### Non-goals (v1)
- Not building data-provider integrations for every sport — we define the *adapter contract*, integrators bring feeds.
- Not a video/graphics production suite (overlays/captions are a later add-on).
- Not human-in-the-loop editing tooling for v1 (design for it, don't build it).
- Not solving rights/licensing of underlying data feeds (the integrator owns that).

---

## 4. Target users & personas

Three audiences confirmed during discovery, in priority order:

1. **Integrating developers** (primary). Want a clean contract: send events in their own schema, get commentary out. Care about SDK ergonomics, latency, cost, and the ability to swap LLM/TTS providers.
2. **Broadcasters / media teams.** Want to augment or replace human commentary for long-tail or multilingual coverage. Care about quality, persona control, reliability, and often self-hosting for latency and rights reasons.
3. **Internal / own product.** We are also a first customer — the live demo doubles as our own reference product and dogfooding loop.

End fans are the *ultimate* consumer but are reached **through** these three, not addressed directly in v1.

---

## 5. Scope of the engine

| Dimension | v1 decision |
|---|---|
| Domains | Sports-first (cricket, football), architected for general structured events |
| Output | Text **and** audio, both first-class, time-synchronized |
| Intelligence | **Tiered/configurable**: Template → Light-AI → Analytical+Historical → Full-LLM narrative |
| Persona | Fully customizable: tone, energy, language, named personalities, voice |
| Languages | Any language on-demand (LLM + multilingual/voice-cloning TTS) |
| Input | Webhook/websocket push, our polling of provider APIs, **and** customer-defined schema via adapter |
| Delivery | Hosted SaaS API, embeddable SDK/widget, self-hostable |
| AI stack | Pluggable/vendor-agnostic: best-in-class cloud **or** open-source self-hosted |

---

## 6. Core concepts & vocabulary

- **Event** — a single atomic, structured data point in time (a delivery, a pass, a goal, a tick).
- **Adapter** — a per-domain/per-customer module that maps an external schema onto the canonical internal **Event Model** and declares which events are "commentable" and how significant they are.
- **State / Match Context** — the running, structured state of the contest (score, players on field, momentum, recent window of events). The engine's "memory."
- **Significance scoring** — every event gets a 0–1 importance score; drives whether/how much commentary it earns and how excited the delivery is.
- **Beat** — a unit of commentary output (one utterance of text + its audio), with timing, persona, and priority metadata.
- **Persona profile** — declarative config: voice, language, energy curve, vocabulary, named-personality prompt, catchphrases.
- **Intelligence tier** — how much reasoning/retrieval a beat gets (see §8).

---

## 7. Solution architecture (overview)

The pipeline is a streaming chain: **Ingest → Normalize → State & Significance → Commentary Planning → Generation → Voice → Delivery**, with a shared **Context/Memory store** and **Knowledge/Historical store** feeding the reasoning stages.

```mermaid
flowchart TB
    subgraph SRC[Event Sources]
        A1[Webhook / WebSocket push]
        A2[Provider API polling]
        A3[Customer custom schema]
    end

    subgraph INGEST[Ingestion Layer]
        B1[Adapter / Schema Mapper]
        B2[Validation & Dedup]
    end

    subgraph CORE[Reasoning Core]
        C1[Canonical Event Model]
        C2[Match State / Context Engine]
        C3[Significance Scorer]
        C4[Commentary Planner / Pacer]
    end

    subgraph MEM[Stores]
        M1[(Live Context / Memory)]
        M2[(Historical & Knowledge Store)]
    end

    subgraph GEN[Generation Layer]
        D1[Prompt & Persona Builder]
        D2[LLM Provider Abstraction]
        D3[Style / Safety / Dedup Filter]
    end

    subgraph VOICE[Voice Layer]
        E1[TTS Provider Abstraction]
        E2[Audio Pacing & Crossfade]
    end

    subgraph OUT[Delivery]
        F1[Text Stream API]
        F2[Audio Stream API]
        F3[SDK / Widget / Webhook out]
    end

    A1 --> B1
    A2 --> B1
    A3 --> B1
    B1 --> B2 --> C1 --> C2 --> C3 --> C4
    C2 <--> M1
    C4 <--> M2
    C4 --> D1 --> D2 --> D3 --> E1 --> E2 --> F2
    D3 --> F1
    F1 --> F3
    F2 --> F3
    M2 -. enrich .-> D1
    M1 -. recent window .-> D1
```

---

## 8. Component design

### 8.1 Ingestion Layer
Accepts three input modes (push webhook/websocket, our polling of a provider API, and customer-pushed custom schema). Every input passes through an **Adapter** that maps it to the canonical Event Model, then **validation & deduplication** (idempotency keys, out-of-order handling, late-arrival reconciliation). The adapter contract is the single most important developer-facing surface and must be trivial to author (declarative mapping + optional code hooks).

### 8.2 Canonical Event Model
A minimal, extensible schema. Sketch:

```json
{
  "event_id": "uuid",
  "stream_id": "match-123",
  "domain": "cricket",
  "ts": "2026-06-27T14:03:22.140Z",
  "type": "delivery",
  "actors": [{"id": "p_kohli", "role": "batter"}, {"id": "p_bumrah", "role": "bowler"}],
  "payload": { "runs": 4, "extras": 0, "shot": "cover-drive" },
  "state_delta": { "team_score": 142, "wickets": 3, "over": 18.4 },
  "significance": null,
  "tags": ["boundary"]
}
```
`domain` and `payload` are open; the reasoning core operates on `type`, `actors`, `state_delta`, `significance`, and `tags`, which adapters are required to populate.

### 8.3 Match State / Context Engine
Maintains the live, structured state per stream and a **rolling window** of recent events (the "last few minutes" the user described). This is the memory the planner reads to avoid repetition and to build narrative ("third boundary this over"). Backed by a fast in-memory store (Redis/keyed actor) with periodic snapshots for crash recovery and self-hosting.

### 8.4 Significance Scorer
Assigns each event an importance score using domain rules (a wicket > a dot ball) blended with **contextual modifiers** (a wicket at 9 down chasing 3 runs is enormous). Output drives: should this event get a beat at all, what intelligence tier, and what energy level. Configurable thresholds per integrator to control volume of commentary.

### 8.5 Commentary Planner / Pacer
The conductor. Decides **what to say, when, and how much**, balancing:
- **Pacing** — don't talk over the next event; respect real-time cadence; leave gaps.
- **Priority preemption** — a goal mid-sentence interrupts filler.
- **Variety/dedup** — pulls recent beats from memory to avoid repeating phrasing or facts.
- **Narrative threading** — opens/closes arcs (a batter approaching a century).
- **Filler vs. event beats** — during lulls, generate color commentary from historical context.

### 8.6 Stores
- **Live Context / Memory** — per-stream rolling state and recent beats (hot, ephemeral).
- **Historical & Knowledge Store** — player/team stats, head-to-head records, season narratives. Queried for enrichment ("his first ton against this side since 2023"). Implemented as a retrieval layer (DB + optional vector search) the planner/generator can call.

### 8.7 Generation Layer
- **Prompt & Persona Builder** — assembles the LLM prompt from: the triggering event, recent window, retrieved historical facts, persona profile, target language, and energy level.
- **LLM Provider Abstraction** — vendor-agnostic interface; route by tier (small/fast model for light beats, frontier model for marquee moments; open-source local model for self-hosted deployments).
- **Style / Safety / Dedup Filter** — enforces length, blocks hallucinated stats not in context, scrubs unsafe content, and rejects near-duplicate phrasing.

**Intelligence tiers** (configurable per integrator/event):
1. **Template** — deterministic phrase fill. Fastest, cheapest, offline-capable.
2. **Light-AI** — template scaffold + small-model polish.
3. **Analytical + Historical** — retrieve context, reason over recent window, add insight.
4. **Full-LLM narrative** — model holds the whole-match arc and storytells.

The significance score chooses the tier automatically, with integrator overrides.

### 8.8 Voice Layer
- **TTS Provider Abstraction** — swappable (cloud best-in-class for quality, open/self-hosted for privacy/cost). Carries language, voice id, and an **emotion/energy parameter** derived from significance.
- **Audio Pacing & Crossfade** — streams audio chunks, manages barge-in/interruption when a high-priority beat preempts, and keeps a natural rhythm with controlled silence.

### 8.9 Delivery Layer
Parallel **text** and **audio** streams over websocket/SSE/HLS, plus webhook-out for downstream systems. The **SDK/widget** wraps subscription, playback, and text rendering with time alignment so captions and audio stay in sync. Same APIs back all three deployment models (hosted, embedded, self-hosted).

---

## 9. Latency — reasoning & recommendation

You weren't sure on the target, so here's the tradeoff to decide against, framed as tiers tied to the intelligence levels:

| Tier | End-to-end target | What it buys | What it costs |
|---|---|---|---|
| **Reflex** | < 2 s | True "live" feel, reacts as it happens | Forces small/fast models or templates; little time for retrieval; hardest to engineer |
| **Broadcast** | 2–8 s | Natural broadcast delay; room for a real LLM + light retrieval | Slight lag vs. the live picture |
| **Storyteller** | 10–30 s | Rich analysis, historical retrieval, multi-sentence arcs | Noticeably behind live; better for replay/secondary feeds |

**Recommendation:** target the **Broadcast tier (2–8 s)** as the v1 default, because real sports broadcasts already run several seconds behind the field, so a few seconds is *invisible* to fans while giving the engine enough headroom for a genuine LLM beat with light context retrieval. Make the tier **configurable per stream**, and let the significance scorer "spend" extra latency budget on marquee moments (a wicket can afford a richer 8 s beat; a dot ball gets a sub-2 s template). This also dovetails with the tiered-intelligence decision: latency budget and intelligence tier are two views of the same dial.

A subtlety: audio inherently lags text because TTS adds synthesis time. The delivery layer should treat text as the leading edge and audio as a synchronized follower, with the SDK aligning captions to audio playback.

---

## 10. Deployment & packaging

- **Hosted SaaS API** — we run the full pipeline; integrators authenticate, register a stream + adapter + persona, push events, and subscribe to outputs. Fastest path to the v1 demo.
- **Embeddable SDK / widget** — thin client over the streaming APIs; handles playback, caption sync, and reconnection. Ships JS first (web), then mobile.
- **Self-hostable** — the same engine as a container/Helm deployment, with provider abstractions pointed at open-source LLM/TTS so a customer can run fully in their own infra for latency, cost, or rights/privacy reasons.
- **Plugin/adapter model** — domains and customer schemas are distributed as installable adapters, keeping the core stable while the long tail of formats lives at the edges.

---

## 11. Pluggable AI stack

A hard requirement from discovery: **vendor-agnostic**. The LLM and TTS layers sit behind narrow interfaces (`generate(prompt, opts) -> tokens` and `synthesize(text, voice, emotion) -> audio`). This lets the same deployment mix:
- **Cloud best-in-class** (frontier LLM + premium multilingual TTS) for quality-first hosted customers.
- **Open-source self-hosted** (open LLM + open/cloneable TTS + ASR) for privacy/cost/self-host customers.
- **Per-tier routing** — cheap model for low-significance beats, premium for marquee, all within one stream.

Voice cloning and named personalities are persona-profile attributes resolved at the voice layer, independent of which TTS backend is active.

---

## 12. Phased roadmap (toward the v1 live demo)

**Phase 0 — Spine (replayed data).** Canonical Event Model + one cricket adapter, in-memory state engine, a single intelligence tier (Light-AI), one language, one voice, text+audio out. Driven by a *replayed* historical match file so we control timing. **Exit:** watch a recorded match replay through the system end-to-end.

**Phase 1 — Live demo.** Wire a true live/near-live feed (push or polling), add significance scoring + the pacer, add the Broadcast-latency path, add persona presets. **Exit: the v1 success criterion — one convincing live match with audio + text.**

**Phase 2 — Breadth.** Football adapter, intelligence tiers 1–4, historical/knowledge retrieval, any-language output, persona customization + voice cloning.

**Phase 3 — Productize.** Hosted multi-tenant API, SDK/widget, self-host package, adapter SDK + docs, provider abstraction for cloud and open-source backends.

**Phase 4 — Scale & polish.** Concurrency/throughput, observability, cost controls, optional human-in-the-loop editing, visual/caption overlays.

---

## 13. Key risks & tradeoffs

- **Hallucinated facts.** An LLM inventing a stat in live commentary is a credibility killer. Mitigation: the generator may only state facts present in the event/context/retrieval payload; the style filter rejects unsupported claims. This is the single biggest quality risk.
- **Pacing & overlap.** Real-time means beats can collide with new events. The pacer's preemption/barge-in logic is genuinely hard and central to a "live" feel.
- **Latency vs. richness.** The fundamental tension; addressed by the per-event latency/intelligence dial (§9).
- **Audio interruption UX.** Cutting off a TTS utterance for breaking events must sound natural, not jarring.
- **Cost at scale.** Frontier-model beats per event across many concurrent streams add up; the tiered routing and significance gating are the cost-control levers.
- **Adapter authoring friction.** If mapping a new schema is painful, integrators churn. The adapter DX is a make-or-break developer surface.
- **Repetition/monotony.** Long matches expose phrase repetition; memory-based dedup and persona variety are required, not optional.

---

## 14. Open questions for the next session

1. **Latency target** — confirm Broadcast (2–8 s) as default, or do specific customers need Reflex (<2 s)?
2. **First feed** — is there a specific cricket/football data provider we'll use for the live demo, and what's its schema/transport?
3. **Truth source for history** — where do player/team historical stats come from for enrichment (licensed dataset, scraped, customer-provided)?
4. **Quality bar for "convincing"** — how do we judge the demo? Blind A/B vs. human commentary, a rubric, or gut feel?
5. **Concurrency target for v1** — one stream for the demo, but what's the near-term concurrent-match number that shapes infra choices?
6. **Default open-source stack** — which open LLM + TTS do we standardize on for the self-host reference, given any-language and voice-cloning needs?
7. **Persona governance** — for named/cloned personalities, what consent/rights guardrails do we enforce?

---

## 15. Appendix — example end-to-end flow (cricket)

1. A `delivery` event arrives: Bumrah to Kohli, 4 runs, cover-drive, over 18.4, score now 142/3.
2. Adapter maps it to the Event Model; dedup confirms it's new.
3. State engine updates score and appends to the rolling window (notes: 3rd boundary this over).
4. Significance scorer: boundary in a tight chase → 0.62 → Analytical tier, high energy.
5. Planner checks recent beats (no recent "cover-drive" phrasing), retrieves a fact (Kohli's strike rate vs. this bowler).
6. Prompt builder assembles event + window + fact + persona (excited, Hindi) → LLM beat.
7. Style filter validates the stat is from the retrieval payload; passes.
8. TTS synthesizes with high energy in Hindi; pacer schedules it before the next ball.
9. Text streams immediately; audio follows, caption-synced, over the SDK.

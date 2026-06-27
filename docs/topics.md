# Kafka / Redpanda topics & keying (P0-CONTRACTS-4)

The async event/beat flow rides the Kafka-API log (Redpanda locally). Internal
request/response between services uses gRPC; the log carries the durable,
replayable stream (tech-stack doc §"Messaging backbone").

## Topics

| Topic | Payload (proto) | Producer → Consumer | Key |
|---|---|---|---|
| `cs.events` | `commentary.v1.Event` | ingestion/adapter → state engine, significance, pacer | `stream_id` |
| `cs.beats` | `commentary.v1.Beat` | planner → generation/voice → delivery | `stream_id` |

More topics will be added as stages split (e.g. a `cs.beats.rendered` once audio
is attached), but Phase 0 runs on these two.

## Keying — by `stream_id`

Every message is **keyed by `stream_id`** so all events/beats for one match land
on the same partition and preserve per-stream ordering (tech-stack doc). This is
the property that lets us scale concurrency by adding partitions without
reordering a single match.

## Partitions & retention (config, not constants)

Per the tech-stack doc, these are deployment config with safe defaults, never
hardcoded:

- **Partitions per topic:** modest locally (1–3); raise to scale concurrent
  streams. Ordering is preserved per `stream_id` regardless.
- **Retention:** e.g. 7 days hot on the log; archive to object storage beyond
  that for long-term replay/history.

## Message envelope

Messages are the raw protobuf-encoded `Event` / `Beat` bytes (no extra
envelope). `event_id` / `beat_id` are the idempotency keys for dedup. Producers
set the Kafka record key to `stream_id`.

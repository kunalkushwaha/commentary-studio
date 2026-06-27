# Designed-for-but-not-built hooks (P4-4, P4-5)

The design says to *design for* human-in-the-loop editing and visual overlays
without building them for v1. Here are the seams that make both drop-in later.

## Human-in-the-loop editing (P4-4)

The pipeline already has the seam: an editor service can sit **between
generation and delivery**.

```
generation → cs.beats.rendered → [HITL editor] → cs.beats.approved → delivery
```

- Delivery's source topic is config (`CS_TOPIC_BEATS_RENDERED`). Point it at
  `cs.beats.approved` and run an editor that consumes `cs.beats.rendered`,
  optionally edits the `text`/holds the beat, and republishes approved beats.
- The pacer's `latency_budget_ms` already leaves headroom for a review step on
  high-significance beats.
- No core change needed — this is a new service + a topic, by design.

## Visual / caption overlays (P4-5)

The SDK can already emit broadcast captions: `beatsToVtt(beats)` produces a
**WebVTT** document (and `toVttCue` a single cue) timed by each beat's audio
duration. Feed it to a `<track>` element, a video pipeline, or a lower-third
renderer. A full graphics suite (scoreboards, animated lower-thirds) is the
later add-on; the caption data it needs is already exported.

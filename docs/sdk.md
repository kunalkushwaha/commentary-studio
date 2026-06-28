# SDK & developer guide

How to **consume Commentary Studio** from your own app — primarily via the
TypeScript SDK (`@commentary-studio/sdk`), and also the raw API for any language.

A running deployment exposes two things the client needs:

- **Delivery** (SSE) — `GET {baseUrl}/streams/{streamId}/sse` → a stream of
  rendered `Beat` events (text + an audio reference).
- **Object store** (HTTP) — serves the audio the beats point at.

Locally (after `make up` + `make demo-live`): delivery is `http://localhost:8090`,
audio is `http://localhost:9000`.

---

## Install

```bash
npm install @commentary-studio/sdk
```

ESM, TypeScript types included. Browser-targeted (uses `EventSource` and
`Audio`); for Node, provide an `EventSource`/audio shim or consume the raw API
([below](#consuming-without-the-sdk)).

## Quick start

```ts
import { CommentaryClient } from "@commentary-studio/sdk";

const client = new CommentaryClient({
  baseUrl: "http://localhost:8090",       // delivery service
  audioBaseUrl: "http://localhost:9000",  // object store serving audio
});

const close = client.connect("ipl-final-demo", {
  onOpen:  () => console.log("live"),
  onBeat:  (beat) => {
    renderCaption(beat.text);                  // text leads
    new Audio(client.audioUrl(beat)).play();   // audio follows
  },
  onError: (e) => console.warn("sse error", e),
});

// later:
close();   // closes the SSE connection
```

> **Text leads, audio follows.** Render the caption immediately; play the audio
> as a synchronized follower. For correct overlap/interruption, use
> [`BeatPlayer`](#beatplayer) instead of bare `new Audio()`.

## API reference

### `CommentaryClient`

```ts
new CommentaryClient(opts?: ClientOptions)
```

| Option | Default | Description |
|---|---|---|
| `baseUrl` | `http://localhost:8090` | delivery server (SSE) |
| `audioBaseUrl` | `http://localhost:9000` | object store base for audio URLs |

**`connect(streamId, handlers): () => void`** — subscribe to a stream's beats.
Returns a function that closes the connection. The server replays a short backlog
of recent beats on connect, so a late/ reconnecting client catches up.

```ts
interface StreamHandlers {
  onBeat:  (beat: RenderedBeat) => void;   // required
  onOpen?: () => void;
  onError?: (err: Event) => void;          // EventSource auto-reconnects
}
```

**`audioUrl(beat): string`** — resolve a beat's `audio_ref` (`s3://bucket/key`)
to a playable HTTP URL under `audioBaseUrl`.

### `BeatPlayer`

Sequential audio playback **with barge-in**: lower-or-equal priority beats queue
and play in order; a clearly-more-important beat (e.g. a wicket) stops the
current clip, clears the queue, and plays immediately — the client-side
realization of the pacer's server-side preemption.

```ts
import { BeatPlayer } from "@commentary-studio/sdk";

const player = new BeatPlayer((beat) => client.audioUrl(beat), { margin: 25 });

client.connect("ipl-final-demo", {
  onBeat: (beat) => {
    renderCaption(beat.text);
    player.push(beat);            // → "play" | "queue" | "barge-in"
  },
});
```

| Member | Signature | Notes |
|---|---|---|
| constructor | `new BeatPlayer(toUrl, opts?)` | `toUrl(beat) => string`; `opts.margin` (default 25), `opts.audioFactory` (inject `new Audio` for tests) |
| `push(beat)` | `=> "play" \| "queue" \| "barge-in"` | offer a beat; returns what it did |

**`shouldBargeIn(currentPriority, incomingPriority, margin = 25): boolean`** —
the pure predicate `BeatPlayer` uses (handy if you roll your own playback).

### Captions (WebVTT)

Export aligned captions for an `<track>` overlay or a transcript.

```ts
import { beatsToVtt } from "@commentary-studio/sdk";
const vtt = beatsToVtt(receivedBeats);     // a full .vtt document
```

| Function | Signature |
|---|---|
| `beatsToVtt(beats, gapSeconds = 0.3)` | `=> string` — a complete WebVTT document, cues timed back-to-back by each beat's `audio_duration_ms` |
| `toVttCue(beat, startSeconds)` | `=> string` — one cue |
| `vttTimestamp(seconds)` | `=> string` — `HH:MM:SS.mmm` |

### `audioUrlFromRef(ref, audioBaseUrl): string`

Standalone mapper (what `client.audioUrl` uses): `s3://b/k` → `{audioBaseUrl}/b/k`;
returns non-s3 refs unchanged.

### `RenderedBeat`

The shape delivered over SSE (snake_case — it's protojson of the `Beat` proto):

| Field | Type | Meaning |
|---|---|---|
| `beat_id`, `stream_id`, `event_id` | string | ids |
| `text` | string | the caption (leads) |
| `language` | string | BCP-47 tag |
| `audio_ref` | string | `s3://bucket/key` → `audioUrl(beat)` |
| `audio_format` | string | e.g. `wav` |
| `audio_duration_ms` | number | for caption timing |
| `persona_id` | string | which persona spoke it |
| `energy` | number | 0–1, drives intensity/colour |
| `significance` | number | 0–1, importance |
| `tier` | string | intelligence tier |
| `priority` | number | barge-in priority |

## Recipes

**React** — a small hook:

```tsx
function useCommentary(streamId: string) {
  const [beats, setBeats] = useState<RenderedBeat[]>([]);
  useEffect(() => {
    const client = new CommentaryClient();
    const player = new BeatPlayer((b) => client.audioUrl(b));
    const close = client.connect(streamId, {
      onBeat: (b) => { setBeats((prev) => [b, ...prev].slice(0, 50)); player.push(b); },
    });
    return close;                       // cleanup on unmount
  }, [streamId]);
  return beats;
}
```

**Point at a deployment** — pass your hosted delivery + audio URLs:

```ts
new CommentaryClient({
  baseUrl: "https://commentary.example.com",
  audioBaseUrl: "https://cdn.example.com/audio",
});
```

**Reconnection** is automatic — `EventSource` reconnects on drop, and the server
replays recent beats so you don't miss the thread. `onError` fires per drop.

**Audio autoplay (browsers)** — playback must be unlocked by a user gesture.
Trigger the first `play()` from a click (or play a silent clip on a button), then
later programmatic plays work. (The bundled demo page shows this pattern.) Audio
playback is cross-origin-safe for `<audio>`; no CORS needed for playback (only
for `fetch`-decoding via WebAudio).

## Consuming without the SDK

The transport is plain SSE + JSON, so any language works.

```bash
curl -N http://localhost:8090/streams/ipl-final-demo/sse
```
```
event: beat
id: beat:ipl-final-demo:2:19.4
data: {"beat_id":"...","stream_id":"ipl-final-demo","text":"SIX! Kohli ...",
       "audio_ref":"s3://cs-audio/cache/abc.wav","audio_duration_ms":4640,
       "energy":0.78,"priority":78,...}
```

- Listen for SSE events named **`beat`**; `data` is a `RenderedBeat` JSON object.
- Map `audio_ref` (`s3://bucket/key`) to your object-store HTTP base to fetch/play the audio.
- The server sends a short **backlog** on connect (catch-up), then live beats.

Python sketch:

```python
import json, requests
r = requests.get("http://localhost:8090/streams/ipl-final-demo/sse", stream=True)
for line in r.iter_lines():
    if line.startswith(b"data:"):
        beat = json.loads(line[5:])
        print(beat["text"])
        # audio: "http://localhost:9000/" + beat["audio_ref"][len("s3://"):]
```

## Pushing events in (the other side)

To feed *your own* live data, POST events to the ingestion webhook — a single
object, a JSON array, or NDJSON — keyed to a stream:

```bash
curl -XPOST http://localhost:8091/ingest/cricket -H 'Content-Type: application/json' \
  -d '{"match_id":"my-match","inning":2,"over":19,"ball":6,"batter":"V Kohli",
       "bowler":"J Bumrah","runs_batter":6,"team":"RCB","team_score":186,"team_wickets":4}'
```

The schema is the domain adapter's input — to add a new sport/source, see
[adapters.md](adapters.md).

## Local build / test

```bash
cd sdk && npm install
npm run build       # tsc → dist/
npm run typecheck
```

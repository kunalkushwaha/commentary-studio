# @commentary-studio/sdk

Client SDK for [Commentary Studio](../README.md) — subscribe to a stream's
**live text + audio commentary** over Server-Sent Events.

## Install

```bash
npm install @commentary-studio/sdk
```

## Usage

```ts
import { CommentaryClient } from "@commentary-studio/sdk";

const client = new CommentaryClient({
  baseUrl: "http://localhost:8090",       // the delivery service
  audioBaseUrl: "http://localhost:9000",  // object store serving audio
});

const close = client.connect("ipl-final-demo", {
  onOpen: () => console.log("live"),
  onBeat: (beat) => {
    console.log(beat.text);                 // caption (leads)
    new Audio(client.audioUrl(beat)).play(); // synchronized audio (follows)
  },
});

// later: close();
```

Text is the leading edge; play `client.audioUrl(beat)` and align captions to
playback. Each `beat` carries `text`, `language`, `audio_ref`, `energy`,
`persona_id`, and timing (see `RenderedBeat`).

A zero-build browser demo using these same ideas lives in
[`demo/index.html`](demo/index.html).

## Full developer guide

API reference, `BeatPlayer` (barge-in), WebVTT captions, React/raw-API recipes, and
how to push your own events — see **[docs/sdk.md](../docs/sdk.md)**.

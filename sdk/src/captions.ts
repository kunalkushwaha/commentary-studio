// Caption / overlay export (P4-5, a later add-on).
//
// Turns rendered beats into WebVTT cues so commentary can drive video captions
// or a lower-third overlay. Timing uses each beat's audio duration; the caller
// supplies the start offset (e.g. cumulative playback time).

import type { RenderedBeat } from "./client.js";

/** Format seconds as a WebVTT timestamp HH:MM:SS.mmm. */
export function vttTimestamp(seconds: number): string {
  const ms = Math.max(0, Math.round(seconds * 1000));
  const h = Math.floor(ms / 3_600_000);
  const m = Math.floor((ms % 3_600_000) / 60_000);
  const s = Math.floor((ms % 60_000) / 1000);
  const milli = ms % 1000;
  const p2 = (n: number) => String(n).padStart(2, "0");
  return `${p2(h)}:${p2(m)}:${p2(s)}.${String(milli).padStart(3, "0")}`;
}

/** Build one WebVTT cue for a beat starting at `startSeconds`. */
export function toVttCue(beat: RenderedBeat, startSeconds: number): string {
  const end = startSeconds + (beat.audio_duration_ms || 0) / 1000;
  return `${vttTimestamp(startSeconds)} --> ${vttTimestamp(end)}\n${beat.text}`;
}

/**
 * Build a full WebVTT document from beats played back-to-back. Returns the
 * document; gaps between beats can be inserted by the caller via `gapSeconds`.
 */
export function beatsToVtt(beats: RenderedBeat[], gapSeconds = 0.3): string {
  let t = 0;
  const cues = beats.map((b) => {
    const cue = toVttCue(b, t);
    t += (b.audio_duration_ms || 0) / 1000 + gapSeconds;
    return cue;
  });
  return `WEBVTT\n\n${cues.join("\n\n")}\n`;
}

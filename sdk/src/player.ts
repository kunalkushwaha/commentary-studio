// Utterance-level barge-in playback (design §8.8 / P1-VOICE).
//
// The pacer already decides preemption server-side; the client realizes it at
// the audio layer: when a clearly-more-important beat arrives mid-playback, cut
// the current clip and play the new one instead of queuing behind it. This is
// the browser-side complement to streaming-TTS crossfade.

import type { RenderedBeat } from "./client.js";

/**
 * Decide whether a newly-arrived beat should barge in over what's playing.
 * A beat barges in when its priority exceeds the current beat's by `margin`.
 */
export function shouldBargeIn(
  currentPriority: number,
  incomingPriority: number,
  margin = 25,
): boolean {
  return incomingPriority >= currentPriority + margin;
}

type AudioFactory = (url: string) => HTMLAudioElement;

/**
 * Plays beat audio with barge-in. Lower-or-equal priority beats queue and play
 * in order; a high-priority beat stops the current clip, clears the queue, and
 * plays immediately.
 */
export class BeatPlayer {
  private queue: RenderedBeat[] = [];
  private current?: { beat: RenderedBeat; audio: HTMLAudioElement };
  private readonly margin: number;
  private readonly toUrl: (b: RenderedBeat) => string;
  private readonly makeAudio: AudioFactory;

  constructor(
    toUrl: (b: RenderedBeat) => string,
    opts: { margin?: number; audioFactory?: AudioFactory } = {},
  ) {
    this.toUrl = toUrl;
    this.margin = opts.margin ?? 25;
    this.makeAudio = opts.audioFactory ?? ((url) => new Audio(url));
  }

  /** Offer a beat to the player. Returns "play" | "queue" | "barge-in". */
  push(beat: RenderedBeat): "play" | "queue" | "barge-in" {
    if (!this.current) {
      this.play(beat);
      return "play";
    }
    if (shouldBargeIn(this.current.beat.priority, beat.priority, this.margin)) {
      this.stopCurrent();
      this.queue = []; // a breaking moment supersedes pending filler/minor beats
      this.play(beat);
      return "barge-in";
    }
    this.queue.push(beat);
    return "queue";
  }

  private play(beat: RenderedBeat): void {
    const audio = this.makeAudio(this.toUrl(beat));
    this.current = { beat, audio };
    audio.onended = audio.onerror = () => this.next();
    void audio.play?.();
  }

  private stopCurrent(): void {
    if (this.current) {
      this.current.audio.onended = null;
      this.current.audio.onerror = null;
      this.current.audio.pause?.();
      this.current = undefined;
    }
  }

  private next(): void {
    this.current = undefined;
    const beat = this.queue.shift();
    if (beat) this.play(beat);
  }
}

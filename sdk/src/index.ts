// Commentary Studio SDK entrypoint.

export const VERSION = "0.0.1";

export {
  CommentaryClient,
  audioUrlFromRef,
} from "./client.js";
export type {
  RenderedBeat,
  ClientOptions,
  StreamHandlers,
} from "./client.js";
export { BeatPlayer, shouldBargeIn } from "./player.js";
export { beatsToVtt, toVttCue, vttTimestamp } from "./captions.js";

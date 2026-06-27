// Commentary Studio client SDK.
//
// Subscribes to a stream's rendered beats over SSE and surfaces them with the
// audio resolved to a playable URL. Text is the leading edge; the caller plays
// `audioUrl(beat)` and aligns captions to playback (design doc §8.9).

/** A rendered beat as delivered over SSE (protojson, snake_case field names). */
export interface RenderedBeat {
  beat_id: string;
  stream_id: string;
  event_id: string;
  text: string;
  language: string;
  audio_ref: string;
  audio_format: string;
  audio_duration_ms: number;
  persona_id: string;
  energy: number;
  significance: number;
  tier: string;
  priority: number;
}

export interface ClientOptions {
  /** Delivery server base URL, e.g. "http://localhost:8090". */
  baseUrl?: string;
  /** Object-storage HTTP base for audio, e.g. "http://localhost:9000". */
  audioBaseUrl?: string;
}

export interface StreamHandlers {
  onBeat: (beat: RenderedBeat) => void;
  onOpen?: () => void;
  onError?: (err: Event) => void;
}

/**
 * Map an `s3://bucket/key` audio reference to an HTTP URL servable by the
 * object store (MinIO/S3). Returns the input unchanged if it isn't an s3 ref.
 */
export function audioUrlFromRef(ref: string, audioBaseUrl: string): string {
  if (!ref.startsWith("s3://")) return ref;
  const path = ref.slice("s3://".length); // bucket/key...
  return `${audioBaseUrl.replace(/\/$/, "")}/${path}`;
}

export class CommentaryClient {
  private readonly baseUrl: string;
  private readonly audioBaseUrl: string;

  constructor(opts: ClientOptions = {}) {
    this.baseUrl = (opts.baseUrl ?? "http://localhost:8090").replace(/\/$/, "");
    this.audioBaseUrl = opts.audioBaseUrl ?? "http://localhost:9000";
  }

  /** Resolve a beat's audio reference to a playable URL. */
  audioUrl(beat: RenderedBeat): string {
    return audioUrlFromRef(beat.audio_ref, this.audioBaseUrl);
  }

  /**
   * Subscribe to a stream. Returns a function that closes the connection.
   */
  connect(streamId: string, handlers: StreamHandlers): () => void {
    const url = `${this.baseUrl}/streams/${encodeURIComponent(streamId)}/sse`;
    const es = new EventSource(url);

    if (handlers.onOpen) es.addEventListener("open", () => handlers.onOpen!());
    es.addEventListener("beat", (ev) => {
      try {
        handlers.onBeat(JSON.parse((ev as MessageEvent).data) as RenderedBeat);
      } catch {
        /* ignore malformed frame */
      }
    });
    es.addEventListener("error", (ev) => handlers.onError?.(ev));

    return () => es.close();
  }
}

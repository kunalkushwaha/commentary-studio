from __future__ import annotations

import io
import math
import struct
import wave

from .base import Audio

# Speaking-rate model: ~2.8 words/sec, with floor/ceiling so even short or long
# lines produce sensible audio durations.
_WORDS_PER_SEC = 2.8
_MIN_MS = 700
_MAX_MS = 9000


class ToneTTS:
    """Dependency-free fallback: emits a valid mono 16-bit WAV.

    It does not speak words — it produces a gentle, amplitude-modulated tone
    whose length matches the line (at a realistic speaking rate) and whose
    loudness tracks emotion. This keeps the full event→text→audio→delivery chain
    runnable on any laptop with no model weights, so Kokoro/CosyVoice can be
    swapped in behind the same interface without touching the pipeline.
    """

    name = "tone"

    def __init__(self, sample_rate: int = 24000):
        self.sample_rate = sample_rate

    def synthesize(self, text: str, voice: str, emotion: float, tone: str = "neutral") -> Audio:  # noqa: ARG002
        words = max(1, len(text.split()))
        duration_ms = int(max(_MIN_MS, min(_MAX_MS, words / _WORDS_PER_SEC * 1000)))
        n = int(self.sample_rate * duration_ms / 1000)

        emotion = max(0.0, min(1.0, emotion))
        carrier = 150.0 + 90.0 * emotion       # higher pitch with more energy
        amp = 0.25 + 0.5 * emotion             # louder with more energy
        peak = int(amp * 32767)

        buf = bytearray()
        for i in range(n):
            t = i / self.sample_rate
            # Syllable-like amplitude modulation (~4 Hz) + a short fade in/out.
            mod = 0.6 + 0.4 * abs(math.sin(2 * math.pi * 4.0 * t))
            fade = min(1.0, t / 0.05, (duration_ms / 1000 - t) / 0.05)
            fade = max(0.0, fade)
            sample = int(peak * mod * fade * math.sin(2 * math.pi * carrier * t))
            buf += struct.pack("<h", sample)

        out = io.BytesIO()
        with wave.open(out, "wb") as w:
            w.setnchannels(1)
            w.setsampwidth(2)
            w.setframerate(self.sample_rate)
            w.writeframes(bytes(buf))
        return Audio(data=out.getvalue(), fmt="wav", duration_ms=duration_ms, sample_rate=self.sample_rate)

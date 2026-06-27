from __future__ import annotations

import io
import logging
import wave

from .base import Audio

log = logging.getLogger(__name__)


class KokoroTTS:
    """Kokoro-82M backend (tech-stack doc: local/dev TTS default).

    82M params, <1 GB, runs on CPU — brings up the event→text→audio chain with
    no GPU. Lazily imports the `kokoro` package so the dependency is optional;
    if it (or its espeak-ng system dep) is missing, the factory uses ToneTTS
    instead. emotion nudges speaking speed (Kokoro has no direct emotion knob).
    """

    name = "kokoro"

    def __init__(self, sample_rate: int = 24000, lang_code: str = "a"):
        from kokoro import KPipeline  # noqa: PLC0415  (lazy/optional import)

        self.sample_rate = sample_rate
        self._pipeline = KPipeline(lang_code=lang_code)

    @staticmethod
    def available() -> bool:
        import importlib.util

        return importlib.util.find_spec("kokoro") is not None

    def synthesize(self, text: str, voice: str, emotion: float, tone: str = "neutral") -> Audio:  # noqa: ARG002
        import numpy as np

        speed = 1.0 + 0.15 * max(0.0, min(1.0, emotion))  # a touch faster when hyped
        chunks = [audio for _, _, audio in self._pipeline(text, voice=voice or "af_heart", speed=speed)]
        samples = np.concatenate(chunks) if chunks else np.zeros(1, dtype="float32")
        pcm = (np.clip(samples, -1.0, 1.0) * 32767).astype("<i2").tobytes()

        out = io.BytesIO()
        with wave.open(out, "wb") as w:
            w.setnchannels(1)
            w.setsampwidth(2)
            w.setframerate(self.sample_rate)
            w.writeframes(pcm)
        duration_ms = int(len(samples) / self.sample_rate * 1000)
        return Audio(data=out.getvalue(), fmt="wav", duration_ms=duration_ms, sample_rate=self.sample_rate)

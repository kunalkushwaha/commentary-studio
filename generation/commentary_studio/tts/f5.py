from __future__ import annotations

import io
import logging
import wave

from .base import Audio

log = logging.getLogger(__name__)


class F5TTS:
    """F5-TTS backend with zero-shot voice cloning (tech-stack doc: named
    personalities / cloned voices, commercial-friendly licensing). The `voice`
    is a reference-audio path (the persona's clone_ref); the model speaks the
    text in that voice. GPU + model required, so it's an explicit opt-in. Lazy
    import keeps it optional."""

    name = "f5"

    def __init__(self, sample_rate: int = 24000):
        from f5_tts.api import F5TTS as _F5  # noqa: PLC0415 (lazy/optional)

        self.sample_rate = sample_rate
        self._model = _F5()

    @staticmethod
    def available() -> bool:
        import importlib.util

        return importlib.util.find_spec("f5_tts") is not None

    def synthesize(self, text: str, voice: str, emotion: float, tone: str = "neutral") -> Audio:  # noqa: ARG002
        import numpy as np

        # `voice` is a reference audio path for cloning; empty -> default voice.
        wav, sr, _ = self._model.infer(ref_file=voice or None, gen_text=text)
        samples = np.asarray(wav, dtype="float32").flatten()
        pcm = (np.clip(samples, -1.0, 1.0) * 32767).astype("<i2").tobytes()

        out = io.BytesIO()
        with wave.open(out, "wb") as w:
            w.setnchannels(1)
            w.setsampwidth(2)
            w.setframerate(sr or self.sample_rate)
            w.writeframes(pcm)
        return Audio(out.getvalue(), "wav", int(len(samples) / (sr or self.sample_rate) * 1000), sr or self.sample_rate)

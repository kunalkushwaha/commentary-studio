from __future__ import annotations

import io
import logging
import wave

from .base import Audio

log = logging.getLogger(__name__)


class CosyVoice2TTS:
    """CosyVoice2 backend (tech-stack doc: the real-time default, ~150 ms
    streaming, multilingual). Needs a GPU + the model, so it's an explicit
    opt-in (the laptop default stays tone/Kokoro). Lazy import keeps the
    dependency optional; the factory falls back when it isn't installed.
    emotion maps to the model's instruct/speed controls."""

    name = "cosyvoice2"

    def __init__(self, sample_rate: int = 24000, model_dir: str = "pretrained_models/CosyVoice2-0.5B"):
        from cosyvoice.cli.cosyvoice import CosyVoice2  # noqa: PLC0415 (lazy/optional)

        self.sample_rate = sample_rate
        self._model = CosyVoice2(model_dir)

    @staticmethod
    def available() -> bool:
        import importlib.util

        return importlib.util.find_spec("cosyvoice") is not None

    def synthesize(self, text: str, voice: str, emotion: float, tone: str = "neutral") -> Audio:  # noqa: ARG002
        import numpy as np

        speed = 1.0 + 0.15 * max(0.0, min(1.0, emotion))
        chunks = [out["tts_speech"].numpy().flatten()
                  for out in self._model.inference_sft(text, voice or "default", stream=False, speed=speed)]
        samples = np.concatenate(chunks) if chunks else np.zeros(1, dtype="float32")
        pcm = (np.clip(samples, -1.0, 1.0) * 32767).astype("<i2").tobytes()

        out = io.BytesIO()
        with wave.open(out, "wb") as w:
            w.setnchannels(1)
            w.setsampwidth(2)
            w.setframerate(self.sample_rate)
            w.writeframes(pcm)
        return Audio(out.getvalue(), "wav", int(len(samples) / self.sample_rate * 1000), self.sample_rate)

from __future__ import annotations

import io
import logging
import wave

from .base import Audio

log = logging.getLogger(__name__)


class Qwen3TTS:
    """Qwen3-TTS backend — **open-source, local** (Qwen/Qwen3-TTS-12Hz-1.7B,
    via the `qwen-tts` package), behind the same abstraction.

    Expressive + multilingual, with emotion control through a natural-language
    instruct description (the Voice-Design path) — a great fit for emotional
    commentary. It's a 1.7B PyTorch model: a GPU is recommended (vLLM has day-0
    support); on Apple Silicon it falls back to MPS/CPU (slower). Explicit
    opt-in; `auto` never selects it. The model object is injectable so the
    speaker/instruct mapping and Audio wrapping are unit-testable without weights.
    """

    name = "qwen3"

    DEFAULT_MODEL = "Qwen/Qwen3-TTS-12Hz-1.7B-CustomVoice"

    # Persona voice id -> Qwen speaker (from the model's 10 preset speakers).
    _SPEAKER_MAP = {
        "af_heart": "Vivian",
        "am_adam": "Ryan",
        "hf_alpha": "Aiden",
    }
    # Our emotional tone -> a natural-language instruct for Qwen's Voice Design.
    _INSTRUCT = {
        "excited": "Speak with high excitement and rising energy, like a thrilling sports moment.",
        "dramatic": "Speak dramatically, with gravity and intensity.",
        "tense": "Speak with tense, urgent restraint.",
        "disappointed": "Speak in a disappointed, deflated tone.",
        "neutral": "Speak in a clear, natural broadcast tone.",
    }

    def __init__(self, model_id: str = DEFAULT_MODEL, device: str = "", model=None):
        self.model_id = model_id
        self.device = device
        self._model = model  # duck-typed Qwen3TTSModel

    @staticmethod
    def available() -> bool:
        import importlib.util

        return importlib.util.find_spec("qwen_tts") is not None

    @classmethod
    def build(cls, model_id: str = DEFAULT_MODEL) -> "Qwen3TTS":
        import torch
        from qwen_tts import Qwen3TTSModel

        if torch.cuda.is_available():
            device, dtype = "cuda:0", torch.bfloat16
        elif getattr(torch.backends, "mps", None) and torch.backends.mps.is_available():
            device, dtype = "mps", torch.float32  # Apple Silicon
        else:
            device, dtype = "cpu", torch.float32
        log.info("qwen3-tts: loading %s on %s", model_id, device)
        model = Qwen3TTSModel.from_pretrained(model_id, device_map=device, dtype=dtype)
        return cls(model_id, device, model)

    def _speaker(self, voice: str) -> str:
        return self._SPEAKER_MAP.get(voice, "Vivian")

    def synthesize(self, text: str, voice: str, emotion: float, tone: str = "neutral") -> Audio:  # noqa: ARG002
        if self._model is None:
            return _silence()
        instruct = self._INSTRUCT.get(tone, self._INSTRUCT["neutral"])
        # Prefer the Voice-Design (instruct) path for emotion; fall back to a
        # preset speaker if this checkpoint only does custom-voice.
        if hasattr(self._model, "generate_voice_design"):
            wavs, sr = self._model.generate_voice_design(text=text, instruct=instruct)
        else:
            wavs, sr = self._model.generate_custom_voice(
                text=text, language="English", speaker=self._speaker(voice)
            )
        return _to_audio(wavs, sr)


def _to_audio(wavs, sr: int) -> Audio:
    # wavs: float samples (numpy array / torch tensor / list) in [-1, 1].
    try:
        import numpy as np

        samples = np.asarray(wavs, dtype="float32").flatten()
        pcm = (np.clip(samples, -1.0, 1.0) * 32767).astype("<i2").tobytes()
        n = len(samples)
    except Exception:  # noqa: BLE001  (no numpy — best effort)
        import struct

        flat = list(wavs)
        pcm = b"".join(struct.pack("<h", max(-32767, min(32767, int(x * 32767)))) for x in flat)
        n = len(flat)
    out = io.BytesIO()
    with wave.open(out, "wb") as w:
        w.setnchannels(1)
        w.setsampwidth(2)
        w.setframerate(sr)
        w.writeframes(pcm)
    return Audio(data=out.getvalue(), fmt="wav", duration_ms=int(n / sr * 1000), sample_rate=sr)


def _silence(sr: int = 24000) -> Audio:
    out = io.BytesIO()
    with wave.open(out, "wb") as w:
        w.setnchannels(1)
        w.setsampwidth(2)
        w.setframerate(sr)
        w.writeframes(b"\x00\x00" * int(sr * 0.2))
    return Audio(data=out.getvalue(), fmt="wav", duration_ms=200, sample_rate=sr)

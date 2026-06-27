from __future__ import annotations

import io
import logging
import os
import wave

from .base import Audio

log = logging.getLogger(__name__)


class Qwen3TTS:
    """Qwen3-TTS backend (Alibaba DashScope) behind the same abstraction.

    Qwen3-TTS-Flash is expressive + multilingual, which suits emotional
    commentary. It's a hosted API, so it needs DASHSCOPE_API_KEY + network and is
    an explicit opt-in (the local default stays `say`/Kokoro). The HTTP client is
    injectable so selection + tone→style + Audio wrapping are unit-testable
    without a key; `build()` wires the real DashScope client.

    NOTE: the exact DashScope call/voice ids should be confirmed against current
    docs when a key is available — that detail lives only in `_DashScopeClient`.
    """

    name = "qwen3"

    # Map persona voice ids -> Qwen voice names (placeholders; set real ones).
    _VOICE_MAP = {
        "af_heart": "Cherry",
        "am_adam": "Ethan",
        "hf_alpha": "Dylan",
    }
    # Tone -> a style/emotion hint the model can act on.
    _STYLE = {
        "excited": "excited and energetic",
        "dramatic": "dramatic and intense",
        "tense": "tense and urgent",
        "disappointed": "disappointed and subdued",
        "neutral": "natural broadcast tone",
    }

    def __init__(self, model: str, client=None):
        self.model = model
        self._client = client  # callable: (model, text, voice, style) -> (bytes, fmt, sr, dur_ms)

    @staticmethod
    def available() -> bool:
        import importlib.util

        return bool(os.environ.get("DASHSCOPE_API_KEY")) and (
            importlib.util.find_spec("dashscope") is not None
        )

    @classmethod
    def build(cls, model: str = "qwen3-tts-flash") -> "Qwen3TTS":
        return cls(model, client=_DashScopeClient())

    def _voice(self, voice: str) -> str:
        return self._VOICE_MAP.get(voice, "Cherry")

    def synthesize(self, text: str, voice: str, emotion: float, tone: str = "neutral") -> Audio:  # noqa: ARG002
        if self._client is None:
            # No client (e.g. misconfigured) — emit a tiny silence rather than crash.
            return _silence(24000)
        style = self._STYLE.get(tone, self._STYLE["neutral"])
        data, fmt, sr, dur_ms = self._client(self.model, text, self._voice(voice), style)
        if dur_ms <= 0 and fmt == "wav":
            dur_ms = _wav_duration_ms(data)
        return Audio(data=data, fmt=fmt, duration_ms=dur_ms, sample_rate=sr)


class _DashScopeClient:
    """Thin DashScope adapter. Best-effort; verify the call against live docs."""

    def __call__(self, model, text, voice, style):  # pragma: no cover (needs a key)
        import urllib.request

        import dashscope

        dashscope.api_key = os.environ["DASHSCOPE_API_KEY"]
        resp = dashscope.audio.qwen_tts.SpeechSynthesizer.call(
            model=model, text=text, voice=voice
        )
        audio = resp.output.audio
        url = getattr(audio, "url", None)
        if url:
            data = urllib.request.urlopen(url).read()
        else:
            import base64

            data = base64.b64decode(audio.data)
        # Qwen TTS returns wav (24kHz) by default.
        return data, "wav", 24000, 0


def _wav_duration_ms(data: bytes) -> int:
    try:
        with wave.open(io.BytesIO(data), "rb") as w:
            return int(w.getnframes() / w.getframerate() * 1000)
    except Exception:  # noqa: BLE001
        return 0


def _silence(sr: int) -> Audio:
    out = io.BytesIO()
    with wave.open(out, "wb") as w:
        w.setnchannels(1)
        w.setsampwidth(2)
        w.setframerate(sr)
        w.writeframes(b"\x00\x00" * int(sr * 0.2))
    return Audio(data=out.getvalue(), fmt="wav", duration_ms=200, sample_rate=sr)

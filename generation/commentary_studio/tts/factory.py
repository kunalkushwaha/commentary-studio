from __future__ import annotations

import logging

from .base import TTSProvider
from .cosyvoice2 import CosyVoice2TTS
from .f5 import F5TTS
from .kokoro import KokoroTTS
from .macsay import SayTTS
from .qwen import Qwen3TTS
from .tone import ToneTTS

log = logging.getLogger(__name__)


def build_tts(backend: str, *, sample_rate: int = 24000) -> TTSProvider:
    """Construct a TTS backend by name.

    "auto" prefers Kokoro (real speech) when importable, then macOS `say` (real
    speech, zero deps), else the dependency-free tone placeholder. The GPU
    backends (cosyvoice2 streaming default, f5 voice cloning) are explicit
    opt-ins.
    """
    if backend == "tone":
        return ToneTTS(sample_rate)
    if backend == "kokoro":
        return KokoroTTS(sample_rate)
    if backend == "say":
        return SayTTS(sample_rate)
    if backend == "cosyvoice2":
        return CosyVoice2TTS(sample_rate)
    if backend == "f5":
        return F5TTS(sample_rate)
    if backend in ("qwen", "qwen3"):
        return Qwen3TTS.build()
    if backend == "auto":
        if KokoroTTS.available():
            try:
                log.info("tts: using kokoro backend")
                return KokoroTTS(sample_rate)
            except Exception as e:  # noqa: BLE001  (model/espeak load can fail many ways)
                log.warning("tts: kokoro load failed (%s); trying say/tone", e)
        if SayTTS.available():
            log.info("tts: using macOS 'say' backend (real speech)")
            return SayTTS(sample_rate)
        log.info("tts: no speech backend available, using tone placeholder")
        return ToneTTS(sample_rate)
    raise ValueError(f"unknown TTS backend: {backend!r}")

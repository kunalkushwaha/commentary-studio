from __future__ import annotations

import logging

from .base import TTSProvider
from .kokoro import KokoroTTS
from .tone import ToneTTS

log = logging.getLogger(__name__)


def build_tts(backend: str, *, sample_rate: int = 24000) -> TTSProvider:
    """Construct a TTS backend by name.

    "auto" prefers Kokoro when importable, else the dependency-free tone backend.
    """
    if backend == "tone":
        return ToneTTS(sample_rate)
    if backend == "kokoro":
        return KokoroTTS(sample_rate)
    if backend == "auto":
        if KokoroTTS.available():
            try:
                log.info("tts: using kokoro backend")
                return KokoroTTS(sample_rate)
            except Exception as e:  # noqa: BLE001  (model/espeak load can fail many ways)
                log.warning("tts: kokoro load failed (%s); using tone backend", e)
        else:
            log.info("tts: kokoro not installed, using tone backend")
        return ToneTTS(sample_rate)
    raise ValueError(f"unknown TTS backend: {backend!r}")

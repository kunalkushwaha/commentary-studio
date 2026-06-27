from __future__ import annotations

import logging
import platform
import shutil
import subprocess
import tempfile

from .base import Audio

log = logging.getLogger(__name__)


class SayTTS:
    """macOS `say` backend — real spoken commentary with zero extra deps, ideal
    for the local demo on a Mac (no GPU, no model downloads). Not for
    production (the open-source CosyVoice/Kokoro backends are), but it makes the
    laptop demo actually *talk*. emotion maps to speaking rate; `voice` is a
    macOS voice name (e.g. "Daniel", "Samantha")."""

    name = "say"

    # Map persona voice ids (Kokoro names) onto macOS system voices so the demo
    # gets distinct voices. Unknown ids fall back to the system default voice.
    _VOICE_MAP = {
        "af_heart": "Samantha",
        "am_adam": "Daniel",
        "hf_alpha": "Rishi",
    }

    def __init__(self, sample_rate: int = 24000):
        self.sample_rate = sample_rate

    @staticmethod
    def available() -> bool:
        return platform.system() == "Darwin" and shutil.which("say") is not None

    def _voice(self, voice: str) -> str:
        return self._VOICE_MAP.get(voice, "")

    def synthesize(self, text: str, voice: str, emotion: float) -> Audio:
        emotion = max(0.0, min(1.0, emotion))
        rate = int(170 + 60 * emotion)  # words/min: calmer -> faster as energy rises
        with tempfile.NamedTemporaryFile(suffix=".wav", delete=False) as tmp:
            path = tmp.name
        cmd = ["say", "--file-format=WAVE", f"--data-format=LEI16@{self.sample_rate}",
               "-o", path, "-r", str(rate)]
        mac_voice = self._voice(voice)
        if mac_voice:
            cmd += ["-v", mac_voice]
        cmd.append(text)
        try:
            subprocess.run(cmd, check=True, capture_output=True, timeout=20)
            with open(path, "rb") as fh:
                data = fh.read()
        finally:
            import os
            try:
                os.remove(path)
            except OSError:
                pass
        duration_ms = _wav_duration_ms(data)
        return Audio(data=data, fmt="wav", duration_ms=duration_ms, sample_rate=self.sample_rate)


def _wav_duration_ms(data: bytes) -> int:
    import io
    import wave

    try:
        with wave.open(io.BytesIO(data), "rb") as w:
            return int(w.getnframes() / w.getframerate() * 1000)
    except Exception:  # noqa: BLE001
        return 0

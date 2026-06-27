"""TTS provider abstraction (design doc §8.8, tech-stack TTS stack).

Vendor-agnostic interface `synthesize(text, voice, emotion) -> Audio`. Phase 0:
  - ToneTTS   : zero-dependency, emits a valid WAV sized to the text (always works)
  - KokoroTTS : Kokoro-82M, the tech-stack local/dev default (used if installed)

The factory selects by config; "auto" prefers Kokoro when importable, else tone.
CosyVoice2 (streaming) and F5-TTS (cloning) plug in behind the same interface
in P2.
"""
from .base import Audio, TTSProvider
from .factory import build_tts

__all__ = ["Audio", "TTSProvider", "build_tts"]

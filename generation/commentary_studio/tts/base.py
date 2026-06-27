from __future__ import annotations

from dataclasses import dataclass
from typing import Protocol


@dataclass
class Audio:
    """Synthesized audio + metadata for the rendered Beat."""
    data: bytes
    fmt: str            # e.g. "wav"
    duration_ms: int
    sample_rate: int


class TTSProvider(Protocol):
    """Vendor-agnostic speech synthesis."""

    name: str

    def synthesize(self, text: str, voice: str, emotion: float, tone: str = "neutral") -> Audio:
        """Render text to audio. emotion in [0,1] is intensity; tone is the
        emotional colour (excited/dramatic/tense/disappointed/neutral) used by
        backends that support expressive prosody."""
        ...

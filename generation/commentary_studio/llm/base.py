from __future__ import annotations

from dataclasses import dataclass
from typing import Protocol


@dataclass
class GenerateOptions:
    language: str = "en"
    max_tokens: int = 120
    # The deterministic scaffold line; backends may polish it or fall back to it.
    fallback: str = ""


class LLMProvider(Protocol):
    """Vendor-agnostic text generation."""

    name: str

    def generate(self, prompt: str, opts: GenerateOptions) -> str:
        """Return generated commentary text for the prompt."""
        ...

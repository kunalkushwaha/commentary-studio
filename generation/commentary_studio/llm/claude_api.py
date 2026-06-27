from __future__ import annotations

import logging
import os

from .base import GenerateOptions

log = logging.getLogger(__name__)


class ClaudeAPILLM:
    """Claude Messages API backend (tech-stack doc: production LLM).

    Same prompts as the `claude -p` dev backend, but a real streaming-capable API
    call instead of a per-beat subprocess — this is the path that scales and hits
    the Broadcast latency budget. The client is injectable so the parsing logic
    is testable without the SDK or an API key; `build()` constructs the real
    Anthropic client lazily. On any error it falls back to the grounded scaffold
    line so a beat is never dropped.
    """

    name = "claude_api"

    def __init__(self, model: str, client=None):
        self.model = model
        self._client = client  # duck-typed: client.messages.create(...)

    @staticmethod
    def available() -> bool:
        import importlib.util

        return bool(os.environ.get("ANTHROPIC_API_KEY")) and (
            importlib.util.find_spec("anthropic") is not None
        )

    @classmethod
    def build(cls, model: str) -> "ClaudeAPILLM":
        from anthropic import Anthropic  # lazy/optional import

        return cls(model, client=Anthropic())

    def generate(self, prompt: str, opts: GenerateOptions) -> str:
        if self._client is None:
            return opts.fallback.strip()
        try:
            msg = self._client.messages.create(
                model=self.model,
                max_tokens=opts.max_tokens,
                messages=[{"role": "user", "content": prompt}],
            )
            text = _extract_text(msg)
            return text or opts.fallback.strip()
        except Exception as e:  # noqa: BLE001  (never let a beat die on an API hiccup)
            log.warning("claude_api failed (%s); using fallback line", e)
            return opts.fallback.strip()


def _extract_text(msg) -> str:
    """Pull the text out of an Anthropic Message (list of content blocks)."""
    parts = []
    for block in getattr(msg, "content", []) or []:
        text = getattr(block, "text", None)
        if text:
            parts.append(text)
    return " ".join(parts).strip()

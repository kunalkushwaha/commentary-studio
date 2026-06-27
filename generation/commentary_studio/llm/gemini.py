from __future__ import annotations

import logging
import os

from .base import GenerateOptions

log = logging.getLogger(__name__)


class GeminiLLM:
    """Google Gemini backend (tech-stack doc: a second routed LLM behind the
    same interface). Lets a deployment route per tier/cost — e.g. a cheaper
    Gemini model for light beats. Client is injectable for testing; `build()`
    constructs the real google-genai client lazily. Falls back to the grounded
    line on any error."""

    name = "gemini"

    def __init__(self, model: str, client=None):
        self.model = model
        self._client = client  # duck-typed: client.models.generate_content(...)

    @staticmethod
    def available() -> bool:
        import importlib.util

        has_key = bool(os.environ.get("GEMINI_API_KEY") or os.environ.get("GOOGLE_API_KEY"))
        return has_key and importlib.util.find_spec("google.genai") is not None

    @classmethod
    def build(cls, model: str) -> "GeminiLLM":
        from google import genai  # lazy/optional import

        return cls(model or "gemini-2.0-flash", client=genai.Client())

    def generate(self, prompt: str, opts: GenerateOptions) -> str:
        if self._client is None:
            return opts.fallback.strip()
        try:
            resp = self._client.models.generate_content(model=self.model, contents=prompt)
            text = (getattr(resp, "text", "") or "").strip()
            return text or opts.fallback.strip()
        except Exception as e:  # noqa: BLE001
            log.warning("gemini failed (%s); using fallback line", e)
            return opts.fallback.strip()

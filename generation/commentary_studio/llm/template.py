from __future__ import annotations

from .base import GenerateOptions


class TemplateLLM:
    """Deterministic backend: returns the prompt's scaffold line.

    Zero dependencies, no network — guarantees the Phase-0 pipeline runs on any
    laptop. The prompt builder already produced a grounded line in
    opts.fallback, so this backend simply returns it.
    """

    name = "template"

    def generate(self, prompt: str, opts: GenerateOptions) -> str:  # noqa: ARG002
        return opts.fallback.strip()

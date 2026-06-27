from __future__ import annotations

import logging

from .base import LLMProvider
from .claude_api import ClaudeAPILLM
from .claude_cli import ClaudeCLILLM
from .gemini import GeminiLLM
from .template import TemplateLLM

log = logging.getLogger(__name__)


def build_llm(backend: str, *, cli_path: str = "claude", model: str = "") -> LLMProvider:
    """Construct an LLM backend by name.

    "auto" prefers the production Claude API (when ANTHROPIC_API_KEY + SDK are
    present), then the `claude -p` CLI, then the zero-dependency template.
    """
    if backend == "template":
        return TemplateLLM()
    if backend == "claude_cli":
        return ClaudeCLILLM(cli_path, model)
    if backend == "claude_api":
        return ClaudeAPILLM.build(model)
    if backend == "gemini":
        return GeminiLLM.build(model)
    if backend == "auto":
        if ClaudeAPILLM.available():
            log.info("llm: using claude_api backend")
            return ClaudeAPILLM.build(model)
        if ClaudeCLILLM.available(cli_path):
            log.info("llm: using claude_cli backend")
            return ClaudeCLILLM(cli_path, model)
        log.info("llm: no Claude API/CLI available, using template backend")
        return TemplateLLM()
    raise ValueError(f"unknown LLM backend: {backend!r}")

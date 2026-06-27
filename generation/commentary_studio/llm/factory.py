from __future__ import annotations

import logging

from .base import LLMProvider
from .claude_cli import ClaudeCLILLM
from .template import TemplateLLM

log = logging.getLogger(__name__)


def build_llm(backend: str, *, cli_path: str = "claude", model: str = "") -> LLMProvider:
    """Construct an LLM backend by name.

    "auto" prefers the Claude CLI when present, else the template backend.
    """
    if backend == "template":
        return TemplateLLM()
    if backend == "claude_cli":
        return ClaudeCLILLM(cli_path, model)
    if backend == "auto":
        if ClaudeCLILLM.available(cli_path):
            log.info("llm: using claude_cli backend")
            return ClaudeCLILLM(cli_path, model)
        log.info("llm: claude CLI not found, using template backend")
        return TemplateLLM()
    raise ValueError(f"unknown LLM backend: {backend!r}")

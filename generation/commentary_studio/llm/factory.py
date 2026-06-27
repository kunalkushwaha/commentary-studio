from __future__ import annotations

import logging

from .base import LLMProvider
from .claude_api import ClaudeAPILLM
from .claude_cli import ClaudeCLILLM
from .gemini import GeminiLLM
from .ollama import OllamaLLM
from .template import TemplateLLM

log = logging.getLogger(__name__)


def build_llm(
    backend: str, *, cli_path: str = "claude", model: str = "", cli_timeout: float = 90.0,
    ollama_model: str = "llama3.2:3b", ollama_host: str = "http://localhost:11434",
) -> LLMProvider:
    """Construct an LLM backend by name.

    "auto" prefers the production Claude API (key+SDK), then the `claude -p` CLI,
    then a local Ollama model (free, offline), then the zero-dependency template.
    """
    if backend == "template":
        return TemplateLLM()
    if backend == "claude_cli":
        return ClaudeCLILLM(cli_path, model, cli_timeout)
    if backend == "claude_api":
        return ClaudeAPILLM.build(model)
    if backend == "gemini":
        return GeminiLLM.build(model)
    if backend == "ollama":
        return OllamaLLM(ollama_model, ollama_host)
    if backend == "auto":
        if ClaudeAPILLM.available():
            log.info("llm: using claude_api backend")
            return ClaudeAPILLM.build(model)
        if ClaudeCLILLM.available(cli_path):
            log.info("llm: using claude_cli backend")
            return ClaudeCLILLM(cli_path, model, cli_timeout)
        if OllamaLLM.available(ollama_host):
            log.info("llm: using local ollama backend (%s)", ollama_model)
            return OllamaLLM(ollama_model, ollama_host)
        log.info("llm: no Claude/Ollama available, using template backend")
        return TemplateLLM()
    raise ValueError(f"unknown LLM backend: {backend!r}")

"""LLM provider abstraction (design doc §8.7, tech-stack LLM stack).

Vendor-agnostic interface `generate(prompt, opts) -> str`. Phase 0 ships:
  - TemplateLLM   : deterministic, zero-dependency (always available)
  - ClaudeCLILLM  : shells out to `claude -p` (tech-stack local/dev backend)

The factory selects a backend by config; "auto" prefers claude_cli when the CLI
is present, else the template. Production swaps in the streaming Claude Messages
API behind this same interface (P3-2).
"""
from .base import LLMProvider, GenerateOptions
from .factory import build_llm

__all__ = ["LLMProvider", "GenerateOptions", "build_llm"]

from __future__ import annotations

import logging
import shutil
import subprocess

from .base import GenerateOptions

log = logging.getLogger(__name__)


class ClaudeCLILLM:
    """`claude -p` headless backend (tech-stack doc: local/dev LLM).

    Shells out to the Claude CLI to get the pipeline working end-to-end with
    zero model infra. Per-beat subprocess spawn does not stream or scale — the
    production path swaps this for the streaming Claude Messages API behind the
    same interface (P3-2). On any failure it falls back to the grounded scaffold
    line so a beat is never dropped.
    """

    name = "claude_cli"

    def __init__(self, cli_path: str = "claude", model: str = ""):
        self.cli_path = cli_path
        self.model = model

    @staticmethod
    def available(cli_path: str = "claude") -> bool:
        return shutil.which(cli_path) is not None

    def generate(self, prompt: str, opts: GenerateOptions) -> str:
        cmd = [self.cli_path, "-p", prompt]
        if self.model:
            cmd += ["--model", self.model]
        try:
            out = subprocess.run(
                cmd, capture_output=True, text=True, timeout=30, check=True
            )
            text = out.stdout.strip()
            return text or opts.fallback.strip()
        except (subprocess.SubprocessError, OSError) as e:
            log.warning("claude_cli failed (%s); using fallback line", e)
            return opts.fallback.strip()

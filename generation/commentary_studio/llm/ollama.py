from __future__ import annotations

import json
import logging
import urllib.error
import urllib.request

from .base import GenerateOptions

log = logging.getLogger(__name__)


class OllamaLLM:
    """Local LLM via Ollama (Llama/Qwen/Mistral/…) behind the same interface.

    A fully-local, free text backend — pairs well with the `say` voice for a
    no-API pipeline that still writes much richer commentary than the template.
    Talks to Ollama's HTTP API directly (no SDK dep). On any error it falls back
    to the grounded scaffold line so a beat is never dropped.
    """

    name = "ollama"

    def __init__(self, model: str, host: str = "http://localhost:11434", post=None, timeout: float = 120.0):
        self.model = model
        self.host = host.rstrip("/")
        self._timeout = timeout
        self._post = post or self._http_post  # injectable for tests

    @staticmethod
    def available(host: str = "http://localhost:11434") -> bool:
        try:
            with urllib.request.urlopen(host.rstrip("/") + "/api/tags", timeout=2) as r:
                data = json.loads(r.read())
            return bool(data.get("models"))
        except Exception:  # noqa: BLE001
            return False

    def generate(self, prompt: str, opts: GenerateOptions) -> str:
        body = {
            "model": self.model,
            "prompt": prompt,
            "stream": False,
            # keep_alive holds the model in memory between beats so only the first
            # call pays the cold-load cost (a real-time pacing concern).
            "keep_alive": "10m",
            "options": {"num_predict": opts.max_tokens, "temperature": 0.8},
        }
        try:
            resp = self._post(self.host + "/api/generate", body)
            text = (resp.get("response") or "").strip()
            return text or opts.fallback.strip()
        except Exception as e:  # noqa: BLE001
            log.warning("ollama failed (%s); using fallback line", e)
            return opts.fallback.strip()

    def _http_post(self, url: str, body: dict) -> dict:
        req = urllib.request.Request(
            url, data=json.dumps(body).encode(), headers={"Content-Type": "application/json"}
        )
        with urllib.request.urlopen(req, timeout=self._timeout) as r:
            return json.loads(r.read())

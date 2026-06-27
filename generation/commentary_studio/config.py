"""Environment-driven config for the generation service.

Mirrors the spine's principle: anything that varies by deployment is a config
value with a safe default, never a hardcoded constant.
"""
from __future__ import annotations

import os
from dataclasses import dataclass, field


def _env(key: str, default: str) -> str:
    v = os.environ.get(key)
    return v if v else default


@dataclass
class Config:
    kafka_brokers: list[str] = field(
        default_factory=lambda: _env("CS_KAFKA_BROKERS", "localhost:19092").split(",")
    )
    topic_beats: str = _env("CS_TOPIC_BEATS", "cs.beats")
    topic_beats_rendered: str = _env("CS_TOPIC_BEATS_RENDERED", "cs.beats.rendered")
    consumer_group: str = _env("CS_GEN_GROUP", "generation")

    # LLM backend: "auto" picks claude_cli if available else template.
    llm_backend: str = _env("CS_LLM_BACKEND", "auto")
    claude_cli_path: str = _env("CS_CLAUDE_CLI", "claude")
    claude_model: str = _env("CS_CLAUDE_MODEL", "claude-haiku-4-5-20251001")
    claude_cli_timeout: float = float(_env("CS_CLAUDE_CLI_TIMEOUT", "90"))
    ollama_model: str = _env("CS_OLLAMA_MODEL", "llama3.2:3b")
    ollama_host: str = _env("CS_OLLAMA_HOST", "http://localhost:11434")

    # Commentary length. 0 = classic one-liner; >0 requests richer multi-sentence
    # commentary of ~N words (scaled up for marquee tiers). The filter's length
    # cap auto-scales with this word budget, so filter_max_chars is just the
    # one-liner floor — no need to bump them in lockstep.
    beat_target_words: int = int(_env("CS_BEAT_TARGET_WORDS", "0"))
    filter_max_chars: int = int(_env("CS_FILTER_MAX_CHARS", "240"))

    # TTS backend: "auto" picks kokoro if installed else tone.
    tts_backend: str = _env("CS_TTS_BACKEND", "auto")
    tts_sample_rate: int = int(_env("CS_TTS_SAMPLE_RATE", "24000"))

    # Object storage (MinIO / S3) for generated audio.
    s3_endpoint: str = _env("CS_S3_ENDPOINT", "localhost:9000")
    s3_access_key: str = _env("CS_S3_ACCESS_KEY", "minioadmin")
    s3_secret_key: str = _env("CS_S3_SECRET_KEY", "minioadmin")
    s3_bucket: str = _env("CS_S3_BUCKET", "cs-audio")
    s3_secure: bool = _env("CS_S3_SECURE", "false").lower() == "true"

    # Historical & knowledge store (enrichment). Empty DSN disables enrichment.
    postgres_dsn: str = _env(
        "CS_POSTGRES_DSN", "postgresql://studio:studio@localhost:5432/studio"
    )
    enrich: bool = _env("CS_ENRICH", "true").lower() != "false"

    @classmethod
    def load(cls) -> "Config":
        return cls()

"""Entrypoint: run the generation service.

    python -m commentary_studio
"""
from __future__ import annotations

import logging

from . import knowledge as kb
from .config import Config
from .filter import Filter
from .llm import build_llm
from .service import GenerationService
from .storage import ObjectStore
from .tts import build_tts

log = logging.getLogger(__name__)


def main() -> None:
    logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(message)s")
    cfg = Config.load()

    llm = build_llm(
        cfg.llm_backend, cli_path=cfg.claude_cli_path, model=cfg.claude_model, cli_timeout=cfg.claude_cli_timeout,
        ollama_model=cfg.ollama_model, ollama_host=cfg.ollama_host,
    )
    tts = build_tts(cfg.tts_backend, sample_rate=cfg.tts_sample_rate)
    store = ObjectStore(
        cfg.s3_endpoint, cfg.s3_access_key, cfg.s3_secret_key, cfg.s3_bucket, cfg.s3_secure
    )

    knowledge = None
    if cfg.enrich and cfg.postgres_dsn:
        try:
            knowledge = kb.from_dsn(cfg.postgres_dsn)
            log.info("enrichment: knowledge store enabled")
        except Exception as e:  # noqa: BLE001
            log.warning("enrichment disabled (%s)", e)

    svc = GenerationService(
        llm, tts, Filter(max_chars=cfg.filter_max_chars), store,
        knowledge=knowledge, target_words=cfg.beat_target_words,
    )
    svc.run(cfg.kafka_brokers, cfg.topic_beats, cfg.topic_beats_rendered, cfg.consumer_group)


if __name__ == "__main__":
    main()

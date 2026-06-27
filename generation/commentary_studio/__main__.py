"""Entrypoint: run the generation service.

    python -m commentary_studio
"""
from __future__ import annotations

import logging

from .config import Config
from .filter import Filter
from .llm import build_llm
from .service import GenerationService
from .storage import ObjectStore
from .tts import build_tts


def main() -> None:
    logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(message)s")
    cfg = Config.load()

    llm = build_llm(cfg.llm_backend, cli_path=cfg.claude_cli_path, model=cfg.claude_model)
    tts = build_tts(cfg.tts_backend, sample_rate=cfg.tts_sample_rate)
    store = ObjectStore(
        cfg.s3_endpoint, cfg.s3_access_key, cfg.s3_secret_key, cfg.s3_bucket, cfg.s3_secure
    )
    svc = GenerationService(llm, tts, Filter(), store)
    svc.run(cfg.kafka_brokers, cfg.topic_beats, cfg.topic_beats_rendered, cfg.consumer_group)


if __name__ == "__main__":
    main()

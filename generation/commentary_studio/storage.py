"""Object storage for generated audio (tech-stack doc: S3/GCS for replay/cache).

Phase 0 targets MinIO (S3-compatible) from the local stack. Live audio could
stream directly later; for now every beat's audio is stored and referenced by
an s3:// URI carried in the Beat.
"""
from __future__ import annotations

import hashlib
import io
import logging

from .tts.base import Audio

log = logging.getLogger(__name__)


class ObjectStore:
    """Stores audio objects in an S3-compatible bucket (MinIO)."""

    def __init__(self, endpoint: str, access_key: str, secret_key: str, bucket: str, secure: bool = False):
        from minio import Minio  # lazy import so unit tests need no client

        self._client = Minio(endpoint, access_key=access_key, secret_key=secret_key, secure=secure)
        self._bucket = bucket
        self._ensure_bucket()

    def _ensure_bucket(self) -> None:
        if not self._client.bucket_exists(self._bucket):
            self._client.make_bucket(self._bucket)
            log.info("created bucket %s", self._bucket)

    def put_audio(self, stream_id: str, beat_id: str, audio: Audio) -> str:
        key = f"{stream_id}/{_safe(beat_id)}.{audio.fmt}"
        self._client.put_object(
            self._bucket, key, io.BytesIO(audio.data), length=len(audio.data),
            content_type=f"audio/{audio.fmt}",
        )
        return f"s3://{self._bucket}/{key}"

    def cached_audio(self, text: str, voice: str, language: str, synth, variant: str = "") -> tuple[str, int, str]:
        """Content-addressed audio: identical (variant, text, voice, language)
        reuses the stored object instead of re-synthesizing (a cost lever —
        commentary repeats lines like "Dot ball"). `variant` (the TTS backend)
        is part of the key so switching backends never serves stale audio.
        Returns (ref, duration_ms, fmt). `synth` is called only on a cache miss."""
        digest = hashlib.sha1(f"{variant}|{language}|{voice}|{text}".encode()).hexdigest()
        key = f"cache/{digest}.wav"
        try:
            st = self._client.stat_object(self._bucket, key)
            meta = st.metadata or {}
            dur = int(meta.get("x-amz-meta-duration-ms") or meta.get("duration-ms") or 0)
            return f"s3://{self._bucket}/{key}", dur, "wav"
        except Exception:  # noqa: BLE001  (treat any stat miss as "not cached")
            audio = synth()
            self._client.put_object(
                self._bucket, key, io.BytesIO(audio.data), length=len(audio.data),
                content_type=f"audio/{audio.fmt}",
                metadata={"duration-ms": str(audio.duration_ms)},
            )
            return f"s3://{self._bucket}/{key}", audio.duration_ms, audio.fmt


def _safe(s: str) -> str:
    return s.replace(":", "_").replace("/", "_")

# Generation (Python) service image. Generated protobuf code is committed.
# Kokoro TTS and the Anthropic SDK are optional extras (not installed here to
# keep the base image small); enable them via build args when needed.
FROM python:3.11-slim AS base
WORKDIR /app

# Install runtime deps first for layer caching.
COPY pyproject.toml ./
COPY commentary_studio/ ./commentary_studio/
RUN pip install --no-cache-dir .

ENV PYTHONUNBUFFERED=1
# The service consumes cs.beats and produces cs.beats.rendered.
ENTRYPOINT ["python", "-m", "commentary_studio"]

#!/usr/bin/env bash
# Live browser demo with SPOKEN commentary. Starts the full pipeline, serves the
# demo page, and pushes a match through the live webhook. Open the page, click
# Connect, and you'll hear it. Catch-up replay means you can connect any time.
#
#   make demo-live          # then open http://localhost:8000  and click Connect
#
# Backends (env): CS_LLM_BACKEND=claude_cli|template  CS_TTS_BACKEND=say|qwen3
#   Qwen3-TTS (local, open-weights) needs a torch venv — one-time setup:
#     cd generation && uv venv --python 3.11 .venv-qwen \
#       && uv pip install --python .venv-qwen/bin/python \
#            qwen-tts soundfile numpy protobuf kafka-python-ng minio "psycopg[binary]"
#   then:  CS_TTS_BACKEND=qwen3 make demo-live   (this script auto-uses .venv-qwen)
#   (Qwen3-TTS is ~50s/synthesis on Apple-Silicon MPS — great quality, slow.)
#
#   Kokoro-82M (local, FAST ~3s/clip, no GPU) — the recommended local voice:
#     uv pip install --python generation/.venv-qwen/bin/python \
#         kokoro "misaki[en]" soundfile \
#       && uv pip install --python generation/.venv-qwen/bin/python \
#         "en_core_web_sm @ https://github.com/explosion/spacy-models/releases/download/en_core_web_sm-3.8.0/en_core_web_sm-3.8.0-py3-none-any.whl"
#     then:  CS_TTS_BACKEND=kokoro make demo-live
#
# Ctrl-C to stop. Requires `make up` first.
set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
export PATH="$HOME/go/bin:$HOME/.local/bin:$PATH"
export CS_KAFKA_BROKERS="${CS_KAFKA_BROKERS:-localhost:19092}"
export PYTHONUNBUFFERED=1
export CS_LLM_BACKEND="${CS_LLM_BACKEND:-template}"   # instant; set claude_cli/ollama for richer text
export CS_TTS_BACKEND="${CS_TTS_BACKEND:-auto}"       # auto -> macOS 'say' (real speech)
export CS_BEAT_TARGET_WORDS="${CS_BEAT_TARGET_WORDS:-0}"   # 0=one-liner; e.g. 60 for big broadcast calls
export CS_FILTER_MAX_CHARS="${CS_FILTER_MAX_CHARS:-100}"   # room for longer commentary

STREAM="${STREAM:-ipl-final-demo}"
SAMPLE="${SAMPLE:-$ROOT/data/samples/ipl_final_over.jsonl}"
DOMAIN="${DOMAIN:-cricket}"
DELAY="${DELAY:-3s}"
G="live-$(date +%s)"
PY="$ROOT/generation/.venv/bin/python"
# torch-based TTS backends (Qwen3-TTS, Kokoro) live in a separate 3.11 venv.
case "$CS_TTS_BACKEND" in
  qwen3|qwen|kokoro)
    if [ -x "$ROOT/generation/.venv-qwen/bin/python" ]; then
      PY="$ROOT/generation/.venv-qwen/bin/python"
      echo "==> using .venv-qwen (torch TTS: $CS_TTS_BACKEND)"
    fi ;;
esac
PY="${CS_GEN_PYTHON:-$PY}"   # explicit override wins

echo "==> building spine"; ( cd "$ROOT/spine" && go build -o /tmp/cs-spine ./cmd/spine ) || exit 1

echo "==> resetting topics + state"
for t in cs.events cs.beats cs.beats.rendered; do
  docker exec cs-redpanda rpk topic delete "$t" >/dev/null 2>&1 || true
  docker exec cs-redpanda rpk topic create "$t" -p 3 >/dev/null 2>&1 || true
done
docker exec cs-redis redis-cli FLUSHALL >/dev/null 2>&1 || true
mc() { docker run --rm --network commentary-studio_default \
  -e MC_HOST_local=http://minioadmin:minioadmin@minio:9000 minio/mc "$@" >/dev/null 2>&1 || true; }
mc mb -p local/cs-audio
mc anonymous set download local/cs-audio   # so the browser can fetch audio

PIDS=()
cleanup() { kill "${PIDS[@]}" 2>/dev/null || true; pkill -f commentary_studio 2>/dev/null || true; }
trap cleanup EXIT INT TERM

echo "==> llm=$CS_LLM_BACKEND tts=$CS_TTS_BACKEND target_words=$CS_BEAT_TARGET_WORDS"
echo "==> starting pace, generation, deliver, ingest-serve, web"
/tmp/cs-spine pace --group "$G-pace" >/tmp/cs-pace.log 2>&1 & PIDS+=($!)
( cd "$ROOT/generation" && CS_GEN_GROUP="$G-gen" "$PY" -m commentary_studio ) >/tmp/cs-gen.log 2>&1 & PIDS+=($!)
CS_DELIVERY_ADDR=:8090 /tmp/cs-spine deliver --group "$G-del" >/tmp/cs-del.log 2>&1 & PIDS+=($!)
/tmp/cs-spine ingest-serve --addr :8091 >/tmp/cs-serve.log 2>&1 & PIDS+=($!)
( cd "$ROOT/sdk/demo" && "$PY" -m http.server 8000 ) >/tmp/cs-web.log 2>&1 & PIDS+=($!)
sleep 4

echo ""
echo "==========================================================="
echo "  OPEN:  http://localhost:8000"
echo "  stream id is already '$STREAM' — click CONNECT, then listen."
echo "  (clicking Connect unmutes browser autoplay; audio is spoken via macOS 'say')"
echo "==========================================================="
echo ""
echo "==> pushing $(basename "$SAMPLE") ($DOMAIN) through the live webhook (every $DELAY) ..."
/tmp/cs-spine feedsim --url http://localhost:8091 --domain "$DOMAIN" --file "$SAMPLE" --delay "$DELAY"

# Also populate the football demo so the UI's stream selector has both sports
# ready (skipped if it's already the primary, or via PUSH_FOOTBALL=0).
if [ "${PUSH_FOOTBALL:-1}" = "1" ] && [ "$DOMAIN" != "football" ]; then
  echo "==> also pushing the football demo (ucl-final) for the selector ..."
  /tmp/cs-spine feedsim --url http://localhost:8091 --domain football \
    --file "$ROOT/data/samples/football_finish.jsonl" --delay "$DELAY"
fi
echo "==> matches pushed. Pick a stream in the UI; beats are buffered (reconnect any time)."
echo "==> press Ctrl-C to stop the demo."
# Keep services up so the browser stays connected.
while true; do sleep 3600; done

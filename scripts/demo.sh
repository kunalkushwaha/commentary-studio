#!/usr/bin/env bash
# Phase-0 end-to-end demo: replay a match through the whole pipeline and watch
# live text + audio commentary come out (TASKS.md P0-EXIT).
#
#   make demo                 # replay at a live cadence, print the transcript
#   make demo DELAY=0         # as fast as possible
#   CS_LLM_BACKEND=claude_cli make demo   # use the real LLM (slower)
#
# Requires the local stack (make up). Leaves nothing running.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
export PATH="$HOME/go/bin:$HOME/.local/bin:$PATH"
export CS_KAFKA_BROKERS="${CS_KAFKA_BROKERS:-localhost:19092}"
export PYTHONUNBUFFERED=1
export CS_LLM_BACKEND="${CS_LLM_BACKEND:-template}"

SAMPLE="${SAMPLE:-$ROOT/data/samples/ipl_final_over.jsonl}"
STREAM="${STREAM:-ipl-final-demo}"
DELAY="${DELAY:-3s}"
G="demo-$(date +%s)"
PY="$ROOT/generation/.venv/bin/python"

echo "==> building spine"
( cd "$ROOT/spine" && go build -o /tmp/cs-spine ./cmd/spine )

echo "==> resetting topics + state"
for t in cs.events cs.beats cs.beats.rendered; do
  docker exec cs-redpanda rpk topic delete "$t" >/dev/null 2>&1 || true
  docker exec cs-redpanda rpk topic create "$t" -p 3 >/dev/null 2>&1 || true
done
docker exec cs-redis redis-cli FLUSHALL >/dev/null 2>&1 || true

# Make the audio bucket browser-readable so the demo page can play it.
mc_cmd() { docker run --rm --network commentary-studio_default \
  -e MC_HOST_local=http://minioadmin:minioadmin@minio:9000 minio/mc "$@" >/dev/null 2>&1 || true; }
mc_cmd mb -p local/cs-audio
mc_cmd anonymous set download local/cs-audio

PIDS=()
cleanup() { kill "${PIDS[@]}" 2>/dev/null || true; pkill -f commentary_studio 2>/dev/null || true; }
trap cleanup EXIT

echo "==> starting generation (llm=$CS_LLM_BACKEND), pace, deliver"
( cd "$ROOT/generation" && CS_GEN_GROUP="$G-gen" "$PY" -m commentary_studio ) >/tmp/cs-gen.log 2>&1 & PIDS+=($!)
/tmp/cs-spine pace    --group "$G-pace" >/tmp/cs-pace.log 2>&1 & PIDS+=($!)
CS_DELIVERY_ADDR=:8090 /tmp/cs-spine deliver --group "$G-del" >/tmp/cs-deliver.log 2>&1 & PIDS+=($!)
sleep 4

echo "==> open the browser demo:  python3 -m http.server -d $ROOT/sdk/demo 8000  then visit http://localhost:8000"
echo "==> subscribing to stream '$STREAM' and replaying $(basename "$SAMPLE") (delay=$DELAY)"
echo "------------------------------------------------------------------"
curl -sN "localhost:8090/streams/$STREAM/sse" | \
  "$PY" -c '
import sys, json
for line in sys.stdin:
    if line.startswith("data:"):
        try: b = json.loads(line[5:])
        except Exception: continue
        bar = "#" * int(b.get("energy",0)*20)
        print("  [%-20s %.2f] %s" % (bar, b.get("energy",0), b["text"]), flush=True)
' & PIDS+=($!)
sleep 1

/tmp/cs-spine ingest --file "$SAMPLE" --delay "$DELAY"
sleep 6
echo "------------------------------------------------------------------"
echo "==> done. audio objects:"
docker run --rm --network commentary-studio_default \
  -e MC_HOST_local=http://minioadmin:minioadmin@minio:9000 minio/mc \
  ls -r "local/cs-audio/$STREAM/" 2>/dev/null | sed 's/^/    /'

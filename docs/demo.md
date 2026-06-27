# Demo runbook — `make demo-live`

Everything you can do with the live browser demo: backends, voices, personas,
real match data, and troubleshooting. The demo replays a match through the full
pipeline and streams **spoken commentary** to a browser page.

```bash
make up          # once: boot Redpanda + Redis + Postgres(pgvector) + MinIO
make demo-live   # then open http://localhost:8000 → Connect → ▶ Play feed
```

`make demo-live` runs `scripts/demo-live.sh`: it resets topics/state, starts the
spine (pace + deliver + ingest-serve), the Python generation service, and a web
server, makes the audio bucket browser-readable, and replays a match through the
live webhook. **Ctrl-C stops it.**

> In the browser: **Connect** subscribes (and unlocks audio); **▶ Play feed**
> plays everything received in order (the reliable button in any browser); you
> can also **click any line** to replay just that one, and **🔊 Test sound**
> checks your speakers independently.

---

## Quick recipes

```bash
# Fast & local — instant template text, real macOS `say` voice:
make demo-live

# Rich AI commentary (Claude CLI) + fast local Kokoro voice + longer calls:
CS_LLM_BACKEND=claude_cli CS_TTS_BACKEND=kokoro CS_BEAT_TARGET_WORDS=45 CS_SINGLE_TIER=false make demo-live

# A REAL recorded match (England v Sri Lanka T20, from open Cricsheet data):
SAMPLE=data/samples/real_eng_sl_finish.jsonl STREAM=real-1490677 \
  CS_TTS_BACKEND=kokoro make demo-live

# Football instead of cricket:
SAMPLE=data/samples/football_finish.jsonl STREAM=ucl-final DOMAIN=football make demo-live

# Slow it down / speed it up (replay cadence):
DELAY=12s make demo-live
```

## All the knobs

| Env var | Values | Default | What it does |
|---|---|---|---|
| `CS_LLM_BACKEND` | `template`, `claude_cli`, `claude_api`, `ollama`, `gemini` | `template` | who writes the commentary text |
| `CS_TTS_BACKEND` | `say`, `kokoro`, `qwen3`, `tone`, `cosyvoice2`, `f5` | `auto` (`say` on macOS) | the voice |
| `CS_BEAT_TARGET_WORDS` | `0`–`~70` | `0` | `0` = one-liner; higher = richer multi-sentence calls (scaled up for big moments) |
| `CS_SINGLE_TIER` | `true`, `false` | `true` | `false` lets significance pick the tier (marquee moments get Full-LLM, longest calls) |
| `DELAY` | e.g. `8s`, `0` | `3s` | replay cadence (one event every N) |
| `SAMPLE` | path to a `.jsonl` | the IPL demo over | which match file to replay |
| `STREAM` | stream id | `ipl-final-demo` | which stream the browser subscribes to (must match the file's `match_id`) |
| `DOMAIN` | `cricket`, `football` | `cricket` | which adapter to use |
| `CS_GEN_PYTHON` | path to a python | auto | force a specific interpreter (advanced) |

## LLM backends — who writes the words

| Backend | Quality | Speed | Needs |
|---|---|---|---|
| `template` | deterministic one-liners | ⚡ instant | nothing (default) |
| `claude_cli` | excellent, full broadcast prose | 🐢 ~25–40 s/long beat | the `claude` CLI on PATH |
| `claude_api` | excellent, streaming (production path) | ⚡ fast | `ANTHROPIC_API_KEY` + the SDK |
| `ollama` | good, local & free | medium | Ollama running + a model (`ollama pull llama3.2:3b`) |
| `gemini` | good | fast | `GEMINI_API_KEY` |

```bash
CS_LLM_BACKEND=claude_cli make demo-live          # rich, slow
CS_LLM_BACKEND=ollama CS_OLLAMA_MODEL=llama3.2:3b make demo-live   # local, free
```

Tuning: `CS_CLAUDE_CLI_TIMEOUT=120` (longer beats need more time), `CS_CLAUDE_MODEL=claude-haiku-4-5-20251001`.

## TTS backends — the voice

| Backend | Quality | Speed (local) | Setup |
|---|---|---|---|
| `say` (macOS) | good, emotional prosody | ⚡ instant | built in on macOS |
| `kokoro` | great, natural | ⚡ ~3 s/clip | torch venv (below) — **recommended local** |
| `qwen3` | excellent, expressive, multilingual | 🐢 ~50 s/clip on MPS | torch venv (below) |
| `cosyvoice2` | excellent, streaming | (GPU) | GPU + model weights |
| `f5` | voice cloning | (GPU) | GPU + reference audio |
| `tone` | placeholder beep (no speech) | ⚡ | none — last-resort fallback |

```bash
make tts-test BACKEND=kokoro      # audition a voice without the full pipeline
CS_TTS_BACKEND=kokoro make demo-live
```

### One-time setup for the torch voices (Kokoro / Qwen3)

`torch` won't resolve in the Python 3.9 generation venv, so the torch-based
voices use a dedicated 3.11 venv (`generation/.venv-qwen`) that `demo-live`
auto-selects. Build it once with [uv](https://github.com/astral-sh/uv):

```bash
cd generation
uv venv --python 3.11 .venv-qwen
uv pip install --python .venv-qwen/bin/python \
  protobuf kafka-python-ng minio "psycopg[binary]" soundfile

# Kokoro (fast, recommended):
uv pip install --python .venv-qwen/bin/python kokoro "misaki[en]"
uv pip install --python .venv-qwen/bin/python \
  "en_core_web_sm @ https://github.com/explosion/spacy-models/releases/download/en_core_web_sm-3.8.0/en_core_web_sm-3.8.0-py3-none-any.whl"

# Qwen3-TTS (heavier, multilingual):
uv pip install --python .venv-qwen/bin/python qwen-tts
```

espeak comes pip-bundled (`espeakng-loader`) — **no Homebrew/system espeak needed**.
Models auto-download to `~/.cache/huggingface` on first use and are then loaded
from cache (no re-download).

## Personas — the commentator

Persona is resolved per stream from the Postgres `streams` table (it shapes the
LLM prompt + the voice). Available presets:

| Persona | Style | Voice | Language |
|---|---|---|---|
| `neutral-en-anchor` | measured broadcast anchor | af_heart | en |
| `excited-en-hype` | high-energy hype | am_adam | en |
| `massy-english` | **flamboyant Ashes-style entertainer** | bm_george | en |
| `excited-hi-anchor` | passionate Hindi commentator | hf_alpha | hi |
| `massy-indian` | larger-than-life, Hinglish flavour | am_michael | en |
| `legend-clone` | cloned/named voice (F5 backend) | (ref audio) | en |

Switch the demo stream's persona:

```bash
docker exec cs-postgres psql -U studio -d studio \
  -c "UPDATE streams SET persona_id='massy-english' WHERE stream_id='ipl-final-demo';"
# then restart the demo (the pace service caches the registry)
```

(The seed in `deploy/local/postgres-init/03-streams.sql` sets the defaults that
persist across `make nuke`.)

## Real match data (Cricsheet)

`scripts/cricsheet_to_jsonl.py` converts free, open [Cricsheet](https://cricsheet.org)
match JSON into the adapter schema:

```bash
python scripts/cricsheet_to_jsonl.py path/to/<id>.json data/samples/<name>.jsonl
SAMPLE=data/samples/<name>.jsonl STREAM=real-<id> make demo-live
```

Committed real samples: `real_eng_sl_t20.jsonl` (full match) and
`real_eng_sl_finish.jsonl` (the chase finish).

## Troubleshooting

**I can't hear anything.**
1. Click **🔊 Test sound** — if you hear *that*, your speakers are fine and it's the pipeline; if not, it's system volume / the tab is muted.
2. You must click **Connect** (it unlocks browser autoplay), then **▶ Play feed**.
3. Hard-refresh the page (⌘⇧R) so the latest JS loads.
4. Check the status text next to the buttons — `received N line(s)` means beats are arriving; a `⚠ audio blocked` message means autoplay is blocked (use ▶ Play feed or click a line).

**Words sound spelled out / odd names.** Captions keep ALL-CAPS for emphasis, but
the audio is lowercased and name-initials dropped (`V Kohli` → "Kohli") so the
TTS speaks words, not letters. If you still hear it, you're on stale audio —
restart so the cache regenerates.

**It's slow to fill.** `claude_cli` is ~25–40 s per long beat (subprocess cost).
For near-real-time use `CS_LLM_BACKEND=template` (instant text) + `kokoro` (~3 s
voice), or wire `claude_api` (streaming). Watch progress: the status shows the
beat count; or scrape `localhost:9090/metrics`-style: `curl localhost:8090/metrics`.

**Re-downloading the model every run?** It isn't — the "Fetching N files" line is
a cache check (instant). The pause is the model loading into memory once per
process; in a long-running deployment it loads once at startup and stays warm.

## Stopping

```bash
# Ctrl-C in the demo-live terminal, or:
pkill -f demo-live; pkill -f commentary_studio; pkill -f cs-spine
make down      # stop the stack (keeps data) · make nuke wipes volumes
```

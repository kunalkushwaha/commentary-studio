#!/usr/bin/env bash
# Quick TTS backend smoke test: synthesize a couple of emotional commentary
# lines with the chosen backend and play them — no full pipeline needed.
#
#   scripts/tts_test.sh [backend] [n]
#     backend: say (default) | qwen3 | tone | kokoro
#     n:       how many sample lines to render (default 2)
#
#   scripts/tts_test.sh qwen3        # test local Qwen3-TTS (slow: ~50s/clip + load)
#   scripts/tts_test.sh say          # macOS say (instant)
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BACKEND="${1:-say}"
N="${2:-2}"

# Qwen3-TTS (torch) lives in the dedicated 3.11 venv.
PY="$ROOT/generation/.venv/bin/python"
if { [ "$BACKEND" = "qwen3" ] || [ "$BACKEND" = "qwen" ]; } && [ -x "$ROOT/generation/.venv-qwen/bin/python" ]; then
  PY="$ROOT/generation/.venv-qwen/bin/python"
fi

echo "==> TTS backend: $BACKEND  (python: $(basename "$(dirname "$(dirname "$PY")")"))"
[ "$BACKEND" = "qwen3" ] && echo "    (first clip includes a ~60s model load; ~50s/clip on MPS)"

cd "$ROOT/generation"
CS_TTS_BACKEND="$BACKEND" "$PY" - "$BACKEND" "$N" <<'PY'
import sys, time, commentary_studio
from commentary_studio.tts import build_tts
backend, n = sys.argv[1], int(sys.argv[2])
samples = [
    ("excited",      "am_adam", 0.95, "FOUR! Kohli threads the cover gap with a glorious drive!"),
    ("dramatic",     "am_adam", 0.95, "GONE! Bumrah strikes — the wicket falls in the final over!"),
    ("disappointed", "af_heart", 0.4, "Oh, and that's a soft dismissal, holed out in the deep."),
    ("tense",        "af_heart", 0.5, "A dot ball under pressure — every run matters now."),
]
tts = build_tts(backend)
t = time.time(); print(f"loaded backend={tts.name} in {time.time()-t:.0f}s")
import subprocess, os
for tone, voice, energy, text in samples[:n]:
    t = time.time()
    a = tts.synthesize(text, voice, energy, tone)
    p = f"/tmp/tts_{tone}.wav"; open(p, "wb").write(a.data)
    print(f"  [{tone:12}] {len(text.split())}w -> {a.duration_ms}ms audio in {time.time()-t:.0f}s")
    if os.path.exists("/usr/bin/afplay"):
        subprocess.run(["afplay", p])
print("done — clips in /tmp/tts_*.wav")
PY

"""Style / safety / dedup filter (design doc §8.7, risk §13).

Enforces length, blocks hallucinated stats (numbers not grounded in the event
context — the single biggest quality risk), scrubs unsafe content, and rejects
near-duplicate phrasing. On rejection the caller falls back to the grounded
template line, so a beat is never dropped — only ungrounded *generated* text is.
"""
from __future__ import annotations

import re
from collections import defaultdict, deque

from .prompt import Facts

_NUMBER_RE = re.compile(r"\d+")
_MAX_CHARS = 240
# Numbers at or above this that aren't grounded look like invented stats
# (averages, years, milestone counts). Small numbers are usually ambient.
_STAT_THRESHOLD = 10

_BANNED = {"damn", "hell"}  # placeholder safety list; real policy is later


class Filter:
    """Stateful per-stream filter (holds recent beats for dedup)."""

    def __init__(self, dedup_window: int = 8, max_chars: int = _MAX_CHARS):
        self._recent: dict[str, deque[str]] = defaultdict(lambda: deque(maxlen=dedup_window))
        self._max_chars = max_chars

    def check(self, stream_id: str, text: str, facts: Facts,
              max_chars: int = 0) -> tuple[bool, str]:
        """Return (ok, reason). reason is empty when ok. `max_chars` (>0)
        overrides the default length cap for this beat — richer tiers ask the
        LLM for multi-sentence commentary, so the cap must scale with the
        requested word budget instead of guillotining it to a one-liner."""
        text = text.strip()
        if not text:
            return False, "empty"
        # The configured cap is a floor; the per-beat word budget raises it when
        # richer commentary was requested, so the two knobs never fight.
        cap = max(max_chars, self._max_chars)
        if len(text) > cap:
            return False, "too_long"

        for n in _ungrounded_numbers(text, facts.allowed_numbers):
            return False, f"hallucinated_number:{n}"

        low = text.lower()
        for w in _BANNED:
            if w in low:
                return False, f"unsafe:{w}"

        norm = _normalize(text)
        if norm in self._recent[stream_id]:
            return False, "duplicate"

        return True, ""

    def remember(self, stream_id: str, text: str) -> None:
        """Record an accepted beat so future near-duplicates are rejected."""
        self._recent[stream_id].append(_normalize(text))


def _ungrounded_numbers(text: str, allowed: set[int]) -> list[int]:
    out = []
    for m in _NUMBER_RE.findall(text):
        n = int(m)
        if n >= _STAT_THRESHOLD and n not in allowed:
            out.append(n)
    return out


def _normalize(text: str) -> str:
    return re.sub(r"\s+", " ", text.strip().lower())

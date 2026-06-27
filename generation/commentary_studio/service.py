"""Generation service: the bridge from cs.beats to cs.beats.rendered.

For each GenerationRequest: build the persona prompt, generate text (LLM),
guard it (filter; fall back to the grounded template line on rejection),
synthesize audio (TTS), store it, and emit a rendered Beat. The async event/beat
flow rides Kafka (tech-stack doc); render() is kept pure of Kafka so it is
unit-testable.
"""
from __future__ import annotations

import logging
import re
import time

from commentary.v1 import beat_pb2
from google.protobuf.timestamp_pb2 import Timestamp

from . import personas
from .filter import Filter
from .llm.base import GenerateOptions, LLMProvider
from .prompt import build_prompt, classify_tone, template_line
from .storage import ObjectStore
from .tts.base import TTSProvider

log = logging.getLogger(__name__)


def _clamp01(x: float) -> float:
    return max(0.0, min(1.0, x))


# A single-letter initial before a capitalized surname ("V Kohli", "J Bumrah").
# Single emphasis words don't exist (those are >=2 letters), so this is safe.
_INITIAL = re.compile(r"\b[A-Z]\b\.?\s+(?=[A-Z][a-z])")


def _speech_text(text: str) -> str:
    """Make text natural for TTS without changing the displayed caption:
    - drop single-letter name initials so "V Kohli" is spoken "Kohli" (not
      "vee kohli" / spelled out);
    - lowercase ALL-CAPS emphasis words (>=2 letters) so "SIX" is a word, not
      letters. Mixed-case names, numbers, and punctuation are untouched."""
    text = _INITIAL.sub("", text)
    out = []
    for tok in text.split(" "):
        letters = [c for c in tok if c.isalpha()]
        if len(letters) >= 2 and all(c.isupper() for c in letters):
            tok = tok.lower()
        out.append(tok)
    return " ".join(out)


class GenerationService:
    def __init__(self, llm: LLMProvider, tts: TTSProvider, filt: Filter, store: ObjectStore,
                 knowledge=None, target_words: int = 0):
        self.llm = llm
        self.tts = tts
        self.filt = filt
        self.store = store
        self.knowledge = knowledge  # optional KnowledgeStore for enrichment
        # Base length for LLM commentary; scaled up for richer tiers. 0 = the
        # classic one-liner. Only the LLM tiers honor it (template stays terse).
        self.target_words = target_words

    # Richer tiers earn proportionally longer commentary.
    _TIER_WORD_SCALE = {
        beat_pb2.INTELLIGENCE_TIER_LIGHT_AI: 0.7,
        beat_pb2.INTELLIGENCE_TIER_ANALYTICAL_HISTORICAL: 1.0,
        beat_pb2.INTELLIGENCE_TIER_FULL_LLM: 1.3,
    }

    def render(self, req: beat_pb2.GenerationRequest) -> beat_pb2.Beat:
        """Produce a fully rendered Beat, with depth set by the intelligence
        tier (design §8.7): Template skips the LLM entirely; Analytical/Full
        pull historical enrichment; richer tiers ask the LLM for more."""
        tier = req.tier
        analytical = tier in (
            beat_pb2.INTELLIGENCE_TIER_ANALYTICAL_HISTORICAL,
            beat_pb2.INTELLIGENCE_TIER_FULL_LLM,
        )
        enrichment = self._enrich(req) if analytical else []
        words = int(self.target_words * self._TIER_WORD_SCALE.get(tier, 1.0)) if self.target_words else 0
        prompt, facts = build_prompt(req, enrichment=enrichment, tier=tier, target_words=words)
        persona = personas.get(req.persona_id)
        fallback = template_line(facts)

        if tier == beat_pb2.INTELLIGENCE_TIER_TEMPLATE:
            text = fallback  # deterministic, no model call — fastest/cheapest
        else:
            # Give the model headroom for longer commentary (~1.6 tokens/word).
            max_tokens = max(120, int(words * 3)) if words else 120
            text = self.llm.generate(
                prompt, GenerateOptions(language=req.language, max_tokens=max_tokens, fallback=fallback)
            )
        # Scale the length cap to the requested word budget (~8 chars/word with
        # headroom) so richer multi-sentence beats aren't rejected as too_long.
        max_chars = int(words * 8) if words else 0
        ok, reason = self.filt.check(req.stream_id, text, facts, max_chars=max_chars)
        if not ok:
            log.info("filter rejected (%s); using grounded fallback", reason)
            text = fallback
            # If even the fallback duplicates a recent beat, let it through —
            # a grounded restate beats silence in Phase 0.
        self.filt.remember(req.stream_id, text)

        emotion = _clamp01(req.energy + persona.energy_bias)
        tone = classify_tone(req.event)
        # Speak emphasis-caps ("SIX", "GONE") as words, not letters — some TTS
        # G2P spells all-caps tokens. Captions keep the caps; only audio differs.
        audio_ref, audio_duration_ms, audio_fmt = self._voice(
            req, _speech_text(text), persona.voice, emotion, tone)

        now = Timestamp()
        now.GetCurrentTime()
        return beat_pb2.Beat(
            beat_id=req.request_id,
            stream_id=req.stream_id,
            event_id=req.event.event_id,
            text=text,
            language=req.language,
            audio_ref=audio_ref,
            audio_format=audio_fmt,
            audio_duration_ms=audio_duration_ms,
            persona_id=req.persona_id,
            energy=emotion,
            significance=req.significance,
            tier=req.tier,
            priority=req.priority,
            created_ts=now,
            play_after_ts=req.play_after_ts,
        )

    def _voice(self, req, text, voice, emotion, tone="neutral") -> tuple[str, int, str]:
        """Synthesize (or reuse cached) audio. Returns (ref, duration_ms, fmt)."""
        synth = lambda: self.tts.synthesize(text, voice, emotion, tone)  # noqa: E731
        cache = getattr(self.store, "cached_audio", None)
        if cache:
            # Tone + intensity are part of the audio, so part of the cache key.
            variant = f"{self.tts.name}:{tone}:{int(emotion * 10)}"
            return cache(text, voice, req.language, synth, variant=variant)
        audio = synth()
        return self.store.put_audio(req.stream_id, req.request_id, audio), audio.duration_ms, audio.fmt

    def _enrich(self, req: beat_pb2.GenerationRequest):
        """Retrieve grounded historical facts about this moment's actors."""
        if not self.knowledge:
            return []
        ev = req.event
        subject_ids = [a.id for a in ev.actors if a.id]
        tags = list(ev.tags) + [a.role for a in ev.actors]
        if "runs_required" in ev.state_delta.fields:
            tags.append("chase")
        if ev.state_delta.fields.get("over") and ev.state_delta.fields["over"].number_value >= 16:
            tags.append("death_overs")
        return self.knowledge.retrieve(ev.domain, subject_ids, tags, limit=2)

    def run(self, brokers: list[str], topic_in: str, topic_out: str, group: str) -> None:
        """Consume GenerationRequests and produce rendered Beats (blocking)."""
        from kafka import KafkaConsumer, KafkaProducer

        consumer = KafkaConsumer(
            topic_in, bootstrap_servers=brokers, group_id=group,
            auto_offset_reset="earliest", enable_auto_commit=True,
            value_deserializer=lambda b: b,
        )
        producer = KafkaProducer(bootstrap_servers=brokers)
        log.info("generation: %s -> %s (group=%s, llm=%s, tts=%s)",
                 topic_in, topic_out, group, self.llm.name, self.tts.name)

        try:
            for msg in consumer:
                req = beat_pb2.GenerationRequest()
                try:
                    req.ParseFromString(msg.value)
                except Exception as e:  # noqa: BLE001
                    log.warning("bad GenerationRequest: %s", e)
                    continue
                t0 = time.time()
                beat = self.render(req)
                producer.send(topic_out, key=beat.stream_id.encode(), value=beat.SerializeToString())
                producer.flush()
                took = int((time.time() - t0) * 1000)
                budget = req.latency_budget_ms or 0
                flag = " OVER-BUDGET" if budget and took > budget else ""
                log.info("beat %s rendered in %dms (budget %dms)%s: %r",
                         beat.beat_id, took, budget, flag, beat.text)
        finally:
            consumer.close()
            producer.close()

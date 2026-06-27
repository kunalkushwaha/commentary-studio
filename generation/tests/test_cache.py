import commentary_studio  # noqa: F401
from commentary.v1 import beat_pb2, event_pb2
from google.protobuf.struct_pb2 import Struct

from commentary_studio.filter import Filter
from commentary_studio.llm.template import TemplateLLM
from commentary_studio.service import GenerationService
from commentary_studio.tts.base import Audio


class CountingTTS:
    name = "counting"

    def __init__(self):
        self.calls = 0

    def synthesize(self, text, voice, emotion, tone="neutral"):
        self.calls += 1
        return Audio(data=b"RIFFfake", fmt="wav", duration_ms=1234, sample_rate=24000)


class CachingFakeStore:
    """Mimics ObjectStore.cached_audio with an in-memory content cache."""

    def __init__(self):
        self.objects = {}

    def cached_audio(self, text, voice, language, synth, variant=""):
        key = (variant, language, voice, text)
        if key not in self.objects:
            a = synth()
            self.objects[key] = (f"s3://t/{len(self.objects)}.wav", a.duration_ms, a.fmt)
        return self.objects[key]


def _req(rid):
    payload = Struct()
    payload.update({"runs_batter": 0, "runs_extras": 0})
    delta = Struct()
    delta.update({"team_score": 50, "wickets": 2, "over": 10.1})
    ev = event_pb2.Event(
        event_id=rid, stream_id="m1", domain="cricket", type="delivery",
        actors=[event_pb2.Actor(id="p_a", role="batter", display_name="A"),
                event_pb2.Actor(id="p_b", role="bowler", display_name="B")],
        payload=payload, state_delta=delta, tags=["dot"],
    )
    return beat_pb2.GenerationRequest(
        request_id=rid, stream_id="m1", event=ev, persona_id="neutral-en-anchor",
        language="en", energy=0.2, tier=beat_pb2.INTELLIGENCE_TIER_TEMPLATE,
    )


def test_repeated_line_reuses_cached_audio():
    tts = CountingTTS()
    store = CachingFakeStore()
    svc = GenerationService(TemplateLLM(), tts, Filter(dedup_window=0), store)

    # Two "Dot ball" beats (Template tier -> identical deterministic text).
    b1 = svc.render(_req("d1"))
    b2 = svc.render(_req("d2"))

    assert b1.text == b2.text == "Dot ball. B keeps A quiet."
    assert b1.audio_ref == b2.audio_ref          # same cached object
    assert tts.calls == 1                          # synthesized once, reused once
    assert b2.audio_duration_ms == 1234

import commentary_studio  # noqa: F401
from commentary.v1 import beat_pb2, event_pb2
from google.protobuf.struct_pb2 import Struct

from commentary_studio.filter import Filter
from commentary_studio.llm.template import TemplateLLM
from commentary_studio.service import GenerationService
from commentary_studio.tts.tone import ToneTTS


class FakeStore:
    def __init__(self):
        self.calls = []

    def put_audio(self, stream_id, beat_id, audio):
        self.calls.append((stream_id, beat_id, len(audio.data)))
        return f"s3://test/{stream_id}/{beat_id}.{audio.fmt}"


def make_request(runs=4, shot="cover-drive", energy=0.6, persona="excited-en-hype"):
    payload = Struct()
    payload.update({"runs_batter": runs, "runs_extras": 0, "shot": shot, "wicket_kind": ""})
    delta = Struct()
    delta.update({"team_score": 143, "wickets": 3, "over": 18.3, "runs_required": 7})
    ev = event_pb2.Event(
        event_id="m1:1:18.3", stream_id="m1", domain="cricket", type="delivery",
        actors=[
            event_pb2.Actor(id="p_kohli", role="batter", display_name="V Kohli"),
            event_pb2.Actor(id="p_bumrah", role="bowler", display_name="J Bumrah"),
        ],
        payload=payload, state_delta=delta, tags=["boundary", "four"],
    )
    return beat_pb2.GenerationRequest(
        request_id="beat:m1:1:18.3", stream_id="m1", event=ev,
        persona_id=persona, language="en", energy=energy, significance=energy,
        tier=beat_pb2.INTELLIGENCE_TIER_LIGHT_AI, priority=60,
    )


def _service():
    return GenerationService(TemplateLLM(), ToneTTS(), Filter(), FakeStore())


def test_render_produces_complete_beat():
    svc = _service()
    beat = svc.render(make_request())

    assert beat.beat_id == "beat:m1:1:18.3" and beat.stream_id == "m1"
    assert beat.event_id == "m1:1:18.3"
    assert "FOUR" in beat.text and "143 for 3" in beat.text
    assert beat.audio_ref.startswith("s3://test/m1/") and beat.audio_format == "wav"
    assert beat.audio_duration_ms > 0
    # Persona energy bias (excited +0.15) applied on top of request energy 0.6.
    assert abs(beat.energy - 0.75) < 1e-6
    assert beat.tier == beat_pb2.INTELLIGENCE_TIER_LIGHT_AI


def test_render_grounded_no_hallucinated_numbers():
    svc = _service()
    beat = svc.render(make_request())
    import re
    for n in map(int, re.findall(r"\d+", beat.text)):
        assert n < 10 or n in (143, 3, 4, 7), f"ungrounded number {n} in {beat.text!r}"


def test_render_audio_stored_once():
    store = FakeStore()
    svc = GenerationService(TemplateLLM(), ToneTTS(), Filter(), store)
    svc.render(make_request())
    assert len(store.calls) == 1

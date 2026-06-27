import commentary_studio  # noqa: F401
from commentary.v1 import beat_pb2, event_pb2
from google.protobuf.struct_pb2 import Struct

from commentary_studio import prompt
from commentary_studio.filter import Filter
from commentary_studio.service import GenerationService
from commentary_studio.llm.template import TemplateLLM
from commentary_studio.tts.tone import ToneTTS


def cricket_filler_event():
    delta = Struct()
    delta.update({"team_score": 142, "wickets": 3, "over": 18.4, "runs_required": 8})
    return event_pb2.Event(
        event_id="m1:1:18.4", stream_id="m1", domain="cricket", type="delivery",
        actors=[event_pb2.Actor(id="p_k", role="batter", display_name="V Kohli")],
        state_delta=delta, payload=Struct(), tags=["boundary"],
    )


def test_cricket_filler_line_is_situational():
    line = prompt.filler_line(cricket_filler_event())
    assert "142 for 3" in line and "8 runs needed" in line


def test_football_filler_line():
    payload = Struct()
    payload.update({"home_team": "Arsenal", "away_team": "Chelsea"})
    delta = Struct()
    delta.update({"home_score": 2, "away_score": 1, "minute": 70})
    ev = event_pb2.Event(stream_id="f", domain="football", type="shot", payload=payload, state_delta=delta)
    line = prompt.filler_line(ev)
    assert "Arsenal 2, Chelsea 1" in line and "70" in line


def test_filler_request_renders_color_beat():
    svc = GenerationService(TemplateLLM(), ToneTTS(), Filter(), _FakeStore())
    req = beat_pb2.GenerationRequest(
        request_id="filler:m1:1", stream_id="m1", event=cricket_filler_event(),
        persona_id="neutral-en-anchor", language="en", energy=0.3,
        tier=beat_pb2.INTELLIGENCE_TIER_ANALYTICAL_HISTORICAL, filler=True,
    )
    beat = svc.render(req)
    assert "142 for 3" in beat.text and "needed" in beat.text  # situational, not a moment


class _FakeStore:
    def put_audio(self, s, b, a):
        return "s3://t/x.wav"

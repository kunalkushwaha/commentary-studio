import commentary_studio  # noqa: F401
from commentary.v1 import beat_pb2, event_pb2
from google.protobuf.struct_pb2 import Struct

from commentary_studio import prompt
from commentary_studio.filter import Filter
from commentary_studio.service import GenerationService
from commentary_studio.llm.template import TemplateLLM
from commentary_studio.tts.tone import ToneTTS


def goal_event(home=2, away=1, minute=78, etype="goal", assist="M Odegaard"):
    payload = Struct()
    payload.update({"team": "Arsenal", "home_team": "Arsenal", "away_team": "Chelsea"})
    delta = Struct()
    delta.update({"home_score": home, "away_score": away, "minute": minute})
    actors = [event_pb2.Actor(id="p_saka", role="scorer", display_name="B Saka")]
    if assist:
        actors.append(event_pb2.Actor(id="p_ode", role="assist", display_name=assist))
    return event_pb2.Event(
        event_id="epl-1:%d:0:%s" % (minute, etype), stream_id="epl-1",
        domain="football", type=etype, actors=actors, payload=payload, state_delta=delta,
        tags=["goal"] if etype == "goal" else [etype],
    )


def test_football_facts_and_template():
    f = prompt.extract_facts(goal_event())
    assert f.domain == "football"
    assert 2 in f.allowed_numbers and 78 in f.allowed_numbers
    assert "GOAL!" in f.template and "B Saka" in f.template and "Odegaard" in f.template


def test_football_prompt_is_football_flavored():
    req = beat_pb2.GenerationRequest(
        request_id="b", stream_id="epl-1", event=goal_event(),
        persona_id="excited-en-hype", language="en", energy=0.9,
    )
    p, facts = prompt.build_prompt(req)
    assert "football" in p.lower() and "B Saka" in p and "invent nothing" in p.lower()
    assert facts.domain == "football"


def test_football_renders_through_same_pipeline():
    class FakeStore:
        def put_audio(self, s, b, a):
            return f"s3://test/{s}/{b}.{a.fmt}"

    svc = GenerationService(TemplateLLM(), ToneTTS(), Filter(), FakeStore())
    req = beat_pb2.GenerationRequest(
        request_id="beat:epl-1:78:0:goal", stream_id="epl-1", event=goal_event(),
        persona_id="excited-en-hype", language="en", energy=0.95, significance=0.95,
    )
    beat = svc.render(req)
    assert "GOAL!" in beat.text and "B Saka" in beat.text
    assert beat.audio_ref.endswith(".wav") and beat.audio_duration_ms > 0


def test_football_red_card_template():
    f = prompt.extract_facts(goal_event(etype="red_card", assist=""))
    assert "RED CARD!" in f.template

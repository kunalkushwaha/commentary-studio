import commentary_studio  # noqa: F401
from commentary.v1 import beat_pb2, event_pb2
from google.protobuf.struct_pb2 import Struct

from commentary_studio.filter import Filter
from commentary_studio.knowledge import KnowledgeStore
from commentary_studio.service import GenerationService
from commentary_studio.tts.tone import ToneTTS


class SpyLLM:
    name = "spy"

    def __init__(self):
        self.calls = 0
        self.last_prompt = ""

    def generate(self, prompt, opts):  # noqa: ARG002
        self.calls += 1
        self.last_prompt = prompt
        return "Kohli drives Bumrah for FOUR."


class FakeStore:
    def put_audio(self, s, b, a):
        return "s3://t/x.wav"


def _req(tier):
    payload = Struct()
    payload.update({"runs_batter": 4, "shot": "cover-drive"})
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
        request_id="b", stream_id="m1", event=ev, persona_id="neutral-en-anchor",
        language="en", energy=0.6, significance=0.6, tier=tier,
    )


def _fake_knowledge():
    rows = [{"subject_id": "p_kohli", "fact": "Kohli averages 52 in chases",
             "tags": ["chase", "batter"], "numbers": [52], "weight": 1.5}]
    return KnowledgeStore(lambda d, ids: rows)


def test_template_tier_skips_the_llm():
    spy = SpyLLM()
    svc = GenerationService(spy, ToneTTS(), Filter(), FakeStore())
    beat = svc.render(_req(beat_pb2.INTELLIGENCE_TIER_TEMPLATE))
    assert spy.calls == 0  # no model call on the cheapest tier
    assert "FOUR!" in beat.text  # deterministic template


def test_light_ai_tier_calls_llm_without_enrichment():
    spy = SpyLLM()
    svc = GenerationService(spy, ToneTTS(), Filter(), FakeStore(), knowledge=_fake_knowledge())
    svc.render(_req(beat_pb2.INTELLIGENCE_TIER_LIGHT_AI))
    assert spy.calls == 1
    assert "verified facts" not in spy.last_prompt  # no enrichment block at this tier


def test_analytical_tier_pulls_enrichment_into_prompt():
    spy = SpyLLM()
    svc = GenerationService(spy, ToneTTS(), Filter(), FakeStore(), knowledge=_fake_knowledge())
    svc.render(_req(beat_pb2.INTELLIGENCE_TIER_ANALYTICAL_HISTORICAL))
    assert spy.calls == 1
    assert "averages 52" in spy.last_prompt and "weaving in" in spy.last_prompt.lower()


def test_full_llm_tier_allows_longer_arc():
    spy = SpyLLM()
    svc = GenerationService(spy, ToneTTS(), Filter(), FakeStore(), knowledge=_fake_knowledge())
    svc.render(_req(beat_pb2.INTELLIGENCE_TIER_FULL_LLM))
    assert "momentum" in spy.last_prompt.lower()

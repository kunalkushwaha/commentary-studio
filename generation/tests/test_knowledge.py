import commentary_studio  # noqa: F401
from commentary.v1 import beat_pb2, event_pb2
from google.protobuf.struct_pb2 import Struct

from commentary_studio import prompt
from commentary_studio.knowledge import Fact, KnowledgeStore, rank_facts


def test_rank_prefers_situational_relevance():
    facts = [
        Fact("Kohli averages 52 in chases", [52], "p_kohli", ["chase", "batter"], 1.5),
        Fact("Kohli debuted in 2008", [2008], "p_kohli", ["history"], 1.0),
    ]
    ranked = rank_facts(facts, ["chase", "batter", "boundary"], limit=2)
    assert len(ranked) == 1  # the 2008 fact has no situational overlap -> dropped
    assert ranked[0].numbers == [52]


def test_store_retrieve_with_fake_fetch():
    rows = [
        {"subject_id": "p_kohli", "fact": "Kohli averages 52 in chases", "tags": ["chase", "batter"], "numbers": [52], "weight": 1.5},
        {"subject_id": "p_bumrah", "fact": "Bumrah concedes 6 at the death", "tags": ["death_overs", "bowler"], "numbers": [6], "weight": 1.2},
    ]
    store = KnowledgeStore(lambda domain, ids: rows)
    got = store.retrieve("cricket", ["p_kohli", "p_bumrah"], ["chase", "batter"], limit=2)
    assert len(got) == 1 and got[0].subject_id == "p_kohli"


def test_retrieve_failure_is_swallowed():
    def boom(domain, ids):
        raise RuntimeError("db down")

    store = KnowledgeStore(boom)
    assert store.retrieve("cricket", ["p_kohli"], ["chase"]) == []  # never breaks a beat


def test_enrichment_extends_allowed_numbers_and_prompt():
    payload = Struct()
    payload.update({"runs_batter": 4, "shot": "cover-drive"})
    delta = Struct()
    delta.update({"team_score": 143, "wickets": 3, "over": 18.3, "runs_required": 7})
    ev = event_pb2.Event(
        event_id="m1:1:18.3", stream_id="m1", domain="cricket", type="delivery",
        actors=[event_pb2.Actor(id="p_kohli", role="batter", display_name="V Kohli")],
        payload=payload, state_delta=delta, tags=["boundary", "four"],
    )
    req = beat_pb2.GenerationRequest(request_id="b", stream_id="m1", event=ev, language="en", energy=0.6)
    enrichment = [Fact("Kohli averages 52 in run-chases", [52], "p_kohli", ["chase"], 1.5)]

    p, facts = prompt.build_prompt(req, enrichment=enrichment)
    assert "averages 52" in p and "Context you MAY weave in" in p
    assert 52 in facts.allowed_numbers  # retrieved number is now grounded

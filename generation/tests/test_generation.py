import commentary_studio  # noqa: F401  (sets up pb import path)
from commentary.v1 import beat_pb2, event_pb2
from google.protobuf.struct_pb2 import Struct

from commentary_studio import prompt
from commentary_studio.filter import Filter
from commentary_studio.llm import GenerateOptions, build_llm
from commentary_studio.llm.template import TemplateLLM


def make_event(runs=0, wicket="", shot="", score=143, wickets=3, over=18.3, req=7):
    payload = Struct()
    payload.update({"runs_batter": runs, "runs_extras": 0, "shot": shot, "wicket_kind": wicket})
    delta = Struct()
    delta.update({"team_score": score, "wickets": wickets, "over": over, "runs_required": req})
    tags = []
    if wicket:
        tags = ["wicket"]
    elif runs == 6:
        tags = ["boundary", "six"]
    elif runs == 4:
        tags = ["boundary", "four"]
    return event_pb2.Event(
        event_id="m1:1:18.3", stream_id="m1", domain="cricket", type="delivery",
        actors=[
            event_pb2.Actor(id="p_kohli", role="batter", display_name="V Kohli"),
            event_pb2.Actor(id="p_bumrah", role="bowler", display_name="J Bumrah"),
        ],
        payload=payload, state_delta=delta, tags=tags,
    )


def make_request(ev, persona="neutral-en-anchor", energy=0.6, lang="en"):
    return beat_pb2.GenerationRequest(
        request_id="beat:" + ev.event_id, stream_id=ev.stream_id, event=ev,
        persona_id=persona, language=lang, energy=energy, significance=energy,
    )


def test_facts_and_template_four():
    f = prompt.extract_facts(make_event(runs=4, shot="cover-drive"))
    assert f.batter == "V Kohli" and f.bowler == "J Bumrah"
    assert f.runs == 4 and 143 in f.allowed_numbers
    line = prompt.template_line(f)
    assert "FOUR" in line and "cover-drive" in line and "143 for 3" in line


def test_template_wicket_and_dot():
    assert "WICKET" in prompt.template_line(prompt.extract_facts(make_event(wicket="caught")))
    assert "Dot ball" in prompt.template_line(prompt.extract_facts(make_event(runs=0)))


def test_build_prompt_includes_persona_and_facts():
    p, facts = prompt.build_prompt(make_request(make_event(runs=6), persona="excited-en-hype"))
    assert "excitable" in p.lower() or "high-energy" in p.lower()
    assert "V Kohli" in p and "invent nothing" in p.lower()
    assert facts.runs == 6


def test_template_llm_returns_grounded_fallback():
    llm = TemplateLLM()
    out = llm.generate("ignored", GenerateOptions(fallback="FOUR! Kohli drives."))
    assert out == "FOUR! Kohli drives."


def test_auto_factory_falls_back_to_template(monkeypatch):
    monkeypatch.setattr("commentary_studio.llm.claude_api.ClaudeAPILLM.available", staticmethod(lambda *_: False))
    monkeypatch.setattr("commentary_studio.llm.claude_cli.ClaudeCLILLM.available", staticmethod(lambda *_: False))
    monkeypatch.setattr("commentary_studio.llm.ollama.OllamaLLM.available", staticmethod(lambda *_: False))
    assert build_llm("auto").name == "template"


def test_filter_accepts_grounded_line():
    f = Filter()
    facts = prompt.extract_facts(make_event(runs=4))
    ok, reason = f.check("m1", prompt.template_line(facts), facts)
    assert ok, reason


def test_filter_rejects_hallucinated_stat():
    f = Filter()
    facts = prompt.extract_facts(make_event(runs=4))  # allowed has 143, 4, 3...
    ok, reason = f.check("m1", "Kohli's 87th boundary of a stellar 2019 season!", facts)
    assert not ok and reason.startswith("hallucinated_number")


def test_filter_accepts_over_and_target_numbers():
    # A rich, LLM-style line citing the over (19) and target (186) — all grounded.
    ev = make_event(runs=6, score=182, wickets=5, over=19.4, req=4)
    # add a target to the event's state_delta
    ev.state_delta.update({"target": 186})
    facts = prompt.extract_facts(ev)
    line = "SIX! Kohli launches Bumrah — 182 for 5 after 19.4, chasing 186 with just 4 needed."
    ok, reason = Filter().check("m1", line, facts)
    assert ok, f"legit over/target numbers should pass, got {reason}"


def test_filter_still_rejects_invented_stat():
    facts = prompt.extract_facts(make_event(runs=6, score=182, wickets=5, over=19.4, req=4))
    ok, reason = Filter().check("m1", "His 73rd six of a record-breaking season!", facts)
    assert not ok and reason.startswith("hallucinated_number")


def test_filter_rejects_duplicate():
    f = Filter()
    facts = prompt.extract_facts(make_event(runs=4))
    line = prompt.template_line(facts)
    ok, _ = f.check("m1", line, facts)
    assert ok
    f.remember("m1", line)
    ok2, reason = f.check("m1", line, facts)
    assert not ok2 and reason == "duplicate"

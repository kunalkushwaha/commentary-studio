"""Prompt & persona builder (design doc §8.7).

Assembles the LLM prompt from the triggering event, the recent window, the
persona, the target language, and the energy level. Crucially it also extracts
the set of *grounded facts* (and the numbers within them) so the style/safety
filter can reject anything the model invents (design §13 — no hallucinated
stats).
"""
from __future__ import annotations

from dataclasses import dataclass, field

from commentary.v1 import beat_pb2, event_pb2

from . import personas


@dataclass
class Facts:
    """The only facts a beat is allowed to state."""
    batter: str = ""
    bowler: str = ""
    runs: int = 0
    extras: int = 0
    shot: str = ""
    wicket_kind: str = ""
    team_score: int = 0
    wickets: int = 0
    over: str = ""
    runs_required: int | None = None
    tags: list[str] = field(default_factory=list)
    allowed_numbers: set[int] = field(default_factory=set)


def _num(struct, key: str, default: float = 0.0) -> float:
    f = struct.fields.get(key)
    return f.number_value if f is not None else default


def _str(struct, key: str) -> str:
    f = struct.fields.get(key)
    return f.string_value if f is not None else ""


def extract_facts(ev: event_pb2.Event) -> Facts:
    batter = bowler = ""
    for a in ev.actors:
        if a.role == "batter":
            batter = a.display_name or a.id
        elif a.role == "bowler":
            bowler = a.display_name or a.id

    runs = int(_num(ev.payload, "runs_batter"))
    extras = int(_num(ev.payload, "runs_extras"))
    score = int(_num(ev.state_delta, "team_score"))
    wickets = int(_num(ev.state_delta, "wickets"))
    over_val = _num(ev.state_delta, "over")
    over = f"{over_val:.1f}"

    req = None
    if "runs_required" in ev.state_delta.fields:
        req = int(_num(ev.state_delta, "runs_required"))

    # Numbers the beat is allowed to mention (guards hallucinated stats). These
    # are every figure grounded in the event/state — including the over number
    # and the chase target — so the filter doesn't reject legitimate facts.
    allowed = {runs, extras, score, wickets, int(over_val)}
    if req is not None:
        allowed.add(req)
    if "target" in ev.state_delta.fields:
        allowed.add(int(_num(ev.state_delta, "target")))
    allowed.discard(0)  # 0 is ambient; don't over-constrain

    return Facts(
        batter=batter, bowler=bowler, runs=runs, extras=extras,
        shot=_str(ev.payload, "shot"), wicket_kind=_str(ev.payload, "wicket_kind"),
        team_score=score, wickets=wickets, over=over, runs_required=req,
        tags=list(ev.tags), allowed_numbers=allowed,
    )


def template_line(facts: Facts) -> str:
    """Deterministic Light-AI scaffold — also the no-network fallback line."""
    b, bow = facts.batter or "The batter", facts.bowler or "the bowler"
    if facts.wicket_kind:
        return f"WICKET! {b} departs, {facts.wicket_kind} off {bow}. {facts.team_score} for {facts.wickets}."
    if facts.runs == 6:
        shot = f" with a {facts.shot}" if facts.shot else ""
        return f"SIX! {b} launches {bow}{shot} — {facts.team_score} for {facts.wickets}."
    if facts.runs == 4:
        shot = f" with a {facts.shot}" if facts.shot else ""
        return f"FOUR! {b} finds the boundary{shot} off {bow} — {facts.team_score} for {facts.wickets}."
    if facts.runs == 0 and facts.extras == 0:
        return f"Dot ball. {bow} keeps {b} quiet."
    plural = "run" if facts.runs == 1 else "runs"
    return f"{b} takes {facts.runs} {plural} off {bow}. {facts.team_score} for {facts.wickets}."


def window_summary(window) -> str:
    """One-liner recap of recent events for context + dedup (most recent last)."""
    parts = []
    for ev in window[-4:]:
        f = extract_facts(ev)
        if f.wicket_kind:
            parts.append("wicket")
        elif f.runs in (4, 6):
            parts.append(f"{f.runs}")
        else:
            parts.append(f"{f.runs}")
    return " ".join(parts)


def build_prompt(req: beat_pb2.GenerationRequest) -> tuple[str, Facts]:
    """Build the LLM prompt and return it with the grounded facts."""
    persona = personas.get(req.persona_id)
    facts = extract_facts(req.event)
    energy = max(0.0, min(1.0, req.energy + persona.energy_bias))
    energy_word = "very high" if energy > 0.75 else "high" if energy > 0.5 else "measured"

    recent = window_summary(list(req.window))
    fact_lines = [
        f"- batter: {facts.batter}",
        f"- bowler: {facts.bowler}",
        f"- outcome: {'wicket (' + facts.wicket_kind + ')' if facts.wicket_kind else str(facts.runs) + ' run(s)'}",
        f"- shot: {facts.shot or 'n/a'}",
        f"- score: {facts.team_score}/{facts.wickets} after over {facts.over}",
    ]
    if facts.runs_required is not None:
        fact_lines.append(f"- runs required: {facts.runs_required}")

    prompt = (
        f"You are {persona.tone}. Call this single cricket moment in "
        f"{req.language}, with {energy_word} energy, in ONE short sentence.\n"
        f"State ONLY these facts — invent nothing, especially no numbers:\n"
        + "\n".join(fact_lines)
        + (f"\nRecent balls: {recent}.\n" if recent else "\n")
        + "Do not repeat phrasing from recent balls. Output only the line."
    )
    return prompt, facts

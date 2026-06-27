"""Prompt & persona builder (design doc §8.7).

Assembles the LLM prompt from the triggering event, the recent window, the
persona, the target language, and the energy level. Crucially it also extracts
the set of *grounded facts* (and the numbers within them) so the style/safety
filter can reject anything the model invents (design §13 — no hallucinated
stats).

The reasoning core is domain-agnostic: `extract_facts` / `template_line`
dispatch on `event.domain`, so a new sport is a new fact builder, not a new
pipeline.
"""
from __future__ import annotations

from dataclasses import dataclass, field

from commentary.v1 import beat_pb2, event_pb2

from . import personas


@dataclass
class Facts:
    """The grounded facts a beat is allowed to state, plus the deterministic
    scaffold line and the bullet facts handed to the LLM. Cricket-specific
    fields are populated only for cricket events."""
    domain: str = "cricket"
    allowed_numbers: set[int] = field(default_factory=set)
    template: str = ""          # deterministic, grounded fallback line
    prompt_lines: list[str] = field(default_factory=list)
    tags: list[str] = field(default_factory=list)

    # cricket-specific (kept for convenience/tests)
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


def _num(struct, key: str, default: float = 0.0) -> float:
    f = struct.fields.get(key)
    return f.number_value if f is not None else default


def _str(struct, key: str) -> str:
    f = struct.fields.get(key)
    return f.string_value if f is not None else ""


def _actor(ev: event_pb2.Event, role: str) -> str:
    for a in ev.actors:
        if a.role == role:
            return a.display_name or a.id
    return ""


# --------------------------------------------------------------------------
# Dispatch
# --------------------------------------------------------------------------

def extract_facts(ev: event_pb2.Event) -> Facts:
    if ev.domain == "football":
        return _football_facts(ev)
    return _cricket_facts(ev)


def template_line(facts: Facts) -> str:
    """Deterministic scaffold — also the no-network fallback line."""
    return facts.template


def classify_tone(ev: event_pb2.Event) -> str:
    """Emotional tone for the delivery, from the event — drives TTS prosody
    (excited for boundaries/goals, dramatic for wickets/red cards, disappointed
    for misses, tense under pressure). Returns one of: excited, dramatic, tense,
    disappointed, neutral."""
    tags = set(ev.tags)
    if ev.domain == "football":
        t = ev.type
        if t in ("goal", "penalty_goal"):
            return "excited"
        if t == "red_card":
            return "dramatic"
        if t == "save":
            return "tense"
        if t in ("shot", "miss"):
            return "disappointed"  # off target — "ohh, so close"
        if t == "yellow_card":
            return "tense"
        return "neutral"
    # cricket
    if "wicket" in tags:
        return "dramatic"
    if "six" in tags or "four" in tags or "boundary" in tags:
        return "excited"
    if "dot" in tags:
        # a dot ball is tense when runs are needed, otherwise unremarkable
        return "tense" if "runs_required" in ev.state_delta.fields else "neutral"
    return "neutral"


def filler_line(ev: event_pb2.Event) -> str:
    """A deterministic 'color' line for a lull, drawn from the match situation
    (not a specific moment)."""
    if ev.domain == "football":
        ht, at = _str(ev.payload, "home_team"), _str(ev.payload, "away_team")
        h, a = int(_num(ev.state_delta, "home_score")), int(_num(ev.state_delta, "away_score"))
        m = int(_num(ev.state_delta, "minute"))
        score = f"{ht} {h}, {at} {a}" if ht else f"{h}-{a}"
        return f"A lull in play — it's {score} as we move through the {m}th minute."
    score = int(_num(ev.state_delta, "team_score"))
    wkts = int(_num(ev.state_delta, "wickets"))
    if "runs_required" in ev.state_delta.fields:
        req = int(_num(ev.state_delta, "runs_required"))
        return f"A breather in the chase — {score} for {wkts}, still {req} runs needed."
    return f"A quiet passage of play — the score ticks along at {score} for {wkts}."


def build_prompt(req: beat_pb2.GenerationRequest, enrichment=None, tier=None, target_words=0) -> tuple[str, Facts]:
    """Build the LLM prompt and return it with the grounded facts. `enrichment`
    is an optional list of retrieved Facts (knowledge.Fact) the beat may cite;
    their numbers are added to the allowed set so the filter still guards them.
    `tier` shapes how much the prompt asks for (the intelligence tier, P2-2).
    `target_words` (>0) requests a longer, multi-sentence call of about that many
    words instead of a single short sentence."""
    persona = personas.get(req.persona_id)
    facts = extract_facts(req.event)
    energy = max(0.0, min(1.0, req.energy + persona.energy_bias))
    energy_word = "very high" if energy > 0.75 else "high" if energy > 0.5 else "measured"
    recent = _window_summary(list(req.window))

    # Filler: color commentary about the situation, not a specific moment.
    if req.filler:
        facts.template = filler_line(req.event)
        sport = "football" if facts.domain == "football" else "cricket"
        prompt = (
            f"You are {persona.tone}. There's a lull in the {sport} — give ONE "
            f"short line of color commentary in {req.language} about the match "
            f"situation (the score / state below), NOT a specific moment. "
            f"Invent no numbers.\n" + "\n".join(facts.prompt_lines)
            + "\nOutput only the line."
        )
        return prompt, facts

    context_block = ""
    if enrichment:
        for ef in enrichment:
            for n in ef.numbers:
                facts.allowed_numbers.add(int(n))
        verb = "Weave in ONE of these verified facts if it fits naturally"
        if tier == beat_pb2.INTELLIGENCE_TIER_ANALYTICAL_HISTORICAL:
            verb = "Add insight by weaving in ONE of these verified facts"
        context_block = f"\n{verb}:\n" + "\n".join(f"- {ef.text}" for ef in enrichment)

    # Tier shapes the ask: a full-LLM beat may reference the match arc.
    arc = ""
    length = "ONE short sentence"
    if tier == beat_pb2.INTELLIGENCE_TIER_FULL_LLM:
        arc = " Reference the momentum and how this moment fits the match."
        length = "one or two vivid sentences"
    # A target word count requests richer, broadcast-style commentary — paint the
    # scene and the stakes, not just the bare fact.
    if target_words and target_words > 0:
        arc = (" Paint the scene and the stakes like a live broadcaster — the shot,"
               " the bowler's reaction, the state of the contest.")
        length = f"about {target_words} words across 2 to 4 vivid sentences"

    sport = "football" if facts.domain == "football" else "cricket"
    prompt = (
        f"You are {persona.tone}. Call this single {sport} moment in "
        f"{req.language}, with {energy_word} energy, in {length}.{arc}\n"
        f"State ONLY these facts — invent nothing, especially no numbers:\n"
        + "\n".join(facts.prompt_lines)
        + context_block
        + (f"\nRecent: {recent}.\n" if recent else "\n")
        + "Do not repeat phrasing from recent moments. Output only the line."
    )
    return prompt, facts


def _window_summary(window) -> str:
    parts = []
    for ev in window[-4:]:
        f = extract_facts(ev)
        if f.domain == "football":
            parts.append(ev.type)
        elif f.wicket_kind:
            parts.append("wicket")
        else:
            parts.append(str(f.runs))
    return " ".join(parts)


# --------------------------------------------------------------------------
# Cricket
# --------------------------------------------------------------------------

def _cricket_facts(ev: event_pb2.Event) -> Facts:
    runs = int(_num(ev.payload, "runs_batter"))
    extras = int(_num(ev.payload, "runs_extras"))
    score = int(_num(ev.state_delta, "team_score"))
    wickets = int(_num(ev.state_delta, "wickets"))
    over_val = _num(ev.state_delta, "over")
    req = int(_num(ev.state_delta, "runs_required")) if "runs_required" in ev.state_delta.fields else None

    allowed = {runs, extras, score, wickets, int(over_val)}
    if req is not None:
        allowed.add(req)
    if "target" in ev.state_delta.fields:
        allowed.add(int(_num(ev.state_delta, "target")))
    allowed.discard(0)

    f = Facts(
        domain="cricket", allowed_numbers=allowed, tags=list(ev.tags),
        batter=_actor(ev, "batter"), bowler=_actor(ev, "bowler"),
        runs=runs, extras=extras, shot=_str(ev.payload, "shot"),
        wicket_kind=_str(ev.payload, "wicket_kind"),
        team_score=score, wickets=wickets, over=f"{over_val:.1f}", runs_required=req,
    )
    f.template = _cricket_template(f)
    f.prompt_lines = [
        f"- batter: {f.batter}",
        f"- bowler: {f.bowler}",
        f"- outcome: {'wicket (' + f.wicket_kind + ')' if f.wicket_kind else str(f.runs) + ' run(s)'}",
        f"- shot: {f.shot or 'n/a'}",
        f"- score: {f.team_score}/{f.wickets} after over {f.over}",
    ]
    if f.runs_required is not None:
        f.prompt_lines.append(f"- runs required: {f.runs_required}")
    return f


def _cricket_template(f: Facts) -> str:
    b, bow = f.batter or "The batter", f.bowler or "the bowler"
    if f.wicket_kind:
        return f"WICKET! {b} departs, {f.wicket_kind} off {bow}. {f.team_score} for {f.wickets}."
    if f.runs == 6:
        shot = f" with a {f.shot}" if f.shot else ""
        return f"SIX! {b} launches {bow}{shot} — {f.team_score} for {f.wickets}."
    if f.runs == 4:
        shot = f" with a {f.shot}" if f.shot else ""
        return f"FOUR! {b} finds the boundary{shot} off {bow} — {f.team_score} for {f.wickets}."
    if f.runs == 0 and f.extras == 0:
        return f"Dot ball. {bow} keeps {b} quiet."
    plural = "run" if f.runs == 1 else "runs"
    return f"{b} takes {f.runs} {plural} off {bow}. {f.team_score} for {f.wickets}."


# --------------------------------------------------------------------------
# Football
# --------------------------------------------------------------------------

def _football_facts(ev: event_pb2.Event) -> Facts:
    home = int(_num(ev.state_delta, "home_score"))
    away = int(_num(ev.state_delta, "away_score"))
    minute = int(_num(ev.state_delta, "minute"))
    player = _actor(ev, "scorer") or _actor(ev, "shooter") or _actor(ev, "booked") or _actor(ev, "player")
    assist = _actor(ev, "assist")
    team = _str(ev.payload, "team")
    home_team = _str(ev.payload, "home_team")
    away_team = _str(ev.payload, "away_team")

    allowed = {home, away, minute}
    allowed.discard(0)

    f = Facts(domain="football", allowed_numbers=allowed, tags=list(ev.tags))
    f.template = _football_template(ev.type, player, assist, team, home_team, away_team, home, away, minute)
    score = f"{home_team} {home}-{away} {away_team}" if home_team else f"{home}-{away}"
    lines = [
        f"- event: {ev.type}",
        f"- player: {player or 'n/a'}",
        f"- team: {team or 'n/a'}",
        f"- score: {score} at {minute}'",
    ]
    if assist:
        lines.append(f"- assist: {assist}")
    f.prompt_lines = lines
    return f


def _football_template(etype, player, assist, team, home_team, away_team, home, away, minute) -> str:
    p = player or "A player"
    score = f"{home_team} {home}, {away_team} {away}" if home_team else f"{home}-{away}"
    if etype in ("goal", "penalty_goal"):
        pen = "from the penalty spot " if etype == "penalty_goal" else ""
        a = f", set up by {assist}" if assist else ""
        return f"GOAL! {p} scores {pen}for {team}{a} — {score} in the {minute}'."
    if etype == "red_card":
        return f"RED CARD! {p} is sent off for {team} in the {minute}'."
    if etype == "yellow_card":
        return f"Yellow card shown to {p} ({team})."
    if etype == "save":
        return f"Big save to deny {p}!"
    if etype == "shot":
        return f"{p} has a go for {team} — off target."
    if etype in ("fulltime", "halftime"):
        return f"{'Full' if etype == 'fulltime' else 'Half'} time: {score}."
    return f"{etype.replace('_', ' ')} for {team} in the {minute}'."

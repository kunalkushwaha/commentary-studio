import commentary_studio  # noqa: F401
from commentary.v1 import beat_pb2, event_pb2
from google.protobuf.struct_pb2 import Struct

from commentary_studio import prompt
from commentary_studio.filter import Filter
from commentary_studio.service import GenerationService
from commentary_studio.tts.tone import ToneTTS


def _req(tier=beat_pb2.INTELLIGENCE_TIER_FULL_LLM):
    payload = Struct()
    payload.update({"runs_batter": 6, "shot": "pull"})
    delta = Struct()
    delta.update({"team_score": 182, "wickets": 5, "over": 19.4, "runs_required": 4})
    ev = event_pb2.Event(
        event_id="m1:2:19.4", stream_id="m1", domain="cricket", type="delivery",
        actors=[
            event_pb2.Actor(id="p_k", role="batter", display_name="V Kohli"),
            event_pb2.Actor(id="p_b", role="bowler", display_name="J Bumrah"),
        ],
        payload=payload, state_delta=delta, tags=["boundary", "six"],
    )
    return beat_pb2.GenerationRequest(
        request_id="b", stream_id="m1", event=ev, persona_id="excited-en-hype",
        language="en", energy=0.85, significance=0.85, tier=tier,
    )


def test_target_words_changes_the_ask():
    short, _ = prompt.build_prompt(_req(), target_words=0)
    long, _ = prompt.build_prompt(_req(), target_words=70)
    assert "ONE short sentence" in short
    assert "about 70 words" in long and "vivid sentences" in long


class WordyLLM:
    name = "wordy"

    def generate(self, prompt, opts):  # noqa: ARG002
        # ~60 words / ~370 chars, all grounded numbers (182, 5, 4).
        return ("Oh, that is enormous! Kohli rocks back and absolutely launches "
                "Bumrah, the pull shot sending the ball soaring high over deep "
                "midwicket and crashing into the stands for a colossal six. The "
                "crowd is on its feet, the noise deafening — 182 for 5 now, and "
                "with just 4 runs needed off the last few deliveries, this contest "
                "is roaring towards a breathless finish under the lights.")


def test_long_commentary_passes_with_raised_cap():
    # Default 240-char cap would reject this; the configurable cap admits it.
    svc = GenerationService(WordyLLM(), ToneTTS(), Filter(max_chars=600),
                            _NoStore(), target_words=60)
    beat = svc.render(_req())
    assert len(beat.text) > 240          # genuinely longer than the old limit
    assert "six" in beat.text.lower()    # the model's words, not the template fallback


def test_long_commentary_rejected_under_default_cap():
    # With the default cap it's too_long -> falls back to the grounded one-liner.
    svc = GenerationService(WordyLLM(), ToneTTS(), Filter(), _NoStore(), target_words=60)
    beat = svc.render(_req())
    assert beat.text.startswith("SIX!")  # template fallback (short)


class _NoStore:
    def put_audio(self, s, b, a):
        return "s3://t/x.wav"

import commentary_studio  # noqa: F401
from commentary.v1 import event_pb2
from google.protobuf.struct_pb2 import Struct

from commentary_studio.prompt import classify_tone
from commentary_studio.tts.macsay import SayTTS


def cricket(tags, chasing=False):
    delta = Struct()
    d = {"team_score": 150, "wickets": 4}
    if chasing:
        d["runs_required"] = 8
    delta.update(d)
    return event_pb2.Event(domain="cricket", type="delivery", state_delta=delta, tags=tags)


def football(etype):
    return event_pb2.Event(domain="football", type=etype, tags=[etype], state_delta=Struct())


def test_cricket_tones():
    assert classify_tone(cricket(["boundary", "four"])) == "excited"
    assert classify_tone(cricket(["boundary", "six"])) == "excited"
    assert classify_tone(cricket(["wicket"])) == "dramatic"
    assert classify_tone(cricket(["dot"], chasing=True)) == "tense"
    assert classify_tone(cricket(["dot"], chasing=False)) == "neutral"


def test_football_tones():
    assert classify_tone(football("goal")) == "excited"
    assert classify_tone(football("red_card")) == "dramatic"
    assert classify_tone(football("shot")) == "disappointed"
    assert classify_tone(football("save")) == "tense"


def test_say_prosody_differs_by_tone():
    tts = SayTTS()
    excited = tts.synthesize("What a shot!", "am_adam", 0.9, "excited")
    sad = tts.synthesize("What a shot!", "am_adam", 0.5, "disappointed")
    # Different prosody -> different audio bytes and (usually) duration.
    assert excited.data != sad.data
    assert excited.duration_ms > 0 and sad.duration_ms > 0


def test_say_unknown_tone_falls_back_to_neutral():
    # Should not raise; uses neutral prosody.
    a = SayTTS().synthesize("Steady single.", "af_heart", 0.3, "mystery")
    assert a.fmt == "wav" and a.duration_ms > 0

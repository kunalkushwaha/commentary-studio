import io
import wave

import commentary_studio  # noqa: F401
from commentary_studio.tts.qwen import Qwen3TTS


def _wav_bytes(seconds=1.0, sr=24000):
    out = io.BytesIO()
    with wave.open(out, "wb") as w:
        w.setnchannels(1)
        w.setsampwidth(2)
        w.setframerate(sr)
        w.writeframes(b"\x01\x00" * int(sr * seconds))
    return out.getvalue()


class FakeClient:
    def __init__(self):
        self.calls = []

    def __call__(self, model, text, voice, style):
        self.calls.append({"model": model, "text": text, "voice": voice, "style": style})
        return _wav_bytes(1.0), "wav", 24000, 0


def test_qwen_synthesizes_and_maps_voice_and_tone():
    fc = FakeClient()
    tts = Qwen3TTS("qwen3-tts-flash", client=fc)
    audio = tts.synthesize("GOAL!", "am_adam", 0.9, "excited")
    assert audio.fmt == "wav" and audio.duration_ms > 0
    call = fc.calls[0]
    assert call["voice"] == "Ethan"                  # persona voice mapped
    assert "excited" in call["style"]                # tone -> style hint


def test_qwen_unknown_voice_and_tone_defaults():
    fc = FakeClient()
    Qwen3TTS("m", client=fc).synthesize("hi", "unknown", 0.3, "mystery")
    assert fc.calls[0]["voice"] == "Cherry"
    assert "natural" in fc.calls[0]["style"]


def test_qwen_no_client_returns_silence_not_crash():
    a = Qwen3TTS("m", client=None).synthesize("hi", "x", 0.5, "neutral")
    assert a.fmt == "wav" and a.duration_ms > 0


def test_qwen_available_false_without_key(monkeypatch):
    monkeypatch.delenv("DASHSCOPE_API_KEY", raising=False)
    assert Qwen3TTS.available() is False

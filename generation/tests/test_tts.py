import io
import wave

import commentary_studio  # noqa: F401
from commentary_studio.tts import build_tts
from commentary_studio.tts.tone import ToneTTS


def _read_wav(data: bytes):
    with wave.open(io.BytesIO(data), "rb") as w:
        return w.getnchannels(), w.getsampwidth(), w.getframerate(), w.getnframes()


def test_tone_emits_valid_wav():
    audio = ToneTTS(sample_rate=24000).synthesize("FOUR! Kohli drives to the boundary.", "af_heart", 0.5)
    assert audio.fmt == "wav" and audio.duration_ms > 0
    ch, width, rate, frames = _read_wav(audio.data)
    assert ch == 1 and width == 2 and rate == 24000
    # Frame count should match the reported duration.
    assert abs(frames / rate * 1000 - audio.duration_ms) < 50


def test_tone_duration_scales_with_length():
    tts = ToneTTS()
    short = tts.synthesize("Dot ball.", "v", 0.2).duration_ms
    long = tts.synthesize("What a magnificent stroke, racing away to the cover boundary in style.", "v", 0.2).duration_ms
    assert long > short


def test_more_emotion_is_louder():
    tts = ToneTTS()
    calm = tts.synthesize("A quiet single.", "v", 0.0)
    hyped = tts.synthesize("A quiet single.", "v", 1.0)
    assert _peak(hyped.data) > _peak(calm.data)


def test_auto_factory_falls_back_to_tone(monkeypatch):
    monkeypatch.setattr("commentary_studio.tts.kokoro.KokoroTTS.available", staticmethod(lambda: False))
    monkeypatch.setattr("commentary_studio.tts.macsay.SayTTS.available", staticmethod(lambda: False))
    assert build_tts("auto").name == "tone"


def test_gpu_backends_not_auto_selected_and_unavailable_here():
    # CosyVoice2 / F5 require GPU models that aren't installed in this env.
    from commentary_studio.tts.cosyvoice2 import CosyVoice2TTS
    from commentary_studio.tts.f5 import F5TTS

    assert CosyVoice2TTS.available() is False
    assert F5TTS.available() is False
    # auto must never pick a GPU backend (picks kokoro/say/tone).
    assert build_tts("auto").name in ("tone", "kokoro", "say")


def _peak(wav_bytes: bytes) -> int:
    import struct
    with wave.open(io.BytesIO(wav_bytes), "rb") as w:
        frames = w.readframes(w.getnframes())
    samples = struct.unpack("<" + "h" * (len(frames) // 2), frames)
    return max(abs(s) for s in samples)

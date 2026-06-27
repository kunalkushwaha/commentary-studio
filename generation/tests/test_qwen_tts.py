import commentary_studio  # noqa: F401
from commentary_studio.tts.qwen import Qwen3TTS


class FakeModel:
    """Mocks Qwen3TTSModel.generate_custom_voice(text, language, speaker, instruct)."""

    def __init__(self, accept_instruct=True):
        self.calls = []
        self.accept_instruct = accept_instruct

    def generate_custom_voice(self, text, language, speaker, instruct=None):
        if instruct is not None and not self.accept_instruct:
            raise TypeError("instruct not supported")
        self.calls.append(
            {"text": text, "language": language, "speaker": speaker, "instruct": instruct}
        )
        return [0.0, 0.5, -0.5, 0.0] * 6000, 24000  # ~1s of float samples, sr


def test_qwen_passes_emotion_as_instruct_and_maps_speaker():
    m = FakeModel()
    audio = Qwen3TTS(model=m).synthesize("GOAL!", "am_adam", 0.9, "excited")
    assert audio.fmt == "wav" and audio.duration_ms > 0
    call = m.calls[0]
    assert call["speaker"] == "Ryan"                  # persona voice -> speaker
    assert "excitement" in call["instruct"].lower()   # tone -> instruct
    assert call["language"] == "English"


def test_qwen_unknown_voice_default_speaker():
    m = FakeModel()
    Qwen3TTS(model=m).synthesize("hi", "unknown", 0.5, "neutral")
    assert m.calls[0]["speaker"] == "Vivian"


def test_qwen_falls_back_when_instruct_unsupported():
    m = FakeModel(accept_instruct=False)
    audio = Qwen3TTS(model=m).synthesize("A single.", "am_adam", 0.4, "neutral")
    assert audio.duration_ms > 0
    assert m.calls[0]["instruct"] is None  # retried without instruct


def test_qwen_no_model_returns_silence():
    a = Qwen3TTS(model=None).synthesize("hi", "x", 0.5, "neutral")
    assert a.fmt == "wav" and a.duration_ms > 0


def test_qwen_default_model_is_06b():
    assert "0.6B" in Qwen3TTS.DEFAULT_MODEL

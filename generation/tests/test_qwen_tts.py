import commentary_studio  # noqa: F401
from commentary_studio.tts.qwen import Qwen3TTS


class VoiceDesignModel:
    """Mocks a checkpoint with the instruct (emotion) path."""

    def __init__(self):
        self.calls = []

    def generate_voice_design(self, text, instruct):
        self.calls.append({"text": text, "instruct": instruct})
        return [0.0, 0.5, -0.5, 0.0] * 6000, 24000  # ~1s of float samples, sr


class CustomVoiceModel:
    """Mocks a checkpoint with only the preset-speaker path."""

    def __init__(self):
        self.calls = []

    def generate_custom_voice(self, text, language, speaker):
        self.calls.append({"text": text, "language": language, "speaker": speaker})
        return [0.1, -0.1] * 12000, 24000


def test_qwen_uses_instruct_for_emotion_when_available():
    m = VoiceDesignModel()
    audio = Qwen3TTS(model=m).synthesize("GOAL!", "am_adam", 0.9, "excited")
    assert audio.fmt == "wav" and audio.duration_ms > 0
    assert "excitement" in m.calls[0]["instruct"].lower()  # tone -> instruct


def test_qwen_falls_back_to_speaker_path():
    m = CustomVoiceModel()
    Qwen3TTS(model=m).synthesize("A single.", "am_adam", 0.4, "neutral")
    assert m.calls[0]["speaker"] == "Ryan"  # persona voice -> Qwen speaker


def test_qwen_unknown_voice_default_speaker():
    m = CustomVoiceModel()
    Qwen3TTS(model=m).synthesize("hi", "unknown", 0.5, "neutral")
    assert m.calls[0]["speaker"] == "Vivian"


def test_qwen_no_model_returns_silence():
    a = Qwen3TTS(model=None).synthesize("hi", "x", 0.5, "neutral")
    assert a.fmt == "wav" and a.duration_ms > 0


def test_qwen_available_false_without_package():
    # qwen_tts is not installed in this env.
    assert Qwen3TTS.available() is False

import commentary_studio  # noqa: F401
from commentary_studio.llm import GenerateOptions
from commentary_studio.llm.gemini import GeminiLLM


class FakeModels:
    def __init__(self, text=None, error=None):
        self._text = text
        self._error = error
        self.calls = []

    def generate_content(self, **kwargs):
        self.calls.append(kwargs)
        if self._error:
            raise self._error

        class _R:
            text = self._text

        return _R()


class FakeClient:
    def __init__(self, text=None, error=None):
        self.models = FakeModels(text, error)


def test_gemini_returns_text():
    llm = GeminiLLM("gemini-2.0-flash", client=FakeClient(text="GOAL! Saka scores."))
    assert llm.generate("p", GenerateOptions(fallback="fb")) == "GOAL! Saka scores."


def test_gemini_passes_model_and_prompt():
    c = FakeClient(text="ok")
    GeminiLLM("m", client=c).generate("the prompt", GenerateOptions())
    assert c.models.calls[0]["model"] == "m"
    assert c.models.calls[0]["contents"] == "the prompt"


def test_gemini_falls_back_on_error():
    llm = GeminiLLM("m", client=FakeClient(error=RuntimeError("quota")))
    assert llm.generate("p", GenerateOptions(fallback="grounded")) == "grounded"


def test_gemini_falls_back_without_client():
    assert GeminiLLM("m", client=None).generate("p", GenerateOptions(fallback="grounded")) == "grounded"

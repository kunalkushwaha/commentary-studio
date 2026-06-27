import commentary_studio  # noqa: F401
from commentary_studio.llm import GenerateOptions
from commentary_studio.llm.claude_api import ClaudeAPILLM, _extract_text


class _Block:
    def __init__(self, text):
        self.text = text


class _Msg:
    def __init__(self, *texts):
        self.content = [_Block(t) for t in texts]


class FakeClient:
    def __init__(self, msg=None, error=None):
        self._msg = msg
        self._error = error
        self.calls = []

    class _Messages:
        def __init__(self, outer):
            self._outer = outer

        def create(self, **kwargs):
            self._outer.calls.append(kwargs)
            if self._outer._error:
                raise self._outer._error
            return self._outer._msg

    @property
    def messages(self):
        return FakeClient._Messages(self)


def test_extract_text_joins_blocks():
    assert _extract_text(_Msg("GOAL!", "What a finish.")) == "GOAL! What a finish."


def test_generate_returns_api_text():
    llm = ClaudeAPILLM("claude-haiku-4-5-20251001", client=FakeClient(msg=_Msg("FOUR! Kohli drives.")))
    out = llm.generate("prompt", GenerateOptions(fallback="fallback line"))
    assert out == "FOUR! Kohli drives."


def test_generate_passes_model_and_prompt():
    fc = FakeClient(msg=_Msg("ok"))
    ClaudeAPILLM("my-model", client=fc).generate("the prompt", GenerateOptions(max_tokens=99))
    assert fc.calls[0]["model"] == "my-model"
    assert fc.calls[0]["max_tokens"] == 99
    assert fc.calls[0]["messages"][0]["content"] == "the prompt"


def test_generate_falls_back_on_error():
    llm = ClaudeAPILLM("m", client=FakeClient(error=RuntimeError("429")))
    assert llm.generate("p", GenerateOptions(fallback="grounded line")) == "grounded line"


def test_generate_falls_back_without_client():
    llm = ClaudeAPILLM("m", client=None)
    assert llm.generate("p", GenerateOptions(fallback="grounded line")) == "grounded line"

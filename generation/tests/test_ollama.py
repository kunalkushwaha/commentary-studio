import commentary_studio  # noqa: F401
from commentary_studio.llm import GenerateOptions
from commentary_studio.llm.ollama import OllamaLLM


def test_ollama_returns_generated_text():
    captured = {}

    def fake_post(url, body):
        captured["url"] = url
        captured["body"] = body
        return {"response": "FOUR! Kohli threads the cover gap."}

    llm = OllamaLLM("llama3.2:3b", post=fake_post)
    out = llm.generate("call this four", GenerateOptions(max_tokens=80, fallback="fb"))
    assert out == "FOUR! Kohli threads the cover gap."
    assert captured["url"].endswith("/api/generate")
    assert captured["body"]["model"] == "llama3.2:3b"
    assert captured["body"]["stream"] is False
    assert captured["body"]["options"]["num_predict"] == 80


def test_ollama_falls_back_on_error():
    def boom(url, body):
        raise RuntimeError("connection refused")

    llm = OllamaLLM("m", post=boom)
    assert llm.generate("p", GenerateOptions(fallback="grounded")) == "grounded"


def test_ollama_empty_response_falls_back():
    llm = OllamaLLM("m", post=lambda u, b: {"response": "  "})
    assert llm.generate("p", GenerateOptions(fallback="grounded")) == "grounded"


def test_claude_cli_timeout_is_configurable():
    from commentary_studio.llm.claude_cli import ClaudeCLILLM
    assert ClaudeCLILLM("claude", "", timeout=120.0).timeout == 120.0
    assert ClaudeCLILLM("claude").timeout == 90.0  # sensible default for longer beats

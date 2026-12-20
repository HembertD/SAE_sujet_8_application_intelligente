"""Tests unitaires multi-fournisseurs LLM (Ollama, OpenAI/ChatGPT, Anthropic/Claude).

Tous les appels réseau sont simulés via monkeypatch sur `urllib.request.urlopen`
ou via `MOCK_AI=true` : aucun appel réseau réel n'est effectué.
"""
from __future__ import annotations

import io
import json
import sys
import urllib.error
from dataclasses import dataclass
from pathlib import Path
from typing import Any

import pytest

sys.path.insert(0, str(Path(__file__).parent.parent / "src"))

from git_commit_release_notes_generator import config
from git_commit_release_notes_generator.models import ConflictSection, DiffFile
from git_commit_release_notes_generator.ollama_client import (
    AnthropicProvider,
    OllamaProvider,
    OpenAIProvider,
    conflict_resolver,
    get_provider,
    llm,
    release_notes,
    vision,
)
from git_commit_release_notes_generator.ollama_client.exceptions import OllamaCallError


class _FakeHTTPResponse:
    def __init__(self, payload: dict[str, Any] | str) -> None:
        raw = json.dumps(payload, ensure_ascii=False) if isinstance(payload, dict) else payload
        self._body = raw.encode("utf-8")

    def read(self) -> bytes:
        return self._body

    def __enter__(self) -> _FakeHTTPResponse:
        return self

    def __exit__(self, *exc: object) -> bool:
        return False


class _FakeSSEResponse:
    def __init__(self, lines: list[str]) -> None:
        self._lines = [(line + "\n").encode("utf-8") for line in lines]
        self._idx = 0

    def readline(self) -> bytes:
        if self._idx >= len(self._lines):
            return b""
        line = self._lines[self._idx]
        self._idx += 1
        return line

    def __enter__(self) -> _FakeSSEResponse:
        return self

    def __exit__(self, *exc: object) -> bool:
        return False


def _http_error(url: str, code: int, reason: str, body: dict[str, Any] | str) -> urllib.error.HTTPError:
    raw = json.dumps(body, ensure_ascii=False) if isinstance(body, dict) else body
    return urllib.error.HTTPError(
        url,
        code,
        reason,
        None,  # type: ignore[arg-type]
        io.BytesIO(raw.encode("utf-8")),
    )


@dataclass
class _FakeCommit:
    sha: str
    message: str


SAMPLE_DIFF = [
    DiffFile(
        path="src/auth.py",
        status="M",
        added=12,
        removed=3,
        is_binary=False,
        patch="+ def verify_token(token: str) -> bool:\n+     return bool(token)",
    )
]

SAMPLE_CONFLICT = ConflictSection(
    file_path="src/auth.py",
    section_index=0,
    start_line=10,
    end_line=16,
    ours="def login(user):\n    return auth(user, timeout=30)\n",
    theirs="def login(user, token=None):\n    return auth(user, token=token)\n",
)


# ---------------------------------------------------------------------------
# Sélection du fournisseur & rétrocompatibilité
# ---------------------------------------------------------------------------


def test_default_provider_is_ollama(monkeypatch):
    monkeypatch.setattr(config, "LLM_PROVIDER", "")
    provider = get_provider()
    assert isinstance(provider, OllamaProvider)
    assert provider.name == "ollama"


def test_get_provider_selects_openai_and_anthropic(monkeypatch):
    monkeypatch.setattr(config, "LLM_PROVIDER", "openai")
    assert isinstance(get_provider(), OpenAIProvider)

    monkeypatch.setattr(config, "LLM_PROVIDER", "anthropic")
    assert isinstance(get_provider(), AnthropicProvider)


def test_unknown_provider_raises_and_ping_returns_unreachable(monkeypatch):
    monkeypatch.setattr(config, "LLM_PROVIDER", "fournisseur_inconnu")
    with pytest.raises(OllamaCallError, match="Fournisseur LLM inconnu"):
        get_provider()

    ping = llm.check_ollama_reachable()
    assert ping.reachable is False
    assert "Fournisseur LLM inconnu" in (ping.error or "")


# ---------------------------------------------------------------------------
# OpenAI (ChatGPT)
# ---------------------------------------------------------------------------


def test_openai_commit_release_notes_and_conflict_resolution(monkeypatch):
    monkeypatch.setattr(config, "MOCK_AI", False)
    monkeypatch.setattr(config, "LLM_PROVIDER", "openai")
    monkeypatch.setattr(config, "OPENAI_API_KEY", "sk-test-openai-secret-9999")
    monkeypatch.setattr(config, "OPENAI_MODEL", "gpt-4o-mini")
    monkeypatch.setattr(config, "OPENAI_BASE_URL", "https://api.openai.com/v1")

    captured: list[dict[str, Any]] = []

    def _fake_urlopen(request, timeout=0):
        body = json.loads(request.data.decode("utf-8"))
        captured.append({
            "url": request.full_url,
            "headers": dict(request.header_items()),
            "body": body,
        })
        props = body["response_format"]["json_schema"]["schema"]["properties"]
        if "subject" in props:
            content = {"type": "feat", "scope": "auth", "subject": "ajoute la vérification de jeton", "body": None}
        elif "markdown" in props:
            content = {"markdown": "# Release v1.2.0\n\n- Ajout de la vérification de jeton"}
        else:
            content = {
                "resolved_code": "def login(user, token=None):\n    return auth(user, token=token, timeout=30)\n",
                "explanation": "Combine token et timeout.",
            }
        return _FakeHTTPResponse({
            "model": "gpt-4o-mini",
            "choices": [{"message": {"role": "assistant", "content": json.dumps(content)}, "finish_reason": "stop"}],
            "usage": {"prompt_tokens": 120, "completion_tokens": 45},
        })

    monkeypatch.setattr(llm.urllib.request, "urlopen", _fake_urlopen)

    commit = llm.generate_commit_message(SAMPLE_DIFF, feedback="sois concis")
    assert commit.type == "feat"
    assert commit.scope == "auth"
    assert commit.metrics is not None
    assert commit.metrics.prompt_tokens == 120
    assert commit.metrics.completion_tokens == 45

    rn = release_notes.generate_release_notes([_FakeCommit("abc1234", "feat: auth")], "v1.1.0", "v1.2.0")
    assert "Release v1.2.0" in rn

    res = conflict_resolver.suggest_conflict_resolution(SAMPLE_CONFLICT)
    assert "timeout=30" in res.resolved_code
    assert "Combine" in res.explanation

    assert len(captured) == 3
    first = captured[0]
    assert first["url"] == "https://api.openai.com/v1/chat/completions"
    assert first["headers"]["Authorization"] == "Bearer sk-test-openai-secret-9999"
    assert first["body"]["response_format"]["type"] == "json_schema"
    assert first["body"]["response_format"]["json_schema"]["strict"] is True
    assert set(first["body"]["response_format"]["json_schema"]["schema"]["required"]) == {
        "type", "scope", "subject", "body"
    }


def test_openai_vision_and_streaming(monkeypatch):
    monkeypatch.setattr(config, "MOCK_AI", False)
    monkeypatch.setattr(config, "LLM_PROVIDER", "openai")
    monkeypatch.setattr(config, "OPENAI_API_KEY", "sk-test-openai-secret-9999")
    monkeypatch.setattr(config, "OPENAI_MODEL", "gpt-4o-mini")

    captured_body: dict[str, Any] = {}

    def _fake_urlopen(request, timeout=0):
        captured_body.update(json.loads(request.data.decode("utf-8")))
        if captured_body.get("stream"):
            return _FakeSSEResponse([
                'data: {"model": "gpt-4o-mini", "choices": [{"delta": {"content": "{\\"description\\": "}, "finish_reason": null}]}',
                'data: {"model": "gpt-4o-mini", "choices": [{"delta": {"content": "\\"Logo bleu\\"}"}, "finish_reason": "stop"}], "usage": {"prompt_tokens": 200, "completion_tokens": 12}}',
                "data: [DONE]",
            ])
        return _FakeHTTPResponse({
            "model": "gpt-4o-mini",
            "choices": [{"message": {"role": "assistant", "content": '{"description": "Logo bleu"}'}, "finish_reason": "stop"}],
            "usage": {"prompt_tokens": 200, "completion_tokens": 12},
        })

    monkeypatch.setattr(llm.urllib.request, "urlopen", _fake_urlopen)

    events: list[dict[str, Any]] = []
    with llm.track_generation(on_progress=events.append, stream=True) as tracker:
        desc = vision.describe_image_change("logo.png", "A", b"\x89PNG\r\n\x1a\nfake")
    assert desc == "Logo bleu"
    assert tracker.committed_prompt_tokens == 200
    assert tracker.committed_completion_tokens == 12
    assert any(e["phase"] == "generating" for e in events)
    user_content = captured_body["messages"][1]["content"]
    assert isinstance(user_content, list)
    assert any(part.get("type") == "image_url" for part in user_content)


def test_openai_models_ping_and_errors_never_leak_api_key(monkeypatch, caplog, capsys):
    secret = "sk-proj-SUPER-SECRET-KEY-DO-NOT-LEAK"
    monkeypatch.setattr(config, "MOCK_AI", False)
    monkeypatch.setattr(config, "LLM_PROVIDER", "openai")
    monkeypatch.setattr(config, "OPENAI_MODEL", "gpt-4o-mini")

    # 1. Clé manquante
    monkeypatch.setattr(config, "OPENAI_API_KEY", "")
    monkeypatch.setattr(config, "LLM_API_KEY", "")
    ping_missing = llm.check_ollama_reachable(fetch_models=True)
    assert ping_missing.reachable is False
    assert "manquante" in (ping_missing.error or "") and "OpenAI" in (ping_missing.error or "")

    # 2. Clé présente + liste des modèles + validation réussie et échouée
    monkeypatch.setattr(config, "OPENAI_API_KEY", secret)
    monkeypatch.setattr(
        llm.urllib.request,
        "urlopen",
        lambda *a, **k: _FakeHTTPResponse({"data": [{"id": "gpt-4o-mini"}, {"id": "gpt-4o"}, {"id": "whisper-1"}]}),
    )
    models = llm.list_ollama_models()
    assert models == ["gpt-4o", "gpt-4o-mini"]  # filtrage chat + tri

    ping_ok = llm.check_ollama_reachable(validate_model=True)
    assert ping_ok.reachable is True
    assert ping_ok.provider == "openai"

    monkeypatch.setattr(config, "OPENAI_MODEL", "gpt-inexistant")
    ping_missing_model = llm.check_ollama_reachable(validate_model=True)
    assert ping_missing_model.reachable is False
    assert "gpt-inexistant" in (ping_missing_model.error or "")

    # 3. Erreurs HTTP 401 / 404 / 429 / Timeout : jamais de fuite de clé
    monkeypatch.setattr(config, "OPENAI_MODEL", "gpt-4o-mini")
    for code, expected_fragment in [
        (401, "invalide ou expirée"),
        (403, "Accès refusé"),
        (404, "inconnu ou inaccessible"),
        (429, "Quota"),
    ]:
        def _raise_http(*a, _code=code, **k):
            raise _http_error("https://api.openai.com/v1/chat/completions", _code, "Err", {"error": {"message": "detail"}})

        monkeypatch.setattr(llm.urllib.request, "urlopen", _raise_http)
        with pytest.raises(OllamaCallError) as excinfo:
            llm.call_chat_json([{"role": "user", "content": "hi"}], {"type": "object"})
        assert expected_fragment in str(excinfo.value)
        assert secret not in str(excinfo.value)

    def _raise_timeout(*a, **k):
        raise TimeoutError("read timed out")

    monkeypatch.setattr(llm.urllib.request, "urlopen", _raise_timeout)
    with pytest.raises(OllamaCallError, match="Délai d'attente dépassé"):
        llm.call_chat_json([{"role": "user", "content": "hi"}], {"type": "object"})

    captured_std = capsys.readouterr()
    assert secret not in captured_std.out
    assert secret not in captured_std.err
    assert secret not in caplog.text


# ---------------------------------------------------------------------------
# Anthropic (Claude)
# ---------------------------------------------------------------------------


def test_anthropic_commit_release_notes_and_conflict_resolution(monkeypatch):
    monkeypatch.setattr(config, "MOCK_AI", False)
    monkeypatch.setattr(config, "LLM_PROVIDER", "anthropic")
    monkeypatch.setattr(config, "ANTHROPIC_API_KEY", "sk-ant-test-secret-123456")
    monkeypatch.setattr(config, "ANTHROPIC_MODEL", "claude-sonnet-4-20250514")
    monkeypatch.setattr(config, "ANTHROPIC_BASE_URL", "https://api.anthropic.com")

    captured: list[dict[str, Any]] = []

    def _fake_urlopen(request, timeout=0):
        body = json.loads(request.data.decode("utf-8"))
        captured.append({
            "url": request.full_url,
            "headers": dict(request.header_items()),
            "body": body,
        })
        props = body["tools"][0]["input_schema"]["properties"]
        if "subject" in props:
            tool_input = {"type": "feat", "scope": "auth", "subject": "ajoute la vérification de jeton", "body": None}
        elif "markdown" in props:
            tool_input = {"markdown": "# Release v2.0.0\n\n- Support Claude"}
        else:
            tool_input = {
                "resolved_code": "def login(user, token=None):\n    return auth(user, token=token, timeout=30)\n",
                "explanation": "Fusion propre des deux branches.",
            }
        return _FakeHTTPResponse({
            "model": "claude-sonnet-4-20250514",
            "stop_reason": "tool_use",
            "content": [{"type": "tool_use", "id": "toolu_1", "name": "structured_output", "input": tool_input}],
            "usage": {"input_tokens": 180, "output_tokens": 60},
        })

    monkeypatch.setattr(llm.urllib.request, "urlopen", _fake_urlopen)

    commit = llm.generate_commit_message(SAMPLE_DIFF, feedback="insiste sur la sécurité")
    assert commit.type == "feat"
    assert commit.scope == "auth"
    assert commit.metrics is not None
    assert commit.metrics.prompt_tokens == 180
    assert commit.metrics.completion_tokens == 60

    rn = release_notes.generate_release_notes([_FakeCommit("def5678", "feat: claude")], "v1.0.0", "v2.0.0")
    assert "Support Claude" in rn

    res = conflict_resolver.suggest_conflict_resolution(SAMPLE_CONFLICT)
    assert "timeout=30" in res.resolved_code
    assert "Fusion propre" in res.explanation

    first = captured[0]
    assert first["url"] == "https://api.anthropic.com/v1/messages"
    assert first["headers"]["X-api-key"] == "sk-ant-test-secret-123456"
    assert first["headers"]["Anthropic-version"] == "2023-06-01"
    assert "system" in first["body"]
    # Les deux messages user consécutifs (diff + feedback) doivent être fusionnés
    assert len(first["body"]["messages"]) == 1
    assert first["body"]["messages"][0]["role"] == "user"
    assert first["body"]["tool_choice"] == {"type": "tool", "name": "structured_output"}


def test_anthropic_vision_streaming_and_retry_on_malformed_text(monkeypatch):
    monkeypatch.setattr(config, "MOCK_AI", False)
    monkeypatch.setattr(config, "LLM_PROVIDER", "anthropic")
    monkeypatch.setattr(config, "ANTHROPIC_API_KEY", "sk-ant-test-secret-123456")
    monkeypatch.setattr(config, "ANTHROPIC_MODEL", "claude-sonnet-4-20250514")

    captured_body: dict[str, Any] = {}

    def _fake_urlopen(request, timeout=0):
        captured_body.update(json.loads(request.data.decode("utf-8")))
        return _FakeSSEResponse([
            'data: {"type": "message_start", "message": {"model": "claude-sonnet-4-20250514", "usage": {"input_tokens": 250}}}',
            'data: {"type": "content_block_delta", "delta": {"type": "input_json_delta", "partial_json": "{\\"description\\": \\"Icône verte\\"}"}}',
            'data: {"type": "message_delta", "delta": {"stop_reason": "tool_use"}, "usage": {"output_tokens": 18}}',
            'data: {"type": "message_stop"}',
        ])

    monkeypatch.setattr(llm.urllib.request, "urlopen", _fake_urlopen)

    events: list[dict[str, Any]] = []
    with llm.track_generation(on_progress=events.append, stream=True) as tracker:
        desc = vision.describe_image_change("icon.png", "A", b"\x89PNG\r\n\x1a\nfake")
    assert desc == "Icône verte"
    assert tracker.committed_prompt_tokens == 250
    assert tracker.committed_completion_tokens == 18
    user_blocks = captured_body["messages"][0]["content"]
    assert isinstance(user_blocks, list)
    assert any(b.get("type") == "image" for b in user_blocks)

    # Test retry lorsque Anthropic renvoie un bloc texte non-JSON au 1er essai puis valide au 2ème
    responses = [
        _FakeHTTPResponse({
            "model": "claude-sonnet-4-20250514",
            "stop_reason": "end_turn",
            "content": [{"type": "text", "text": "pas du json"}],
            "usage": {"input_tokens": 10, "output_tokens": 5},
        }),
        _FakeHTTPResponse({
            "model": "claude-sonnet-4-20250514",
            "stop_reason": "tool_use",
            "content": [{"type": "tool_use", "name": "structured_output", "input": {"type": "fix", "scope": None, "subject": "corrige le parser", "body": None}}],
            "usage": {"input_tokens": 15, "output_tokens": 10},
        }),
    ]
    monkeypatch.setattr(llm.urllib.request, "urlopen", lambda *a, **k: responses.pop(0))
    commit = llm.generate_commit_message(SAMPLE_DIFF)
    assert commit.type == "fix"
    assert not responses


def test_anthropic_models_ping_and_errors_never_leak_api_key(monkeypatch, caplog, capsys):
    secret = "sk-ant-SUPER-SECRET-KEY-DO-NOT-LEAK"
    monkeypatch.setattr(config, "MOCK_AI", False)
    monkeypatch.setattr(config, "LLM_PROVIDER", "anthropic")
    monkeypatch.setattr(config, "ANTHROPIC_MODEL", "claude-sonnet-4-20250514")

    # 1. Clé manquante
    monkeypatch.setattr(config, "ANTHROPIC_API_KEY", "")
    ping_missing = llm.check_ollama_reachable(fetch_models=True)
    assert ping_missing.reachable is False
    assert "Clé API Anthropic manquante" in (ping_missing.error or "")

    # 2. Clé présente + liste des modèles + ping
    monkeypatch.setattr(config, "ANTHROPIC_API_KEY", secret)
    monkeypatch.setattr(
        llm.urllib.request,
        "urlopen",
        lambda *a, **k: _FakeHTTPResponse({"data": [{"id": "claude-sonnet-4-20250514"}, {"id": "claude-3-5-haiku-20241022"}]}),
    )
    models = llm.list_ollama_models()
    assert "claude-sonnet-4-20250514" in models
    ping_ok = llm.check_ollama_reachable(validate_model=True)
    assert ping_ok.reachable is True
    assert ping_ok.provider == "anthropic"

    # 3. Erreurs HTTP 401 / 404 / 429 / 529 : jamais de fuite de clé
    for code, expected_fragment in [
        (401, "Clé API Anthropic invalide"),
        (404, "inconnu ou inaccessible"),
        (429, "Quota Anthropic dépassé"),
        (529, "temporairement surchargés"),
    ]:
        def _raise_http(*a, _code=code, **k):
            raise _http_error("https://api.anthropic.com/v1/messages", _code, "Err", {"error": {"message": "detail"}})

        monkeypatch.setattr(llm.urllib.request, "urlopen", _raise_http)
        with pytest.raises(OllamaCallError) as excinfo:
            llm.call_chat_json([{"role": "user", "content": "hi"}], {"type": "object"})
        assert expected_fragment in str(excinfo.value)
        assert secret not in str(excinfo.value)

    captured_std = capsys.readouterr()
    assert secret not in captured_std.out
    assert secret not in captured_std.err
    assert secret not in caplog.text


# ---------------------------------------------------------------------------
# Mode MOCK_AI=true avec OpenAI et Anthropic
# ---------------------------------------------------------------------------


@pytest.mark.parametrize("provider_name", [
    "openai", "anthropic", "gemini", "groq", "openrouter",
    "xai", "deepseek", "mistral", "perplexity", "fireworks", "huggingface",
])
def test_mock_ai_works_for_cloud_providers_without_api_key(monkeypatch, provider_name):
    monkeypatch.setattr(config, "MOCK_AI", True)
    monkeypatch.setattr(config, "LLM_PROVIDER", provider_name)
    monkeypatch.setattr(config, "LLM_API_KEY", "")
    monkeypatch.setattr(config, "LLM_MODEL", "")
    monkeypatch.setattr(config, "LLM_BASE_URL", "")
    monkeypatch.setattr(config, "OPENAI_API_KEY", "")
    monkeypatch.setattr(config, "ANTHROPIC_API_KEY", "")

    ping = llm.check_ollama_reachable(fetch_models=True, validate_model=True)
    assert ping.reachable is True
    assert ping.provider == provider_name
    assert len(ping.installed_models) > 0

    with llm.track_generation(stream=True):
        commit = llm.generate_commit_message(SAMPLE_DIFF)
    assert commit.type == "feat"

    rn = release_notes.generate_release_notes([_FakeCommit("abc1234", "feat: test")], "v1.0.0", "v1.1.0")
    assert "Release Notes" in rn

    res = conflict_resolver.suggest_conflict_resolution(SAMPLE_CONFLICT)
    assert res.resolved_code.strip() != ""


@pytest.mark.parametrize("api_key,expected_provider", [
    ("sk-ant-api03-abcdef123456", "anthropic"),
    ("sk-or-v1-abcdef123456", "openrouter"),
    ("AIzaSyDummyKey1234567890", "gemini"),
    ("AQ.AbCdEfGhIjKlMnOpQrStUv", "gemini"),
    ("gsk_abcdef1234567890", "groq"),
    ("xai-abcdef1234567890", "xai"),
    ("pplx-abcdef1234567890", "perplexity"),
    ("fw_abcdef1234567890", "fireworks"),
    ("hf_abcdef1234567890", "huggingface"),
    ("sk-proj-abcdef1234567890", "openai"),
    ("sk-svcacct-abcdef1234567890", "openai"),
    ("sk-0123456789abcdef0123456789abcdef", "deepseek"),
    ("sk-legacyOpenAIKeyNotHex32CharsLong12345", "openai"),
    ("mistral-random-unprefixed-hash", ""),
    ("", ""),
])
def test_detect_provider_from_api_key(api_key, expected_provider):
    assert config.detect_provider_from_api_key(api_key) == expected_provider


def test_auto_detection_from_llm_api_key_routes_to_correct_endpoint(monkeypatch):
    """Coller uniquement LLM_API_KEY (LLM_PROVIDER='auto' ou vide) détecte et appelle le bon fournisseur."""
    monkeypatch.setattr(config, "MOCK_AI", False)
    monkeypatch.setattr(config, "LLM_PROVIDER", "")
    monkeypatch.setattr(config, "LLM_MODEL", "")
    monkeypatch.setattr(config, "LLM_BASE_URL", "")
    monkeypatch.setattr(config, "OPENAI_API_KEY", "")
    monkeypatch.setattr(config, "ANTHROPIC_API_KEY", "")

    # 1. Gemini (AIza...) -> endpoint OpenAI-compatible de Google + json_schema strict
    monkeypatch.setattr(config, "LLM_API_KEY", "AIzaSyTestGeminiKey123456789")
    captured_urls: list[str] = []
    captured_bodies: list[dict[str, Any]] = []

    def _fake_urlopen(request, timeout=0):
        captured_urls.append(request.full_url)
        body = json.loads(request.data.decode("utf-8"))
        captured_bodies.append(body)
        return _FakeHTTPResponse({
            "model": body["model"],
            "choices": [{
                "message": {
                    "role": "assistant",
                    "content": json.dumps({"type": "feat", "scope": "llm", "subject": "détecte la clé automatiquement", "body": None}),
                },
                "finish_reason": "stop",
            }],
            "usage": {"prompt_tokens": 50, "completion_tokens": 20},
        })

    monkeypatch.setattr(llm.urllib.request, "urlopen", _fake_urlopen)

    commit_gemini = llm.generate_commit_message(SAMPLE_DIFF)
    assert commit_gemini.type == "feat"
    assert captured_urls[-1] == "https://generativelanguage.googleapis.com/v1beta/openai/chat/completions"
    assert captured_bodies[-1]["model"] == "gemini-2.5-flash"
    assert captured_bodies[-1]["response_format"]["type"] == "json_schema"

    # 2. DeepSeek (sk- + 32 hex) -> endpoint DeepSeek + response_format json_object
    monkeypatch.setattr(config, "LLM_API_KEY", "sk-0123456789abcdef0123456789abcdef")
    commit_ds = llm.generate_commit_message(SAMPLE_DIFF)
    assert commit_ds.type == "feat"
    assert captured_urls[-1] == "https://api.deepseek.com/v1/chat/completions"
    assert captured_bodies[-1]["model"] == "deepseek-chat"
    assert captured_bodies[-1]["response_format"] == {"type": "json_object"}
    assert "schéma" in captured_bodies[-1]["messages"][0]["content"]

    # 3. Groq (gsk_...) -> endpoint Groq
    monkeypatch.setattr(config, "LLM_API_KEY", "gsk_testgroqkey123456")
    commit_groq = llm.generate_commit_message(SAMPLE_DIFF)
    assert commit_groq.type == "feat"
    assert captured_urls[-1] == "https://api.groq.com/openai/v1/chat/completions"
    assert captured_bodies[-1]["model"] == "llama-3.3-70b-versatile"


@pytest.mark.parametrize("raw,expected", [
    ("", "auto"),
    ("auto", "auto"),
    ("off", "off"),
    ("none", "off"),
    ("false", "off"),
    ("min", "low"),
    ("low", "low"),
    ("medium", "medium"),
    ("high", "high"),
    ("ultra", "max"),
    ("max", "max"),
])
def test_normalize_reasoning_effort(raw, expected):
    assert config.normalize_reasoning_effort(raw) == expected


def test_reasoning_effort_translated_per_provider(monkeypatch):
    """Vérifie que LLM_REASONING_EFFORT est traduit vers le paramètre natif de chaque API."""
    monkeypatch.setattr(config, "MOCK_AI", False)
    monkeypatch.setattr(config, "LLM_API_KEY", "")
    monkeypatch.setattr(config, "LLM_MODEL", "")
    monkeypatch.setattr(config, "LLM_BASE_URL", "")
    captured_bodies: list[dict[str, Any]] = []

    # 1. Ollama : think=False (off) et think="high" (high)
    monkeypatch.setattr(config, "LLM_PROVIDER", "ollama")

    def _fake_ollama(request, timeout=0):
        body = json.loads(request.data.decode("utf-8"))
        captured_bodies.append(body)
        return _FakeHTTPResponse({
            "message": {"role": "assistant", "content": json.dumps({"type": "fix", "scope": None, "subject": "ok", "body": None})},
            "done": True,
            "done_reason": "stop",
        })

    monkeypatch.setattr(llm.urllib.request, "urlopen", _fake_ollama)

    monkeypatch.setattr(config, "LLM_REASONING_EFFORT", "auto")
    llm.generate_commit_message(SAMPLE_DIFF)
    assert "think" not in captured_bodies[-1]

    monkeypatch.setattr(config, "LLM_REASONING_EFFORT", "off")
    llm.generate_commit_message(SAMPLE_DIFF)
    assert captured_bodies[-1]["think"] is False

    monkeypatch.setattr(config, "LLM_REASONING_EFFORT", "ultra")
    llm.generate_commit_message(SAMPLE_DIFF)
    assert captured_bodies[-1]["think"] == "max"

    # 2. OpenAI / compatible : reasoning_effort="none" (off) / "low" (min) / "high" (ultra)
    monkeypatch.setattr(config, "LLM_PROVIDER", "openai")
    monkeypatch.setattr(config, "OPENAI_API_KEY", "sk-proj-test123456")
    monkeypatch.setattr(config, "LLM_MODEL", "o3-mini")

    def _fake_openai(request, timeout=0):
        body = json.loads(request.data.decode("utf-8"))
        captured_bodies.append(body)
        return _FakeHTTPResponse({
            "model": "gpt-4o-mini",
            "choices": [{"message": {"role": "assistant", "content": json.dumps({"type": "fix", "scope": None, "subject": "ok", "body": None})}, "finish_reason": "stop"}],
            "usage": {"prompt_tokens": 10, "completion_tokens": 5},
        })

    monkeypatch.setattr(llm.urllib.request, "urlopen", _fake_openai)

    monkeypatch.setattr(config, "LLM_REASONING_EFFORT", "off")
    llm.generate_commit_message(SAMPLE_DIFF)
    assert captured_bodies[-1]["reasoning_effort"] == "none"

    monkeypatch.setattr(config, "LLM_REASONING_EFFORT", "min")
    llm.generate_commit_message(SAMPLE_DIFF)
    assert captured_bodies[-1]["reasoning_effort"] == "low"

    monkeypatch.setattr(config, "LLM_REASONING_EFFORT", "max")
    llm.generate_commit_message(SAMPLE_DIFF)
    assert captured_bodies[-1]["reasoning_effort"] == "high"

    # 3. Anthropic : thinking={"type":"enabled","budget_tokens":...} + tool_choice={"type":"auto"}
    monkeypatch.setattr(config, "LLM_PROVIDER", "anthropic")
    monkeypatch.setattr(config, "ANTHROPIC_API_KEY", "sk-ant-test123456")

    def _fake_anthropic(request, timeout=0):
        body = json.loads(request.data.decode("utf-8"))
        captured_bodies.append(body)
        return _FakeHTTPResponse({
            "model": "claude-sonnet-4-20250514",
            "stop_reason": "tool_use",
            "content": [{"type": "tool_use", "name": "structured_output", "input": {"type": "fix", "scope": None, "subject": "ok", "body": None}}],
            "usage": {"input_tokens": 10, "output_tokens": 5},
        })

    monkeypatch.setattr(llm.urllib.request, "urlopen", _fake_anthropic)

    monkeypatch.setattr(config, "LLM_REASONING_EFFORT", "high")
    llm.generate_commit_message(SAMPLE_DIFF)
    assert captured_bodies[-1]["thinking"] == {"type": "enabled", "budget_tokens": 10240}
    assert captured_bodies[-1]["tool_choice"] == {"type": "auto"}
    assert captured_bodies[-1]["max_tokens"] > 10240

    monkeypatch.setattr(config, "LLM_REASONING_EFFORT", "auto")
    llm.generate_commit_message(SAMPLE_DIFF)
    assert "thinking" not in captured_bodies[-1]
    assert captured_bodies[-1]["tool_choice"] == {"type": "tool", "name": "structured_output"}


def test_gemini_gemma_skips_reasoning_effort(monkeypatch):
    """Ne pas envoyer reasoning_effort pour les modèles gemma-* avec le fournisseur Gemini (#139)."""
    monkeypatch.setattr(config, "MOCK_AI", False)
    monkeypatch.setattr(config, "LLM_PROVIDER", "gemini")
    monkeypatch.setattr(config, "LLM_API_KEY", "AIzaSyDummyKey1234567890")
    monkeypatch.setattr(config, "LLM_REASONING_EFFORT", "high")

    captured_bodies: list[dict] = []

    def _fake_gemini(request, timeout=0):
        body = json.loads(request.data.decode("utf-8"))
        captured_bodies.append(body)
        return _FakeHTTPResponse({
            "model": body["model"],
            "choices": [{
                "finish_reason": "stop",
                "message": {"content": json.dumps({"type": "fix", "scope": None, "subject": "ok", "body": None})},
            }],
            "usage": {"prompt_tokens": 10, "completion_tokens": 5},
        })

    monkeypatch.setattr(llm.urllib.request, "urlopen", _fake_gemini)

    monkeypatch.setattr(config, "LLM_MODEL", "gemma-3-27b-it")
    llm.generate_commit_message(SAMPLE_DIFF)
    assert "reasoning_effort" not in captured_bodies[-1]

    monkeypatch.setattr(config, "LLM_MODEL", "gemini-2.5-flash")
    llm.generate_commit_message(SAMPLE_DIFF)
    assert captured_bodies[-1]["reasoning_effort"] == "high"


def test_ollama_dynamic_thinking_detection(monkeypatch):
    """Détecte dynamiquement la capacité `thinking` via /api/show d'Ollama."""
    from git_commit_release_notes_generator.ollama_client import providers

    providers.clear_reasoning_support_cache()
    monkeypatch.setattr(config, "MOCK_AI", False)
    monkeypatch.setattr(config, "LLM_PROVIDER", "ollama")
    monkeypatch.setattr(config, "LLM_REASONING_EFFORT", "high")

    captured_bodies: list[dict] = []

    def _fake_urlopen(request, timeout=0):
        body = json.loads(request.data.decode("utf-8")) if request.data else {}
        if request.full_url.endswith("/api/show"):
            if body.get("model") == "qwen-think":
                return _FakeHTTPResponse({"capabilities": ["completion", "thinking"]})
            return _FakeHTTPResponse({"capabilities": ["completion"]})
        captured_bodies.append(body)
        return _FakeHTTPResponse({
            "message": {"role": "assistant", "content": json.dumps({"type": "fix", "scope": None, "subject": "ok", "body": None})},
            "done": True,
            "done_reason": "stop",
        })

    monkeypatch.setattr(llm.urllib.request, "urlopen", _fake_urlopen)

    monkeypatch.setattr(llm, "OLLAMA_MODEL", "qwen-no-think")
    llm.generate_commit_message(SAMPLE_DIFF)
    assert "think" not in captured_bodies[-1]

    monkeypatch.setattr(llm, "OLLAMA_MODEL", "qwen-think")
    llm.generate_commit_message(SAMPLE_DIFF)
    assert captured_bodies[-1]["think"] == "high"
    providers.clear_reasoning_support_cache()


def test_openrouter_dynamic_reasoning_detection(monkeypatch):
    """Détecte dynamiquement `supported_parameters` via GET /models d'OpenRouter."""
    from git_commit_release_notes_generator.ollama_client import providers

    providers.clear_reasoning_support_cache()
    monkeypatch.setattr(config, "MOCK_AI", False)
    monkeypatch.setattr(config, "LLM_PROVIDER", "openrouter")
    monkeypatch.setattr(config, "LLM_API_KEY", "sk-or-v1-test123456")
    monkeypatch.setattr(config, "LLM_REASONING_EFFORT", "medium")

    captured_bodies: list[dict] = []

    def _fake_urlopen(request, timeout=0):
        if request.full_url.endswith("/models"):
            return _FakeHTTPResponse({
                "data": [
                    {"id": "vendor/no-reason", "supported_parameters": ["temperature"]},
                    {"id": "vendor/with-reason", "supported_parameters": ["reasoning_effort"]},
                ]
            })
        body = json.loads(request.data.decode("utf-8"))
        captured_bodies.append(body)
        return _FakeHTTPResponse({
            "model": body["model"],
            "choices": [{
                "finish_reason": "stop",
                "message": {"content": json.dumps({"type": "fix", "scope": None, "subject": "ok", "body": None})},
            }],
            "usage": {"prompt_tokens": 10, "completion_tokens": 5},
        })

    monkeypatch.setattr(llm.urllib.request, "urlopen", _fake_urlopen)

    monkeypatch.setattr(config, "LLM_MODEL", "vendor/no-reason")
    llm.generate_commit_message(SAMPLE_DIFF)
    assert "reasoning_effort" not in captured_bodies[-1]

    monkeypatch.setattr(config, "LLM_MODEL", "vendor/with-reason")
    llm.generate_commit_message(SAMPLE_DIFF)
    assert captured_bodies[-1]["reasoning_effort"] == "medium"
    providers.clear_reasoning_support_cache()


def test_openai_http_400_reasoning_effort_fallback_and_cache(monkeypatch):
    """Retente sans reasoning_effort sur HTTP 400 et mémorise l'incompatibilité."""
    import io
    import urllib.error
    from git_commit_release_notes_generator.ollama_client import providers

    providers.clear_reasoning_support_cache()
    monkeypatch.setattr(config, "MOCK_AI", False)
    monkeypatch.setattr(config, "LLM_PROVIDER", "openai")
    monkeypatch.setattr(config, "LLM_API_KEY", "sk-proj-test123456")
    monkeypatch.setattr(config, "LLM_MODEL", "custom-no-reasoning-model")
    monkeypatch.setattr(config, "LLM_REASONING_EFFORT", "high")

    captured_bodies: list[dict] = []

    def _fake_urlopen(request, timeout=0):
        body = json.loads(request.data.decode("utf-8"))
        captured_bodies.append(body)
        if "reasoning_effort" in body:
            err_body = io.BytesIO(json.dumps({"error": {"message": "Unknown parameter: 'reasoning_effort'"}}).encode("utf-8"))
            raise urllib.error.HTTPError(request.full_url, 400, "Bad Request", None, err_body)  # type: ignore[arg-type]
        return _FakeHTTPResponse({
            "model": body["model"],
            "choices": [{
                "finish_reason": "stop",
                "message": {"content": json.dumps({"type": "fix", "scope": None, "subject": "ok", "body": None})},
            }],
            "usage": {"prompt_tokens": 10, "completion_tokens": 5},
        })

    monkeypatch.setattr(llm.urllib.request, "urlopen", _fake_urlopen)

    # 1er appel : 1ère tentative avec reasoning_effort (400), 2e tentative sans (200)
    llm.generate_commit_message(SAMPLE_DIFF)
    assert len(captured_bodies) == 2
    assert "reasoning_effort" in captured_bodies[0]
    assert "reasoning_effort" not in captured_bodies[1]

    # 2e appel : cache actif, reasoning_effort n'est plus envoyé dès la 1ère tentative
    llm.generate_commit_message(SAMPLE_DIFF)
    assert len(captured_bodies) == 3
    assert "reasoning_effort" not in captured_bodies[2]
    providers.clear_reasoning_support_cache()


@pytest.mark.parametrize(
    ("provider", "model"),
    [
        ("gemini", "gemma-3-27b-it"),
        ("gemini", "gemini-1.5-pro"),
        ("gemini", "gemini-1.0-pro"),
        ("gemini", "gemini-2.0-flash-lite"),
        ("gemini", "text-embedding-004"),
        ("openai", "gpt-4o-mini"),
        ("openai", "gpt-4-turbo"),
        ("openai", "gpt-4.1-mini"),
        ("openai", "gpt-4"),
        ("openai", "gpt-3.5-turbo"),
        ("groq", "llama-3.1-8b-instant"),
        ("groq", "llama-3.3-70b-versatile"),
        ("groq", "llama3-70b-8192"),
        ("groq", "gemma2-9b-it"),
        ("groq", "mixtral-8x7b-32768"),
        ("mistral", "mistral-small-latest"),
        ("mistral", "mistral-large-latest"),
        ("mistral", "codestral-latest"),
        ("deepseek", "deepseek-chat"),
        ("xai", "grok-2-latest"),
    ],
)
def test_static_unsupported_reasoning_rules(provider, model):
    """Vérifie les 20 règles statiques excluant reasoning_effort."""
    from git_commit_release_notes_generator.ollama_client import providers

    assert providers._is_reasoning_statically_unsupported(provider, model) is True
    assert providers._should_send_reasoning_param(provider, model) is False

"""Tests du module C (client Ollama) : parsing, validation, retry.

Aucun appel réseau réel : `urllib.request.urlopen` est monkeypatché pour
simuler la réponse d'Ollama, comme demandé par les conventions du projet.
Les tests contre le vrai serveur sont marqués `@pytest.mark.slow` ailleurs.
"""
import io
import json
import sys
import urllib.error
from pathlib import Path

import pytest

sys.path.insert(0, str(Path(__file__).parent.parent / "src"))

from git_commit_release_notes_generator.models import DiffFile
from git_commit_release_notes_generator.ollama_client import llm
from git_commit_release_notes_generator.ollama_client.exceptions import (
    CommitMessageValidationError,
    OllamaCallError,
)


class _FakeResponse:
    def __init__(self, payload: dict):
        self._body = json.dumps(payload).encode("utf-8")

    def read(self):
        return self._body

    def __enter__(self):
        return self

    def __exit__(self, *exc):
        return False


def _ollama_payload(content: dict, done_reason: str = "stop") -> dict:
    return {
        "message": {"role": "assistant", "content": json.dumps(content), "thinking": "..."},
        "done": True,
        "done_reason": done_reason,
    }


def _ollama_raw_content_payload(raw_content: str, done_reason: str = "stop") -> dict:
    """Comme _ollama_payload, mais avec un `content` brut (non-JSON), pour
    simuler le cas où le modèle ne respecte pas le format contraint."""
    return {
        "message": {"role": "assistant", "content": raw_content, "thinking": "..."},
        "done": True,
        "done_reason": done_reason,
    }


SAMPLE_DIFF = [DiffFile(path="auth.py", status="M", added=10, removed=2, is_binary=False, patch="+ def login(): ...")]


def test_generate_commit_message_valid_first_try(monkeypatch):
    valid = {"type": "feat", "scope": "auth", "subject": "ajout du bouton de connexion", "body": None}
    monkeypatch.setattr(llm.urllib.request, "urlopen", lambda *a, **k: _FakeResponse(_ollama_payload(valid)))

    result = llm.generate_commit_message(SAMPLE_DIFF)

    assert result.type == "feat"
    assert result.scope == "auth"
    assert result.subject == "ajout du bouton de connexion"


def test_generate_commit_message_retries_then_succeeds(monkeypatch):
    invalid = {"type": "banana", "scope": None, "subject": "test.", "body": None}
    valid = {"type": "fix", "scope": None, "subject": "corrige le crash au démarrage", "body": None}
    responses = [_ollama_payload(invalid), _ollama_payload(valid)]

    monkeypatch.setattr(llm.urllib.request, "urlopen", lambda *a, **k: _FakeResponse(responses.pop(0)))

    result = llm.generate_commit_message(SAMPLE_DIFF)

    assert result.type == "fix"
    assert not responses  # les deux appels ont bien été consommés


def test_generate_commit_message_fails_after_second_invalid(monkeypatch):
    invalid = {"type": "banana", "scope": None, "subject": "test.", "body": None}
    monkeypatch.setattr(llm.urllib.request, "urlopen", lambda *a, **k: _FakeResponse(_ollama_payload(invalid)))

    with pytest.raises(CommitMessageValidationError):
        llm.generate_commit_message(SAMPLE_DIFF)


def test_call_chat_json_wraps_bare_timeout_error(monkeypatch):
    # Un TimeoutError peut survenir pendant la lecture de la reponse (apres
    # connexion etablie), sans etre enveloppe dans urllib.error.URLError par
    # urllib lui-meme (constate en conditions reelles contre le vrai serveur).
    def _raise(*a, **k):
        raise TimeoutError("timed out")

    monkeypatch.setattr(llm.urllib.request, "urlopen", _raise)

    with pytest.raises(OllamaCallError):
        llm.call_chat_json([{"role": "user", "content": "x"}], {"type": "object"})


def test_call_chat_json_reports_missing_model(monkeypatch):
    # Ollama répond 404 avec un corps JSON quand le modèle demandé n'est pas
    # installé. Le message doit distinguer ce cas d'un serveur injoignable.
    def _raise(*a, **k):
        raise urllib.error.HTTPError(
            "http://localhost:11434/api/chat",
            404,
            "Not Found",
            None,
            io.BytesIO(b'{"error":"model \'gemma4:12b\' not found"}'),
        )

    monkeypatch.setattr(llm.urllib.request, "urlopen", _raise)

    with pytest.raises(OllamaCallError) as excinfo:
        llm.call_chat_json([{"role": "user", "content": "x"}], {"type": "object"})

    message = str(excinfo.value)
    assert "n'est pas installé" in message
    assert llm.OLLAMA_MODEL in message
    assert "ollama pull" in message


def test_call_chat_json_reports_generic_http_error(monkeypatch):
    def _raise(*a, **k):
        raise urllib.error.HTTPError(
            "http://localhost:11434/api/chat",
            500,
            "Internal Server Error",
            None,
            io.BytesIO(b'{"error":"boom"}'),
        )

    monkeypatch.setattr(llm.urllib.request, "urlopen", _raise)

    with pytest.raises(OllamaCallError) as excinfo:
        llm.call_chat_json([{"role": "user", "content": "x"}], {"type": "object"})

    assert "Erreur HTTP 500" in str(excinfo.value)
    assert "boom" in str(excinfo.value)


def test_generate_commit_message_retries_on_malformed_json_then_succeeds(monkeypatch):
    # Premier essai : le modèle ne respecte pas le format contraint (texte libre).
    valid = {"type": "fix", "scope": None, "subject": "corrige le crash au démarrage", "body": None}
    responses = [
        _ollama_raw_content_payload("Voici votre message de commit : ceci n'est pas du JSON."),
        _ollama_payload(valid),
    ]
    monkeypatch.setattr(llm.urllib.request, "urlopen", lambda *a, **k: _FakeResponse(responses.pop(0)))

    result = llm.generate_commit_message(SAMPLE_DIFF)

    assert result.type == "fix"
    assert not responses  # les deux appels ont bien été consommés


def test_generate_commit_message_fails_after_second_malformed_json(monkeypatch):
    monkeypatch.setattr(
        llm.urllib.request, "urlopen",
        lambda *a, **k: _FakeResponse(_ollama_raw_content_payload("toujours pas du JSON")),
    )

    with pytest.raises(CommitMessageValidationError):
        llm.generate_commit_message(SAMPLE_DIFF)


def test_validate_rejects_subject_ending_with_dot():
    error = llm._validate({"type": "feat", "subject": "ajout du bouton."})
    assert error is not None
    assert "point" in error


def test_validate_rejects_unknown_type():
    error = llm._validate({"type": "banana", "subject": "ok"})
    assert error is not None
    assert "banana" in error


def test_validate_accepts_well_formed_message():
    error = llm._validate({"type": "docs", "subject": "met à jour le README"})
    assert error is None


def test_check_ollama_reachable_true_when_server_responds(monkeypatch):
    monkeypatch.setattr(llm.urllib.request, "urlopen", lambda *a, **k: _FakeResponse({}))

    res = llm.check_ollama_reachable()

    assert res.reachable is True
    assert res.error is None
    assert res.latency_ms >= 0
    # Vérifie le déballage en tuple (compatible avec le code existant)
    reachable, error = res
    assert reachable is True
    assert error is None
    # Vérifie la comparaison directe avec tuple
    assert res == (True, None)


def test_check_ollama_reachable_false_on_network_error(monkeypatch):
    def _raise(*a, **k):
        raise urllib.error.URLError("connection refused")

    monkeypatch.setattr(llm.urllib.request, "urlopen", _raise)

    res = llm.check_ollama_reachable()

    assert res.reachable is False
    assert "non joignable" in res.error
    assert res.latency_ms == 0
    # Déballage tuple
    reachable, error = res
    assert reachable is False
    assert "non joignable" in error


def test_check_ollama_reachable_with_models(monkeypatch):
    responses = [
        _FakeResponse({"version": "0.1.30"}),
        _FakeResponse({"models": [{"name": "llama3:latest"}, {"name": "mistral:7b"}]}),
    ]
    monkeypatch.setattr(llm.urllib.request, "urlopen", lambda *a, **k: responses.pop(0))

    res = llm.check_ollama_reachable(fetch_models=True)

    assert res.reachable is True
    assert res.installed_models == ["llama3:latest", "mistral:7b"]
    d = res.to_dict()
    assert d["success"] is True
    assert d["reachable"] is True
    assert d["installed_models"] == ["llama3:latest", "mistral:7b"]


def test_check_ollama_reachable_validate_model_fails_when_model_missing(monkeypatch):
    responses = [
        _FakeResponse({"version": "0.1.30"}),
        _FakeResponse({"models": [{"name": "llama3:latest"}, {"name": "mistral:7b"}]}),
    ]
    monkeypatch.setattr(llm.urllib.request, "urlopen", lambda *a, **k: responses.pop(0))

    res = llm.check_ollama_reachable(validate_model=True)

    assert res.reachable is False
    assert llm.OLLAMA_MODEL in res.error
    assert "llama3:latest" in res.error
    assert res.installed_models == ["llama3:latest", "mistral:7b"]


def test_check_ollama_reachable_validate_model_succeeds_when_model_present(monkeypatch):
    responses = [
        _FakeResponse({"version": "0.1.30"}),
        _FakeResponse({"models": [{"name": llm.OLLAMA_MODEL}, {"name": "mistral:7b"}]}),
    ]
    monkeypatch.setattr(llm.urllib.request, "urlopen", lambda *a, **k: responses.pop(0))

    res = llm.check_ollama_reachable(validate_model=True)

    assert res.reachable is True
    assert res.error is None


def test_check_ollama_reachable_validate_model_fails_when_server_has_no_model(monkeypatch):
    """Serveur joignable mais /api/tags renvoie une liste vide : la génération ne
    doit pas démarrer pour échouer plus tard sur /api/chat (revue PR #114)."""
    responses = [_FakeResponse({"version": "0.1.30"}), _FakeResponse({"models": []})]
    monkeypatch.setattr(llm.urllib.request, "urlopen", lambda *a, **k: responses.pop(0))

    res = llm.check_ollama_reachable(validate_model=True)

    assert res.reachable is False
    assert "Aucun modèle n'est installé" in res.error
    assert f"ollama pull {llm.OLLAMA_MODEL}" in res.error
    assert res.installed_models == []
    reachable, error = res
    assert reachable is False and error == res.error


def test_check_ollama_reachable_empty_server_stays_reachable_without_validation(monkeypatch):
    """Sans validate_model (ping de l'écran Configuration), un serveur vide reste
    joignable : c'est l'écran qui explique qu'aucun modèle n'est installé."""
    responses = [_FakeResponse({"version": "0.1.30"}), _FakeResponse({"models": []})]
    monkeypatch.setattr(llm.urllib.request, "urlopen", lambda *a, **k: responses.pop(0))

    res = llm.check_ollama_reachable(fetch_models=True)

    assert res.reachable is True
    assert res.installed_models == []


def test_check_ollama_reachable_validate_model_does_not_false_positive_on_empty_tags_fetch(monkeypatch):
    """Si /api/tags echoue (liste vide), on ne doit pas conclure a tort que le
    modele configure est absent : on ne peut pas affirmer ce qu'on n'a pas pu lire."""
    responses = [_FakeResponse({"version": "0.1.30"})]

    def _urlopen(request, timeout=None):
        if not responses:
            raise urllib.error.URLError("tags endpoint unreachable")
        return responses.pop(0)

    monkeypatch.setattr(llm.urllib.request, "urlopen", _urlopen)

    res = llm.check_ollama_reachable(validate_model=True)

    assert res.reachable is True
    assert res.installed_models == []


def test_ping_ollama_alias():
    assert llm.ping_ollama is llm.check_ollama_reachable


def test_generate_commit_message_rejects_empty_diff_list():
    with pytest.raises(ValueError):
        llm.generate_commit_message([])


def test_feedback_with_explicit_type_overrides_model_choice(monkeypatch):
    # Le modèle persiste sur "feat" malgré la consigne demandant un "fix".
    model_answer = {"type": "feat", "scope": "auth", "subject": "ajout du login", "body": None}
    monkeypatch.setattr(llm.urllib.request, "urlopen", lambda *a, **k: _FakeResponse(_ollama_payload(model_answer)))

    result = llm.generate_commit_message(SAMPLE_DIFF, feedback="c'est un fix, je veux un fix")

    assert result.type == "fix"


def test_feedback_without_type_keyword_does_not_override(monkeypatch):
    model_answer = {"type": "feat", "scope": "auth", "subject": "ajout du login", "body": None}
    monkeypatch.setattr(llm.urllib.request, "urlopen", lambda *a, **k: _FakeResponse(_ollama_payload(model_answer)))

    result = llm.generate_commit_message(SAMPLE_DIFF, feedback="améliore le message, il manque des détails")

    assert result.type == "feat"


def test_feedback_with_contradictory_types_does_not_override(monkeypatch):
    model_answer = {"type": "feat", "scope": "auth", "subject": "ajout du login", "body": None}
    monkeypatch.setattr(llm.urllib.request, "urlopen", lambda *a, **k: _FakeResponse(_ollama_payload(model_answer)))

    result = llm.generate_commit_message(SAMPLE_DIFF, feedback="je sais pas, c'est un fix ou c'est un feat")

    assert result.type == "feat"


def test_feedback_mentioning_type_as_plain_word_does_not_override(monkeypatch):
    # "test" est un mot français courant : sa simple présence (sans formulation
    # d'intention du type "c'est un test"/"je veux un test") ne doit pas
    # déclencher d'override, sinon toute mention anodine du mot casserait le type.
    model_answer = {"type": "feat", "scope": "auth", "subject": "ajout du login", "body": None}
    monkeypatch.setattr(llm.urllib.request, "urlopen", lambda *a, **k: _FakeResponse(_ollama_payload(model_answer)))

    result = llm.generate_commit_message(SAMPLE_DIFF, feedback="Consigne de test")

    assert result.type == "feat"


def test_extract_forced_type_single_keyword():
    assert llm._extract_forced_type("c'est un fix") == "fix"
    assert llm._extract_forced_type("je veux un feat") == "feat"
    assert llm._extract_forced_type("type: chore") == "chore"


def test_extract_forced_type_none_when_absent_or_ambiguous():
    assert llm._extract_forced_type("corrige le body") is None
    assert llm._extract_forced_type("") is None
    assert llm._extract_forced_type("Consigne de test") is None
    assert llm._extract_forced_type("c'est un fix ou c'est un feat") is None


def test_diff_file_accepts_legacy_binary_keyword():
    diff = DiffFile(path="image.png", status="A", added=0, removed=0, binary=True, patch="binary patch")

    assert diff.is_binary is True
    assert diff.binary is True
    assert diff.to_dict()["is_binary"] is True
    assert "binary" not in diff.to_dict()


def test_diff_summary_marks_binary_files_explicitly():
    summary = llm._build_diff_summary([
        DiffFile(path="archive.zip", status="A", added=0, removed=0, is_binary=True, patch=""),
        DiffFile(path="app.py", status="M", added=1, removed=0, is_binary=False, patch="+x = 1"),
    ])

    assert "archive.zip (statut=A, binaire" in summary
    assert "app.py (statut=M, +1/-0)\n+x = 1" in summary


def test_diff_file_rejects_conflicting_is_binary_and_binary():
    with pytest.raises(TypeError):
        DiffFile(path="a.bin", status="M", added=0, removed=0, is_binary=True, binary=False)


def test_ping_result_indexing_equality_and_non_dict_tags(monkeypatch):
    res = llm.PingResult(reachable=True, error=None, latency_ms=12, installed_models=["m1"])
    assert res[0] is True
    assert res[1] is None
    assert (res == res) is True
    assert (res == "autre") is False

    responses = [
        _FakeResponse({"version": "0.1.30"}),
        _FakeResponse({"models": ["pas-un-dict", {"id": 1}, {"name": "m1"}]}),
    ]
    monkeypatch.setattr(llm.urllib.request, "urlopen", lambda *a, **k: responses.pop(0))
    ping = llm.check_ollama_reachable(fetch_models=True)
    assert ping.installed_models == ["m1"]


def test_call_chat_json_handles_http_error_unreadable_plain_text_invalid_json_and_bad_content(monkeypatch):
    import io

    err_unreadable = urllib.error.HTTPError("http://x", 502, "Bad Gateway", None, None)
    err_unreadable.read = lambda: (_ for _ in ()).throw(OSError("stream closed"))  # type: ignore[assignment]
    monkeypatch.setattr(llm.urllib.request, "urlopen", lambda *a, **k: (_ for _ in ()).throw(err_unreadable))
    with pytest.raises(llm.OllamaCallError, match="502"):
        llm.call_chat_json([], llm._JSON_SCHEMA)

    err_plain = urllib.error.HTTPError("http://x", 503, "Unavailable", None, io.BytesIO(b"serveur surcharge"))
    monkeypatch.setattr(llm.urllib.request, "urlopen", lambda *a, **k: (_ for _ in ()).throw(err_plain))
    with pytest.raises(llm.OllamaCallError, match="serveur surcharge"):
        llm.call_chat_json([], llm._JSON_SCHEMA)

    class _RawResp:
        def __init__(self, raw: bytes):
            self._raw = raw
        def read(self):
            return self._raw
        def __enter__(self):
            return self
        def __exit__(self, *a):
            return False

    monkeypatch.setattr(llm.urllib.request, "urlopen", lambda *a, **k: _RawResp(b"{not json"))
    with pytest.raises(llm.OllamaCallError, match="Réponse non-JSON"):
        llm.call_chat_json([], llm._JSON_SCHEMA)

    monkeypatch.setattr(
        llm.urllib.request,
        "urlopen",
        lambda *a, **k: _FakeResponse({"done": True, "done_reason": "stop", "message": {"content": None}}),
    )
    with pytest.raises(llm.OllamaCallError, match="sans contenu exploitable"):
        llm.call_chat_json([], llm._JSON_SCHEMA)


def test_validate_rejects_empty_and_too_long_subject():
    assert "manquant ou vide" in (llm._validate({"type": "feat", "subject": "   "}) or "")
    assert "trop long" in (llm._validate({"type": "feat", "subject": "a" * 73}) or "")


def test_call_chat_json_extracts_token_and_duration_metrics(monkeypatch):
    valid = {"type": "feat", "scope": "cli", "subject": "ajout métriques tokens", "body": None}
    payload = {
        "model": "gemma4:26b",
        "message": {"role": "assistant", "content": json.dumps(valid)},
        "done": True,
        "done_reason": "stop",
        "prompt_eval_count": 320,
        "eval_count": 48,
        "total_duration": 2_400_000_000,
        "load_duration": 200_000_000,
        "prompt_eval_duration": 600_000_000,
        "eval_duration": 1_600_000_000,
    }
    monkeypatch.setattr(llm.urllib.request, "urlopen", lambda *a, **k: _FakeResponse(payload))

    result = llm.generate_commit_message(SAMPLE_DIFF)

    assert result.metrics is not None
    assert result.metrics.model == "gemma4:26b"
    assert result.metrics.prompt_tokens == 320
    assert result.metrics.completion_tokens == 48
    assert result.metrics.total_tokens == 368
    assert result.metrics.server_duration_ms == 2400
    assert result.metrics.tokens_per_second == 30.0
    assert result.metrics.attempts == 1


def test_track_generation_streams_live_ndjson_progress(monkeypatch):
    from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
    import threading

    valid_json = json.dumps({"type": "feat", "scope": "ui", "subject": "affiche tokens en direct", "body": None})
    mid = len(valid_json) // 2
    chunks = [
        {"model": "gemma4:12b", "message": {"role": "assistant", "content": "", "thinking": "Analyse "}, "done": False},
        {"model": "gemma4:12b", "message": {"role": "assistant", "content": "", "thinking": "diff"}, "done": False},
        {"model": "gemma4:12b", "message": {"role": "assistant", "content": valid_json[:mid]}, "done": False},
        {"model": "gemma4:12b", "message": {"role": "assistant", "content": valid_json[mid:]}, "done": False},
        {
            "model": "gemma4:12b",
            "message": {"role": "assistant", "content": ""},
            "done": True,
            "done_reason": "stop",
            "prompt_eval_count": 210,
            "eval_count": 4,
            "total_duration": 900_000_000,
            "eval_duration": 400_000_000,
        },
    ]

    class _Handler(BaseHTTPRequestHandler):
        def do_POST(self):
            length = int(self.headers.get("Content-Length", "0"))
            _ = self.rfile.read(length)
            self.send_response(200)
            self.send_header("Content-Type", "application/x-ndjson")
            self.end_headers()
            for ch in chunks:
                self.wfile.write((json.dumps(ch) + "\n").encode("utf-8"))
                self.wfile.flush()

        def log_message(self, format, *args):
            return

    server = ThreadingHTTPServer(("127.0.0.1", 0), _Handler)
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()

    try:
        monkeypatch.setattr(llm, "OLLAMA_BASE_URL", f"http://127.0.0.1:{server.server_address[1]}")
        monkeypatch.setattr(llm, "_PROGRESS_EMIT_INTERVAL_S", 0.0)
        events = []
        with llm.track_generation(on_progress=events.append, stream=True) as tracker:
            msg = llm.generate_commit_message(SAMPLE_DIFF)
            metrics = tracker.to_metrics()
    finally:
        server.shutdown()
        server.server_close()

    assert msg.type == "feat"
    assert metrics.prompt_tokens == 210
    assert metrics.completion_tokens == 4
    assert metrics.total_tokens == 214
    assert metrics.thinking_tokens == 2
    assert metrics.output_tokens == 2
    phases = [e["phase"] for e in events]
    assert "prompt" in phases
    assert "thinking" in phases
    assert "generating" in phases
    assert events[-1]["prompt_estimated"] is False
    assert events[-1]["total_tokens"] == 214


def test_track_generation_accumulates_tokens_across_retry(monkeypatch):
    invalid = {"type": "banana", "scope": None, "subject": "test.", "body": None}
    valid = {"type": "fix", "scope": None, "subject": "corrige calcul tokens", "body": None}
    responses = [
        {
            "model": "gemma4:12b",
            "message": {"role": "assistant", "content": json.dumps(invalid)},
            "done": True,
            "done_reason": "stop",
            "prompt_eval_count": 100,
            "eval_count": 12,
        },
        {
            "model": "gemma4:12b",
            "message": {"role": "assistant", "content": json.dumps(valid)},
            "done": True,
            "done_reason": "stop",
            "prompt_eval_count": 130,
            "eval_count": 18,
        },
    ]
    monkeypatch.setattr(llm.urllib.request, "urlopen", lambda *a, **k: _FakeResponse(responses.pop(0)))

    with llm.track_generation(stream=False) as tracker:
        msg = llm.generate_commit_message(SAMPLE_DIFF)
        metrics = tracker.to_metrics()

    assert msg.type == "fix"
    assert metrics.attempts == 2
    assert metrics.prompt_tokens == 230
    assert metrics.completion_tokens == 30
    assert metrics.total_tokens == 260


def test_call_chat_json_stream_interrupted_without_done_raises(monkeypatch):
    class _StreamLinesResponse:
        def __init__(self, lines):
            self._lines = list(lines)

        def readline(self):
            return self._lines.pop(0) if self._lines else b""

        def __enter__(self):
            return self

        def __exit__(self, *exc):
            return False

    partial_chunk = json.dumps({
        "model": "gemma4:12b",
        "message": {"role": "assistant", "content": "{\"type\":"},
        "done": False,
    }).encode("utf-8") + b"\n"

    monkeypatch.setattr(llm.urllib.request, "urlopen", lambda *a, **k: _StreamLinesResponse([partial_chunk]))

    with llm.track_generation(stream=True) as tracker:
        with pytest.raises(OllamaCallError, match="interrompu"):
            llm.call_chat_json([{"role": "user", "content": "x"}], {"type": "object"})
        metrics = tracker.to_metrics()

    assert metrics.completion_tokens == 1


# --- list_ollama_models (issue #111) ----------------------------------------


class _RawResponse(_FakeResponse):
    """Réponse dont le corps brut est fourni tel quel (JSON invalide, etc.)."""

    def __init__(self, body: bytes):
        self._body = body


def test_list_ollama_models_returns_names_in_server_order_without_duplicates(monkeypatch):
    calls = []

    def _fake_urlopen(request, timeout):
        calls.append((request.full_url, timeout))
        return _FakeResponse({"models": [
            {"name": "gemma4:26b"},
            {"name": "llama3.2"},
            {"name": "gemma4:26b"},
            {"model": "sans-nom"},
            "pas-un-dict",
            {"name": 42},
            {"name": None},
            {"name": "   "},
            {"name": " llama3.2 "},
        ]})

    monkeypatch.setattr(llm.urllib.request, "urlopen", _fake_urlopen)

    assert llm.list_ollama_models(timeout=1.5) == ["gemma4:26b", "llama3.2"]
    assert calls == [(f"{llm.OLLAMA_BASE_URL.rstrip('/')}/api/tags", 1.5)]


def test_list_ollama_models_empty_server_returns_empty_list(monkeypatch):
    monkeypatch.setattr(llm.urllib.request, "urlopen", lambda *a, **k: _FakeResponse({"models": []}))

    assert llm.list_ollama_models() == []


@pytest.mark.parametrize(
    "error",
    [urllib.error.URLError("connection refused"), TimeoutError("timed out")],
)
def test_list_ollama_models_raises_when_server_unreachable(monkeypatch, error):
    def _raise(*a, **k):
        raise error

    monkeypatch.setattr(llm.urllib.request, "urlopen", _raise)

    with pytest.raises(OllamaCallError, match="non joignable"):
        llm.list_ollama_models()


@pytest.mark.parametrize(
    "body, message",
    [
        (b"pas du json", "illisible"),
        (json.dumps({"autre": 1}).encode("utf-8"), "'models' absent"),
        (json.dumps(["liste"]).encode("utf-8"), "'models' absent"),
    ],
)
def test_list_ollama_models_raises_on_unexpected_payload(monkeypatch, body, message):
    monkeypatch.setattr(llm.urllib.request, "urlopen", lambda *a, **k: _RawResponse(body))

    with pytest.raises(OllamaCallError, match=message):
        llm.list_ollama_models()


def test_check_ollama_reachable_keeps_working_when_tags_fail(monkeypatch):
    """Si /api/version répond mais /api/tags échoue, le serveur reste joignable."""
    responses = [_FakeResponse({"version": "0.1.30"}), _RawResponse(b"<html>")]
    monkeypatch.setattr(llm.urllib.request, "urlopen", lambda *a, **k: responses.pop(0))

    res = llm.check_ollama_reachable(fetch_models=True)

    assert res.reachable is True
    assert res.installed_models == []

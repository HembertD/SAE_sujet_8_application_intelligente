"""Tests unitaires pour le Mock HTTP du serveur Ollama (simulation hors-ligne).

Vérifie que `MOCK_AI=True` simule les réponses au niveau du transport HTTP
(`mock_ollama_urlopen` sur `/api/version`, `/api/tags`, `/api/chat`) afin que
toute la chaîne de traitement (construction des prompts, `call_chat_json()`,
décodage JSON et validation métier) soit réellement traversée sans appel réseau.
"""
from __future__ import annotations

import json
import sys
import urllib.error
import urllib.request
from pathlib import Path
from unittest.mock import patch

import pytest

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "src"))

from git_commit_release_notes_generator import config
from git_commit_release_notes_generator.config import parse_bool
from git_commit_release_notes_generator.models import ConflictSection, DiffFile
from git_commit_release_notes_generator.ollama_client import (
    conflict_resolver,
    llm,
    release_notes,
    vision,
)
from git_commit_release_notes_generator.ollama_client.exceptions import (
    CommitMessageValidationError,
    ConflictResolutionError,
    ImageDescriptionError,
    OllamaCallError,
    ReleaseNotesError,
)
from git_commit_release_notes_generator.ollama_client.mock_llm import mock_ollama_urlopen
from git_commit_release_notes_generator.service import core
from git_commit_release_notes_generator.service.git_wrapper import CommitInfo


def _forbid_network(*_args, **_kwargs):
    raise AssertionError("Aucun appel réseau réel ne doit être effectué en mode MOCK_AI.")


def test_parse_bool():
    """Valide les différentes représentations de booléens dans le .env."""
    assert parse_bool("true") is True
    assert parse_bool("TRUE") is True
    assert parse_bool("True") is True
    assert parse_bool("1") is True
    assert parse_bool("yes") is True
    assert parse_bool("oui") is True
    assert parse_bool(True) is True

    assert parse_bool("false") is False
    assert parse_bool("FALSE") is False
    assert parse_bool("False") is False
    assert parse_bool("0") is False
    assert parse_bool("no") is False
    assert parse_bool("") is False
    assert parse_bool(None) is False
    assert parse_bool(False) is False


def test_mock_ollama_urlopen_version_and_tags():
    """Vérifie les endpoints GET /api/version et /api/tags du mock HTTP."""
    req_ver = urllib.request.Request("http://localhost:11434/api/version")
    with mock_ollama_urlopen(req_ver) as resp:
        ver_data = json.loads(resp.read().decode("utf-8"))
    assert "version" in ver_data

    req_tags = urllib.request.Request("http://localhost:11434/api/tags")
    with mock_ollama_urlopen(req_tags) as resp:
        tags_data = json.loads(resp.read().decode("utf-8"))
    names = [m["name"] for m in tags_data["models"]]
    assert config.OLLAMA_MODEL in names
    assert "gemma4:26b" in names


def test_mock_ollama_urlopen_unknown_endpoint_returns_404():
    """Un endpoint inconnu doit lever une HTTPError 404 comme un vrai serveur."""
    req = urllib.request.Request("http://localhost:11434/api/unknown")
    with pytest.raises(urllib.error.HTTPError) as excinfo:
        mock_ollama_urlopen(req)
    assert excinfo.value.code == 404


def test_mock_ollama_urlopen_invalid_json_returns_400():
    """Un corps JSON invalide sur /api/chat doit lever une HTTPError 400."""
    req = urllib.request.Request(
        "http://localhost:11434/api/chat",
        data=b"{not-json",
        method="POST",
    )
    with pytest.raises(urllib.error.HTTPError) as excinfo:
        mock_ollama_urlopen(req)
    assert excinfo.value.code == 400


def test_mock_ollama_urlopen_chat_envelope():
    """Vérifie que POST /api/chat renvoie une enveloppe Ollama complète et décodable."""
    body = {
        "model": "gemma4:26b",
        "messages": [{"role": "user", "content": "diff summary"}],
        "stream": False,
        "format": llm._JSON_SCHEMA,
    }
    req = urllib.request.Request(
        "http://localhost:11434/api/chat",
        data=json.dumps(body).encode("utf-8"),
        method="POST",
    )
    with mock_ollama_urlopen(req) as resp:
        payload = json.loads(resp.read().decode("utf-8"))

    assert payload["done"] is True
    assert payload["done_reason"] == "stop"
    inner = json.loads(payload["message"]["content"])
    assert inner["type"] == "feat"
    assert inner["scope"] == "mock"
    assert inner["subject"] == "commit mocker pour test hors ligne"
    assert llm._validate(inner) is None


def test_llm_check_ollama_reachable_when_mock_ai(monkeypatch):
    """check_ollama_reachable doit traverser la logique HTTP sans réseau si MOCK_AI=True."""
    monkeypatch.setattr(urllib.request, "urlopen", _forbid_network)
    with patch.object(config, "MOCK_AI", True):
        res = llm.check_ollama_reachable(fetch_models=True, validate_model=True)
        assert res.reachable is True
        assert res.error is None
        assert config.OLLAMA_MODEL in res.installed_models


def test_llm_generate_commit_traverses_call_chat_json_when_mock_ai(monkeypatch):
    """generate_commit_message doit exécuter prompts + call_chat_json + validation en mode MOCK_AI."""
    monkeypatch.setattr(urllib.request, "urlopen", _forbid_network)
    diff = [DiffFile(path="src/cli/main.go", status="M", added=10, removed=2, patch="+ func newFeature() {}")]

    with patch.object(config, "MOCK_AI", True):
        with patch.object(llm, "call_chat_json", wraps=llm.call_chat_json) as spy_chat:
            msg = llm.generate_commit_message(diff, feedback="Ajoute le nouveau flag")

    spy_chat.assert_called_once()
    sent_messages, sent_schema = spy_chat.call_args.args
    assert any(m["role"] == "system" for m in sent_messages)
    assert any("src/cli/main.go" in m["content"] for m in sent_messages)
    assert sent_schema == llm._JSON_SCHEMA
    assert msg.type == "feat"
    assert msg.scope == "mock"
    assert msg.subject == "commit mocker pour test hors ligne"
    assert "Ajoute le nouveau flag" in (msg.body or "")


def test_llm_generate_commit_mock_ai_feedback_forces_type(monkeypatch):
    """Même en mode mock, un feedback citant un type explicite force ce type."""
    monkeypatch.setattr(urllib.request, "urlopen", _forbid_network)
    diff = [DiffFile(path="src/cli/main.go", status="M", added=10, removed=2, patch="+ func newFeature() {}")]

    with patch.object(config, "MOCK_AI", True):
        msg = llm.generate_commit_message(diff, feedback="c'est un fix, je veux un fix")
        assert msg.type == "fix"


def test_release_notes_traverses_call_chat_json_when_mock_ai(monkeypatch):
    """generate_release_notes doit traverser call_chat_json et la validation en mode MOCK_AI."""
    monkeypatch.setattr(urllib.request, "urlopen", _forbid_network)
    commits = [CommitInfo(sha="abcdef1", message="feat: test", author="Dev", date="2026-09-28")]

    with patch.object(config, "MOCK_AI", True):
        with patch.object(llm, "call_chat_json", wraps=llm.call_chat_json) as spy_chat:
            md = release_notes.generate_release_notes(commits, "v1.0.0", "v1.1.0")

    spy_chat.assert_called_once()
    assert "# Release Notes (v1.0.0 ➔ v1.1.0)" in md
    assert "Release notes mockées pour test hors ligne." in md


def test_conflict_resolver_traverses_call_chat_json_when_mock_ai(monkeypatch):
    """suggest_conflict_resolution doit traverser call_chat_json et la validation en mode MOCK_AI."""
    monkeypatch.setattr(urllib.request, "urlopen", _forbid_network)
    conflict = ConflictSection(file_path="app.py", ours="x = 1", theirs="x = 2")

    with patch.object(config, "MOCK_AI", True):
        with patch.object(llm, "call_chat_json", wraps=llm.call_chat_json) as spy_chat:
            res = conflict_resolver.suggest_conflict_resolution(conflict)

    spy_chat.assert_called_once()
    assert res.resolved_code == "x = 1"
    assert "mockée" in res.explanation


def test_vision_traverses_call_chat_json_when_mock_ai(monkeypatch):
    """describe_image_change doit traverser call_chat_json et l'encodage base64 en mode MOCK_AI."""
    monkeypatch.setattr(urllib.request, "urlopen", _forbid_network)

    with patch.object(config, "MOCK_AI", True):
        with patch.object(llm, "call_chat_json", wraps=llm.call_chat_json) as spy_chat:
            desc_add = vision.describe_image_change("logo.png", "A", b"\x89PNG...")
            desc_mod = vision.describe_image_change("logo.png", "M", b"\x89PNG_NEW", old_image=b"\x89PNG_OLD")

    assert spy_chat.call_count == 2
    assert "[mock] Nouvelle image logo.png" in desc_add
    assert "[mock] Changement visuel détecté dans logo.png" in desc_mod


def test_core_action_generate_commit_with_mock_ai(monkeypatch):
    """action_generate_commit doit réussir hors-ligne grâce à MOCK_AI."""
    monkeypatch.setattr(urllib.request, "urlopen", _forbid_network)
    diff = [DiffFile(path="src/service.py", status="M", added=5, removed=1, patch="+ def run(): pass")]

    with patch.object(config, "MOCK_AI", True):
        with patch.object(core.GitWrapper, "get_staged_diff", return_value=diff):
            res = core.action_generate_commit(repo_path=".", feedback="Consigne de test")
            assert res["success"] is True
            assert res["type"] == "feat"
            assert res["scope"] == "mock"
            assert res["subject"] == "commit mocker pour test hors ligne"
            assert res["raw_formatted"] == (
                "feat(mock): commit mocker pour test hors ligne\n\n"
                "Commit généré en mode mock pour permettre le travail hors-ligne.\n"
                "Consigne utilisateur : Consigne de test"
            )


def test_core_action_release_notes_with_mock_ai(monkeypatch):
    """action_release_notes doit renvoyer les notes de version simulées sans requête réseau."""
    monkeypatch.setattr(urllib.request, "urlopen", _forbid_network)
    commits = [
        CommitInfo(sha="abcdef1", message="feat: nouvelle fonctionnalité", author="Dev", date="2026-09-28"),
    ]

    with patch.object(config, "MOCK_AI", True):
        with patch.object(core.GitWrapper, "get_commits_between_tags", return_value=commits):
            res = core.action_release_notes(repo_path=".", from_tag="v1.0.0", to_tag="v1.1.0")
            assert res["success"] is True
            assert "Release Notes" in res["markdown"]
            assert res["commit_count"] == 1


def test_core_action_ping_ollama_with_mock_ai(monkeypatch):
    """action_ping_ollama doit renvoyer un ping réussi avec MOCK_AI sans requête réseau."""
    monkeypatch.setattr(urllib.request, "urlopen", _forbid_network)
    with patch.object(config, "MOCK_AI", True):
        res = core.action_ping_ollama()
        assert res["success"] is True
        assert res["reachable"] is True
        assert "gemma4:26b" in res["installed_models"]


def _read_trace_lines(trace_path: Path) -> list[dict]:
    return [
        json.loads(line)
        for line in trace_path.read_text(encoding="utf-8").splitlines()
        if line.strip()
    ]


def test_mock_ai_trace_file_logs_all_endpoints(monkeypatch, tmp_path):
    """MOCK_AI_TRACE_FILE doit journaliser ping, commit, vision, release notes et conflit."""
    monkeypatch.setattr(urllib.request, "urlopen", _forbid_network)
    trace_path = tmp_path / "nested" / "trace.jsonl"
    monkeypatch.setenv("MOCK_AI_TRACE_FILE", str(trace_path))

    diff = [DiffFile(path="docs/spec.pdf", status="A", added=0, removed=0, patch="Extrait PDF test")]
    commits = [CommitInfo(sha="1234abc", message="feat: premier commit", author="Dev", date="2026-12-01")]
    conflict = ConflictSection(file_path="main.py", ours="a = 1", theirs="a = 2")

    with patch.object(config, "MOCK_AI", True):
        llm.check_ollama_reachable(fetch_models=True)
        llm.generate_commit_message(diff)
        vision.describe_image_change("ui/screen.png", "A", b"\x89PNGDATA")
        release_notes.generate_release_notes(commits, "v0.1.0", "v0.2.0")
        conflict_resolver.suggest_conflict_resolution(conflict)

    assert trace_path.is_file()
    entries = _read_trace_lines(trace_path)
    assert [e["endpoint"] for e in entries] == [
        "/api/version",
        "/api/tags",
        "/api/chat",
        "/api/chat",
        "/api/chat",
        "/api/chat",
    ]
    for entry in entries:
        assert entry["scenario"] == "normal"
        assert entry["status"] == 200

    commit_entry, vision_entry, rn_entry, conflict_entry = entries[2:]

    assert commit_entry["method"] == "POST"
    assert commit_entry["model"] == config.OLLAMA_MODEL
    assert commit_entry["num_ctx"] == config.OLLAMA_NUM_CTX
    assert commit_entry["schema_keys"] == ["body", "scope", "subject", "type"]
    assert commit_entry["message_count"] == 2
    assert commit_entry["total_content_chars"] > 0
    assert commit_entry["has_images"] is False
    assert commit_entry["image_count"] == 0
    assert commit_entry["image_b64_lengths"] == []
    assert any("Extrait PDF test" in c for c in commit_entry["user_contents"])

    assert vision_entry["schema_keys"] == ["description"]
    assert vision_entry["has_images"] is True
    assert vision_entry["image_count"] == 1
    assert len(vision_entry["image_b64_lengths"]) == 1
    assert vision_entry["image_b64_lengths"][0] > 0

    assert rn_entry["schema_keys"] == ["markdown"]
    assert any("1234abc" in c for c in rn_entry["user_contents"])

    assert conflict_entry["schema_keys"] == ["explanation", "resolved_code"]
    assert any("a = 1" in c for c in conflict_entry["user_contents"])


def test_mock_ai_scenario_unreachable(monkeypatch, tmp_path):
    """MOCK_AI_SCENARIO=unreachable doit simuler une coupure réseau et tracer status=0."""
    monkeypatch.setattr(urllib.request, "urlopen", _forbid_network)
    trace_path = tmp_path / "trace_unreachable.jsonl"
    monkeypatch.setenv("MOCK_AI_TRACE_FILE", str(trace_path))
    monkeypatch.setenv("MOCK_AI_SCENARIO", "unreachable")

    diff = [DiffFile(path="a.py", status="M", added=1, removed=0, patch="+ x = 1")]

    with patch.object(config, "MOCK_AI", True):
        ping = llm.check_ollama_reachable(fetch_models=True)
        assert ping.reachable is False
        assert ping.error

        with pytest.raises(OllamaCallError):
            llm.generate_commit_message(diff)

    entries = _read_trace_lines(trace_path)
    assert len(entries) == 2
    assert entries[0]["endpoint"] == "/api/version"
    assert entries[0]["status"] == 0
    assert entries[1]["endpoint"] == "/api/chat"
    assert entries[1]["status"] == 0
    assert entries[1]["scenario"] == "unreachable"


def test_mock_ai_scenario_model_missing(monkeypatch, tmp_path):
    """MOCK_AI_SCENARIO=model_missing exclut OLLAMA_MODEL des tags et renvoie HTTP 404 sur /api/chat."""
    monkeypatch.setattr(urllib.request, "urlopen", _forbid_network)
    trace_path = tmp_path / "trace_missing.jsonl"
    monkeypatch.setenv("MOCK_AI_TRACE_FILE", str(trace_path))
    monkeypatch.setenv("MOCK_AI_SCENARIO", "model_missing")

    diff = [DiffFile(path="a.py", status="M", added=1, removed=0, patch="+ x = 1")]

    with patch.object(config, "MOCK_AI", True):
        ping = llm.check_ollama_reachable(validate_model=True)
        assert ping.reachable is False
        assert config.OLLAMA_MODEL not in ping.installed_models
        assert "autre-modele:latest" in ping.installed_models
        assert "n'est pas installé" in (ping.error or "")

        with pytest.raises(OllamaCallError) as excinfo:
            llm.generate_commit_message(diff)
        assert "n'est pas installé" in str(excinfo.value)

    entries = _read_trace_lines(trace_path)
    assert [e["status"] for e in entries] == [200, 200, 404]


def test_mock_ai_scenario_http_500(monkeypatch, tmp_path):
    """MOCK_AI_SCENARIO=http_500 laisse passer le ping mais échoue sur /api/chat sans repli."""
    monkeypatch.setattr(urllib.request, "urlopen", _forbid_network)
    trace_path = tmp_path / "trace_500.jsonl"
    monkeypatch.setenv("MOCK_AI_TRACE_FILE", str(trace_path))
    monkeypatch.setenv("MOCK_AI_SCENARIO", "http_500")

    diff = [DiffFile(path="a.py", status="M", added=1, removed=0, patch="+ x = 1")]
    commits = [CommitInfo(sha="abcdef1", message="feat: x", author="Dev", date="2026-12-01")]

    with patch.object(config, "MOCK_AI", True):
        ping = llm.check_ollama_reachable()
        assert ping.reachable is True

        with pytest.raises(OllamaCallError) as excinfo:
            llm.generate_commit_message(diff)
        assert "500" in str(excinfo.value)

        with pytest.raises(OllamaCallError) as excinfo_rn:
            release_notes.generate_release_notes(commits, "v1.0.0", "v1.1.0")
        assert "500" in str(excinfo_rn.value)

    entries = _read_trace_lines(trace_path)
    assert [e["status"] for e in entries] == [200, 500, 500]


def test_mock_ai_scenario_malformed_once_retries_all_modules(monkeypatch, tmp_path):
    """MOCK_AI_SCENARIO=malformed_once prouve le retry unique sur les 4 modules."""
    monkeypatch.setattr(urllib.request, "urlopen", _forbid_network)
    trace_path = tmp_path / "trace_malformed_once.jsonl"
    monkeypatch.setenv("MOCK_AI_TRACE_FILE", str(trace_path))
    monkeypatch.setenv("MOCK_AI_SCENARIO", "malformed_once")

    diff = [DiffFile(path="a.py", status="M", added=1, removed=0, patch="+ x = 1")]
    commits = [CommitInfo(sha="abcdef1", message="feat: x", author="Dev", date="2026-12-01")]
    conflict = ConflictSection(file_path="app.py", ours="x = 1", theirs="x = 2")

    with patch.object(config, "MOCK_AI", True):
        with patch.object(llm, "call_chat_json", wraps=llm.call_chat_json) as spy_commit:
            msg = llm.generate_commit_message(diff)
        assert spy_commit.call_count == 2
        assert msg.type == "feat"

        with patch.object(llm, "call_chat_json", wraps=llm.call_chat_json) as spy_rn:
            md = release_notes.generate_release_notes(commits, "v1.0.0", "v1.1.0")
        assert spy_rn.call_count == 2
        assert "Release Notes" in md

        with patch.object(llm, "call_chat_json", wraps=llm.call_chat_json) as spy_vision:
            desc = vision.describe_image_change("img.png", "A", b"\x89PNG")
        assert spy_vision.call_count == 2
        assert "[mock]" in desc

        with patch.object(llm, "call_chat_json", wraps=llm.call_chat_json) as spy_conflict:
            res = conflict_resolver.suggest_conflict_resolution(conflict)
        assert spy_conflict.call_count == 2
        assert res.resolved_code == "x = 1"

    entries = _read_trace_lines(trace_path)
    assert len(entries) == 8


def test_mock_ai_scenario_malformed_always_fails_after_retry(monkeypatch):
    """MOCK_AI_SCENARIO=malformed_always lève l'erreur dédiée après épuisement du retry."""
    monkeypatch.setattr(urllib.request, "urlopen", _forbid_network)
    monkeypatch.setenv("MOCK_AI_SCENARIO", "malformed_always")

    diff = [DiffFile(path="a.py", status="M", added=1, removed=0, patch="+ x = 1")]
    commits = [CommitInfo(sha="abcdef1", message="feat: x", author="Dev", date="2026-12-01")]
    conflict = ConflictSection(file_path="app.py", ours="x = 1", theirs="x = 2")

    with patch.object(config, "MOCK_AI", True):
        with pytest.raises(CommitMessageValidationError):
            llm.generate_commit_message(diff)
        with pytest.raises(ReleaseNotesError):
            release_notes.generate_release_notes(commits, "v1.0.0", "v1.1.0")
        with pytest.raises(ImageDescriptionError):
            vision.describe_image_change("img.png", "A", b"\x89PNG")
        with pytest.raises(ConflictResolutionError):
            conflict_resolver.suggest_conflict_resolution(conflict)


def test_mock_ai_scenario_invalid_schema_once_retries_all_modules(monkeypatch):
    """MOCK_AI_SCENARIO=invalid_schema_once déclenche _validate() puis réussit au retry."""
    monkeypatch.setattr(urllib.request, "urlopen", _forbid_network)
    monkeypatch.setenv("MOCK_AI_SCENARIO", "invalid_schema_once")

    diff = [DiffFile(path="a.py", status="M", added=1, removed=0, patch="+ x = 1")]
    commits = [CommitInfo(sha="abcdef1", message="feat: x", author="Dev", date="2026-12-01")]
    conflict = ConflictSection(file_path="app.py", ours="x = 1", theirs="x = 2")

    with patch.object(config, "MOCK_AI", True):
        with patch.object(llm, "call_chat_json", wraps=llm.call_chat_json) as spy_commit:
            msg = llm.generate_commit_message(diff)
        assert spy_commit.call_count == 2
        assert msg.subject == "commit mocker pour test hors ligne"

        with patch.object(llm, "call_chat_json", wraps=llm.call_chat_json) as spy_rn:
            md = release_notes.generate_release_notes(commits, "v1.0.0", "v1.1.0")
        assert spy_rn.call_count == 2
        assert "Release Notes" in md

        with patch.object(llm, "call_chat_json", wraps=llm.call_chat_json) as spy_vision:
            desc = vision.describe_image_change("img.png", "A", b"\x89PNG")
        assert spy_vision.call_count == 2
        assert "[mock]" in desc

        with patch.object(llm, "call_chat_json", wraps=llm.call_chat_json) as spy_conflict:
            res = conflict_resolver.suggest_conflict_resolution(conflict)
        assert spy_conflict.call_count == 2
        assert res.resolved_code == "x = 1"


def test_mock_ai_scenario_incomplete_done_raises(monkeypatch):
    """MOCK_AI_SCENARIO=incomplete_done doit rejeter explicitement une réponse tronquée."""
    monkeypatch.setattr(urllib.request, "urlopen", _forbid_network)
    monkeypatch.setenv("MOCK_AI_SCENARIO", "incomplete_done")

    diff = [DiffFile(path="a.py", status="M", added=1, removed=0, patch="+ x = 1")]

    with patch.object(config, "MOCK_AI", True):
        with pytest.raises(OllamaCallError) as excinfo:
            llm.generate_commit_message(diff)
        assert "incomplète" in str(excinfo.value)


def test_mock_ai_contextual_responses_commit_and_release_notes(monkeypatch):
    """MOCK_AI_CONTEXTUAL_RESPONSES=true contextualise le sujet/corps et les release notes."""
    monkeypatch.setattr(urllib.request, "urlopen", _forbid_network)
    monkeypatch.setenv("MOCK_AI_CONTEXTUAL_RESPONSES", "true")

    diff = [
        DiffFile(path="src/auth/login_handler_with_a_very_long_filename.py", status="M", added=10, removed=2, patch="+ pass"),
        DiffFile(path="docs/architecture_overview_document.pdf", status="A", added=0, removed=0, is_binary=True, patch=""),
        DiffFile(path="test/test_auth_integration.py", status="M", added=5, removed=0, patch="+ assert True"),
    ]
    commits = [
        CommitInfo(sha="111aaaa", message="feat(cli): ajout du mode trace", author="Dev", date="2026-12-01"),
        CommitInfo(sha="222bbbb", message="fix(bridge): corrige le timeout", author="Dev", date="2026-12-02"),
    ]

    with patch.object(config, "MOCK_AI", True):
        msg = llm.generate_commit_message(diff, feedback="Tester la contextualisation")
        md = release_notes.generate_release_notes(commits, "v1.2.0", "v1.3.0")

    assert len(msg.subject) <= 72
    assert not msg.subject.rstrip().endswith(".")
    assert llm._validate({"type": msg.type, "subject": msg.subject, "scope": msg.scope, "body": msg.body}) is None
    assert "login_handler" in msg.subject
    assert "docs/architecture_overview_document.pdf" in (msg.body or "")
    assert "Tester la contextualisation" in (msg.body or "")

    assert "# Release Notes (v1.2.0 ➔ v1.3.0)" in md
    assert "## Changements" in md
    assert "- [111aaaa] feat(cli): ajout du mode trace" in md
    assert "- [222bbbb] fix(bridge): corrige le timeout" in md


def test_mock_llm_edge_cases_and_fallbacks(monkeypatch):
    """Couvre les replis internes de mock_llm.py (URL str, scénario inconnu, JSON non-objet, schémas inconnus)."""
    from git_commit_release_notes_generator.ollama_client import mock_llm

    # Appel avec URL en str brut + scénario inconnu -> repli sur 'normal'
    monkeypatch.setenv("MOCK_AI_SCENARIO", "scenario_inexistant")
    with mock_llm.mock_ollama_urlopen("http://localhost:11434/api/version") as resp:
        assert json.loads(resp.read().decode("utf-8"))["version"] == "0.6.0-mock"

    # POST /api/chat avec tableau JSON [] au lieu d'objet {} -> 400
    req_list = urllib.request.Request("http://localhost:11434/api/chat", data=b"[]", method="POST")
    with pytest.raises(urllib.error.HTTPError) as excinfo:
        mock_llm.mock_ollama_urlopen(req_list)
    assert excinfo.value.code == 400

    # Extracteurs et constructeurs sur entrées atypiques
    assert mock_llm._extract_diff_files([{"role": "user", "content": "Fichier:  (x)"}]) == []
    assert mock_llm._extract_release_tags([{"role": "user", "content": "aucun tag"}]) == ("v0.1.0", "HEAD")
    assert mock_llm._extract_conflict_ours([{"role": "user", "content": 'Version "ours" (notre branche) :\ncode\n'}]) == "code\n"
    assert mock_llm._extract_conflict_ours([{"role": "user", "content": "autre"}]) == ""
    assert mock_llm._extract_vision_info([{"role": "user", "content": "sans image"}]) == ("image.png", False)
    assert mock_llm._build_contextual_subject(["a" * 80])[:72]
    assert mock_llm._build_chat_content([], {"properties": {"inconnu": {"type": "string"}}}) == {}
    assert mock_llm._build_invalid_schema_content({"properties": {"inconnu": {"type": "string"}}}) == {}

    # Trace sur messages malformés (non-liste ou élément non-dict)
    fields_bad_msgs = mock_llm._build_chat_trace_fields({"messages": "pas-une-liste"})
    assert fields_bad_msgs["message_count"] == 0
    fields_non_dict = mock_llm._build_chat_trace_fields({"messages": ["not-a-dict"]})
    assert fields_non_dict["message_count"] == 1


def test_mock_generation_populates_metrics_and_streams(monkeypatch):
    """En mode MOCK_AI, generate_commit_message et le flux --stream exposent des métriques cohérentes."""
    monkeypatch.setattr(urllib.request, "urlopen", _forbid_network)
    diff = [DiffFile(path="src/cli/main.go", status="M", added=12, removed=2, patch="+ func stream() {}")]
    monkeypatch.setattr(llm, "_MOCK_STREAM_DELAY_S", 0.0)
    events = []

    with patch.object(config, "MOCK_AI", True):
        with llm.track_generation(on_progress=events.append, stream=True):
            msg = llm.generate_commit_message(diff)

    assert msg.metrics is not None
    assert msg.metrics.model == "mock-ia"
    assert msg.metrics.prompt_tokens > 0
    assert msg.metrics.completion_tokens > 0
    assert msg.metrics.total_tokens == msg.metrics.prompt_tokens + msg.metrics.completion_tokens
    assert len(events) >= 4
    assert any(e["phase"] == "thinking" for e in events)
    assert any(e["phase"] == "generating" for e in events)
    assert events[-1]["prompt_estimated"] is False

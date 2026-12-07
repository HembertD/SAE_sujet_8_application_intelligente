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

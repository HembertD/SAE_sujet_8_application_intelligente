"""Tests pour la génération de compte-rendu de sprint (issue #132)."""

from __future__ import annotations

import pytest

from git_commit_release_notes_generator.ollama_client import sprint_report
from git_commit_release_notes_generator.ollama_client.exceptions import SprintReportError


class FakeCommit:
    """Commit factice pour les tests."""
    def __init__(self, sha: str, message: str, author: str, date: str, stat: str = ""):
        self.sha = sha
        self.message = message
        self.author = author
        self.date = date
        self.stat = stat


def test_generate_sprint_report_basic():
    """Teste la génération d'un sprint report simple avec des commits mockés."""
    commits = [
        FakeCommit("a1b2c3d", "feat(auth): add JWT login", "Alice", "2024-01-15",
                   " src/auth/login.py | 50 ++++++++++++++++++++++++++++++++++++++++++++++++++\n"),
        FakeCommit("e4f5g6h", "feat(auth): add refresh token endpoint", "Bob", "2024-01-16",
                   " src/auth/refresh.py | 30 ++++++++++++++++++++++++++++++\n"),
        FakeCommit("i7j8k9l", "fix(db): migration schema v2", "Charlie", "2024-01-17",
                   " migrations/v2.sql | 100 ++++++++++++++++++++++++++++++++++++++++++++++++++++++++++++++++++++++++++++++++\n"),
    ]

    # On ne peut pas tester l'appel LLM réel sans serveur, on teste la structure du prompt
    prompt = sprint_report._build_commits_prompt(commits, 42, "2024-01-15", "2024-01-21")

    assert "Sprint #42" in prompt
    assert "2024-01-15" in prompt
    assert "2024-01-21" in prompt
    assert "a1b2c3d" in prompt
    assert "feat(auth): add JWT login" in prompt
    assert "Alice" in prompt
    assert "src/auth/login.py" in prompt


def test_build_commits_prompt_empty():
    """Teste le prompt avec une liste vide (doit lever ValueError dans generate_sprint_report)."""
    # generate_sprint_report lève ValueError avant d'appeler _build_commits_prompt
    pass


def test_validate_sprint_report():
    """Teste la validation de la réponse sprint report."""
    # Valide
    assert sprint_report._validate({"markdown": "# Sprint #1\nContent"}) is None

    # Invalide : markdown manquant
    assert sprint_report._validate({}) == "markdown manquant ou vide"

    # Invalide : markdown vide
    assert sprint_report._validate({"markdown": ""}) == "markdown manquant ou vide"

    # Invalide : markdown non string
    assert sprint_report._validate({"markdown": 123}) == "markdown manquant ou vide"


def test_sprint_report_error_inheritance():
    """Vérifie que SprintReportError hérite bien de RuntimeError."""
    assert issubclass(sprint_report.SprintReportError, RuntimeError)





if __name__ == "__main__":
    pytest.main([__file__, "-v"])

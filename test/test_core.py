"""Tests unitaires pour le point d'entrée service/core.py.

Vérifie que les 9 actions requises par le contrat Go / Python fonctionnent
correctement et retournent du JSON strict.
"""
from __future__ import annotations

import json
import subprocess
import sys
import urllib.error
from pathlib import Path
from unittest.mock import patch

import pytest

ROOT = Path(__file__).resolve().parent.parent

from git import Repo
from git_commit_release_notes_generator.models import CommitMessage, ConflictResolution, DiffFile
from git_commit_release_notes_generator.ollama_client.exceptions import ConflictResolutionError
from git_commit_release_notes_generator.service.git_wrapper import CommitInfo, ImageChange
import git_commit_release_notes_generator.service.core as core
from git_commit_release_notes_generator.service.core import (
    action_apply_commit,
    action_diff,
    action_generate_commit,
    action_ping_ollama,
    action_push,
    action_release_notes,
    action_save_config,
    action_stage_all,
    action_status,
)


class _FakeHTTPResponse:
    def __init__(self, data: dict | bytes):
        if isinstance(data, dict):
            self._body = json.dumps(data).encode("utf-8")
        else:
            self._body = data

    def read(self):
        return self._body

    def __enter__(self):
        return self

    def __exit__(self, *exc):
        return False


def test_action_status_on_valid_repo():
    result = core.action_status(str(ROOT))
    assert result["is_git_repo"] is True
    assert "branch" in result
    assert "repo_path" in result
    assert isinstance(result["staged_count"], int)
    assert isinstance(result["unstaged_count"], int)


def test_action_status_on_non_git_repo(tmp_path):
    result = core.action_status(str(tmp_path))
    assert result["is_git_repo"] is False
    assert result["staged_count"] == 0
    assert "error" in result


def test_action_diff_structure():
    result = core.action_diff(str(ROOT))
    assert result["success"] is True
    assert "files" in result
    assert "staged_count" in result
    for f in result["files"]:
        assert "path" in f
        assert "status" in f
        assert "binary" in f
        assert "has_secrets_masked" in f
        assert "patch" in f


def test_action_generate_commit_no_staged_files():
    # Sur le dépôt principal où rien n'est staged (ou via mock)
    with patch("git_commit_release_notes_generator.service.core.GitWrapper.get_staged_diff", return_value=[]):
        result = core.action_generate_commit(str(ROOT))
        assert result["success"] is False
        assert "error" in result


def test_action_generate_commit_success():
    fake_diff = [
        DiffFile(path="calc.py", status="M", added=5, removed=1, is_binary=False, patch="+def add(a, b): return a + b")
    ]
    fake_commit = CommitMessage(
        type="feat",
        scope="calc",
        subject="ajout de la fonction addition",
        body="Permet d'effectuer des additions simples.",
    )

    with patch("git_commit_release_notes_generator.service.core.GitWrapper.get_staged_diff", return_value=fake_diff):
        with patch("git_commit_release_notes_generator.service.core.GitWrapper.get_staged_image_changes", return_value=[]):
            with patch("git_commit_release_notes_generator.service.core.check_ollama_reachable", return_value=(True, None)):
                with patch("git_commit_release_notes_generator.service.core.generate_commit_message", return_value=fake_commit):
                    result = core.action_generate_commit(str(ROOT))

                    assert result["success"] is True
                    assert result["type"] == "feat"
                    assert result["scope"] == "calc"
                    assert result["subject"] == "ajout de la fonction addition"
                    assert "raw_formatted" in result
                    assert "feat(calc): ajout de la fonction addition" in result["raw_formatted"]


def test_action_generate_commit_includes_image_description():
    fake_image = ImageChange(path="photo.png", status="A", old_bytes=None, new_bytes=b"\x89PNG...")
    fake_commit = CommitMessage(type="feat", scope="assets", subject="ajout d'une photo", body=None)

    captured_diff_files = {}

    def _fake_generate(diff_files, feedback=""):
        captured_diff_files["value"] = diff_files
        return fake_commit

    staged_binary = [DiffFile(path="photo.png", status="A", added=0, removed=0, is_binary=True, patch="")]

    with patch("git_commit_release_notes_generator.service.core.GitWrapper.get_staged_diff", return_value=staged_binary):
        with patch("git_commit_release_notes_generator.service.core.GitWrapper.get_staged_image_changes", return_value=[fake_image]):
            with patch("git_commit_release_notes_generator.service.core.check_ollama_reachable", return_value=(True, None)):
                with patch("git_commit_release_notes_generator.service.core.describe_image_change", return_value="Un éléphant dans la savane.") as mock_describe:
                    with patch("git_commit_release_notes_generator.service.core.generate_commit_message", side_effect=_fake_generate):
                        result = core.action_generate_commit(str(ROOT))

    assert result["success"] is True
    mock_describe.assert_called_once_with("photo.png", "A", b"\x89PNG...", old_image=None)
    diff_files = captured_diff_files["value"]
    assert len(diff_files) == 1
    assert diff_files[0].is_binary is False
    assert "Un éléphant dans la savane." in diff_files[0].patch


def test_action_generate_commit_keeps_image_as_binary_on_description_failure():
    fake_text_diff = [
        DiffFile(path="calc.py", status="M", added=1, removed=0, is_binary=False, patch="+x=1"),
        DiffFile(path="broken.png", status="A", added=0, removed=0, is_binary=True, patch=""),
    ]
    fake_image = ImageChange(path="broken.png", status="A", old_bytes=None, new_bytes=b"\x89PNG...")
    fake_commit = CommitMessage(type="feat", scope=None, subject="ajout", body=None)

    captured_diff_files = {}

    def _fake_generate(diff_files, feedback=""):
        captured_diff_files["value"] = diff_files
        return fake_commit

    with patch("git_commit_release_notes_generator.service.core.GitWrapper.get_staged_diff", return_value=fake_text_diff):
        with patch("git_commit_release_notes_generator.service.core.GitWrapper.get_staged_image_changes", return_value=[fake_image]):
            with patch("git_commit_release_notes_generator.service.core.check_ollama_reachable", return_value=(True, None)):
                with patch("git_commit_release_notes_generator.service.core.describe_image_change", side_effect=Exception("vision indisponible")):
                    with patch("git_commit_release_notes_generator.service.core.generate_commit_message", side_effect=_fake_generate):
                        result = core.action_generate_commit(str(ROOT))

    assert result["success"] is True
    diff_files = captured_diff_files["value"]
    assert [f.path for f in diff_files] == ["calc.py", "broken.png"]
    assert diff_files[1].is_binary is True


def test_action_generate_commit_accepts_opaque_binary_only():
    """Un .zip seul (ni texte, ni image) doit quand même produire un commit,
    pas l'erreur "aucune modification exploitable" qui bloquait l'utilisateur."""
    staged = [DiffFile(path="archive.zip", status="A", added=0, removed=0, is_binary=True, patch="")]
    fake_commit = CommitMessage(type="chore", scope=None, subject="ajout de l'archive de sauvegarde", body=None)
    captured_diff_files = {}

    def _fake_generate(diff_files, feedback=""):
        captured_diff_files["value"] = diff_files
        return fake_commit

    with patch("git_commit_release_notes_generator.service.core.GitWrapper.get_staged_diff", return_value=staged):
        with patch("git_commit_release_notes_generator.service.core.GitWrapper.get_staged_image_changes", return_value=[]):
            with patch("git_commit_release_notes_generator.service.core.check_ollama_reachable", return_value=(True, None)):
                with patch("git_commit_release_notes_generator.service.core.generate_commit_message", side_effect=_fake_generate):
                    result = core.action_generate_commit(str(ROOT))

    assert result["success"] is True
    assert captured_diff_files["value"][0].path == "archive.zip"


def test_action_generate_commit_ollama_unreachable():
    """Vérifie que la génération échoue immédiatement si le serveur Ollama est injoignable."""
    fake_diff = [
        DiffFile(path="calc.py", status="M", added=5, removed=1, is_binary=False, patch="+def add(a, b): return a + b")
    ]
    unreachable_msg = "Serveur Ollama non joignable à http://localhost:11434 : connection refused"

    with patch("git_commit_release_notes_generator.service.core.GitWrapper.get_staged_diff", return_value=fake_diff):
        with patch("git_commit_release_notes_generator.service.core.check_ollama_reachable", return_value=(False, unreachable_msg)):
            with patch("git_commit_release_notes_generator.service.core.generate_commit_message") as mock_generate:
                result = core.action_generate_commit(str(ROOT))

                assert result["success"] is False
                assert "error" in result
                assert "non joignable" in result["error"]
                mock_generate.assert_not_called()


def test_action_generate_commit_network_error_fails_fast():
    """Vérifie le comportement quand le ping Ollama échoue au niveau réseau (urllib)."""
    fake_diff = [
        DiffFile(path="calc.py", status="M", added=5, removed=1, is_binary=False, patch="+def add(a, b): return a + b")
    ]
    with patch("git_commit_release_notes_generator.service.core.GitWrapper.get_staged_diff", return_value=fake_diff):
        with patch("urllib.request.urlopen", side_effect=urllib.error.URLError("connection refused")):
            with patch("git_commit_release_notes_generator.service.core.generate_commit_message") as mock_generate:
                result = core.action_generate_commit(str(ROOT))

                assert result["success"] is False
                assert "error" in result
                assert "non joignable" in result["error"]
                mock_generate.assert_not_called()



def test_action_apply_commit_validation():
    # Message vide
    result = core.action_apply_commit(str(ROOT), message="")
    assert result["success"] is False
    assert "vide" in result["error"]


def test_action_apply_commit_success():
    with patch("git_commit_release_notes_generator.service.core.GitWrapper.commit", return_value="abc1234"):
        result = core.action_apply_commit(str(ROOT), message="feat: test commit")
        assert result["success"] is True
        assert result["sha"] == "abc1234"


def test_action_push_no_remote(tmp_path):
    # Dépôt temporaire sans remote
    r = Repo.init(tmp_path)
    result = core.action_push(str(tmp_path))
    assert result["success"] is False
    assert "remote" in result["error"].lower()


def test_action_release_notes_success():
    mock_commits = [
        CommitInfo(sha="1a2b3c4", message="feat(auth): ajout du login OAuth2", author="Maxence", date="2026-09-22"),
    ]
    fake_markdown = "# Release Notes (v0.1.0 ➔ v1.0.0)\n\n### 🚀 Nouveautés (Features)\n- login OAuth2\n"

    with patch("git_commit_release_notes_generator.service.core.GitWrapper.get_commits_between_tags", return_value=mock_commits):
        with patch("git_commit_release_notes_generator.service.core.check_ollama_reachable", return_value=(True, None)):
            with patch("git_commit_release_notes_generator.service.core.generate_release_notes", return_value=fake_markdown):
                result = core.action_release_notes(str(ROOT), from_tag="v0.1.0", to_tag="v1.0.0")

                assert result["success"] is True
                assert result["commit_count"] == 1
                assert result["markdown"] == fake_markdown


def test_action_release_notes_fails_honestly_when_llm_call_errors():
    """Un échec LLM (timeout, réponse invalide après retry...) doit remonter
    comme une erreur explicite (success=False), jamais comme un succès
    silencieusement rempli par un tri Regex statique présenté comme sortie
    du modèle (cf. bug_relase_note.md)."""
    mock_commits = [
        CommitInfo(sha="1a2b3c4", message="feat(auth): ajout du login OAuth2", author="Maxence", date="2026-09-22"),
        CommitInfo(sha="5d6e7f8", message="fix: correction du bug de division par zéro", author="Dorian", date="2026-09-22"),
        CommitInfo(sha="9g0h1i2", message="docs: mise à jour du guide d'architecture", author="Enzo", date="2026-09-22"),
    ]

    with patch("git_commit_release_notes_generator.service.core.GitWrapper.get_commits_between_tags", return_value=mock_commits):
        with patch("git_commit_release_notes_generator.service.core.check_ollama_reachable", return_value=(True, None)):
            with patch("urllib.request.urlopen", side_effect=Exception("Ollama chat error")):
                result = core.action_release_notes(str(ROOT), from_tag="v0.1.0", to_tag="v1.0.0")

                assert result["success"] is False
                assert result["from_tag"] == "v0.1.0"
                assert result["to_tag"] == "v1.0.0"
                assert result["commit_count"] == 3
                assert result["markdown"] == ""
                assert "Ollama chat error" in result["error"]


def test_action_release_notes_ollama_unreachable():
    """Vérifie que la génération des release notes échoue immédiatement si Ollama est injoignable."""
    mock_commits = [
        CommitInfo(sha="1a2b3c4", message="feat(auth): ajout du login OAuth2", author="Maxence", date="2026-09-22"),
    ]
    unreachable_msg = "Serveur Ollama non joignable à http://localhost:11434 : connection refused"

    with patch("git_commit_release_notes_generator.service.core.GitWrapper.get_commits_between_tags", return_value=mock_commits):
        with patch("git_commit_release_notes_generator.service.core.check_ollama_reachable", return_value=(False, unreachable_msg)):
            result = core.action_release_notes(str(ROOT), from_tag="v0.1.0", to_tag="v1.0.0")

            assert result["success"] is False
            assert "error" in result
            assert "non joignable" in result["error"]
            assert result["markdown"] == ""


def test_action_release_notes_empty():
    with patch("git_commit_release_notes_generator.service.core.GitWrapper.get_commits_between_tags", return_value=[]):
        result = core.action_release_notes(str(ROOT), from_tag="v1.0.0", to_tag="v1.0.0")
        assert result["success"] is True
        assert result["commit_count"] == 0
        assert "Aucun commit trouvé" in result["markdown"]


def test_unknown_action_exits_zero_with_error_json():
    """Le process doit sortir en code 0 : le Go ignore stdout si le code != 0,
    donc l'erreur "action inconnue" ne doit jamais faire echouer le process."""
    result = subprocess.run(
        [sys.executable, "-m", "git_commit_release_notes_generator.service.core", "--action", "bogus"],
        cwd=str(ROOT / "src"),
        capture_output=True,
        text=True,
    )

    assert result.returncode == 0
    payload = json.loads(result.stdout)
    assert payload["success"] is False
    assert "bogus" in payload["error"]


def test_stdout_is_utf8_even_when_piped():
    """Le Go lit stdout en UTF-8 : sous Windows, un pipe est en cp1252 par défaut
    et les accents arrivaient en "�" dans l'interface."""
    result = subprocess.run(
        [sys.executable, "-m", "git_commit_release_notes_generator.service.core", "--action", "résumé"],
        cwd=str(ROOT / "src"),
        capture_output=True,
    )

    payload = json.loads(result.stdout.decode("utf-8"))
    assert "résumé" in payload["error"]


def _git(repo: Path, *args: str) -> None:
    subprocess.run(["git", *args], cwd=repo, check=True, capture_output=True)


def _make_merge_conflict(tmp_path: Path) -> Path:
    """Dépôt réel en plein merge, avec une section de conflit dans calc.py."""
    repo = tmp_path / "repo"
    repo.mkdir()
    _git(repo, "init", "-b", "main")
    _git(repo, "config", "user.email", "t@t.t")
    _git(repo, "config", "user.name", "T")
    _git(repo, "config", "core.autocrlf", "false")
    (repo / "calc.py").write_bytes(b"def total(a, b):\n    return a + b\n")
    _git(repo, "add", "-A")
    _git(repo, "commit", "-m", "base")
    _git(repo, "switch", "-c", "feature")
    (repo / "calc.py").write_bytes(b"def total(a, b):\n    return round(a + b, 2)\n")
    _git(repo, "commit", "-am", "feature")
    _git(repo, "switch", "main")
    (repo / "calc.py").write_bytes(b"def total(a, b):\n    return int(a) + int(b)\n")
    _git(repo, "commit", "-am", "main")
    subprocess.run(["git", "merge", "feature"], cwd=repo, capture_output=True)
    return repo


def _fake_resolution(section):
    return ConflictResolution(resolved_code="    return int(round(a + b, 2))", explanation="Combine les deux côtés.")


def test_action_list_conflicts_reports_conflicted_file(tmp_path):
    repo = _make_merge_conflict(tmp_path)

    result = core.action_list_conflicts(str(repo))

    assert result["success"] is True
    assert result["operation"] == "merge"
    assert result["in_progress"] is True
    assert result["conflicts"] == [{
        "path": "calc.py",
        "conflict_type": "both_modified",
        "resolution_supported": True,
        "is_binary": False,
        "reason": "",
        "section_count": 1,
    }]


def test_action_list_conflicts_without_merge_is_empty(tmp_path):
    repo = tmp_path / "repo"
    repo.mkdir()
    _git(repo, "init")

    result = core.action_list_conflicts(str(repo))

    assert result["success"] is True
    assert result["conflicts"] == []


def test_action_resolve_conflict_proposes_without_writing(tmp_path):
    repo = _make_merge_conflict(tmp_path)
    before = (repo / "calc.py").read_bytes()

    with patch("git_commit_release_notes_generator.service.core.check_ollama_reachable", return_value=(True, None)):
        with patch("git_commit_release_notes_generator.service.core.suggest_conflict_resolution", side_effect=_fake_resolution):
            result = core.action_resolve_conflict(str(repo), file_path="calc.py")

    assert result["success"] is True
    assert result["resolved_full_content"] == "def total(a, b):\n    return int(round(a + b, 2))\n"
    section = result["sections"][0]
    assert "int(a) + int(b)" in section["ours"]
    assert "round(a + b, 2)" in section["theirs"]
    assert section["explanation"] == "Combine les deux côtés."
    assert (repo / "calc.py").read_bytes() == before


def test_action_resolve_conflict_streams_progress_and_returns_metrics(tmp_path):
    """Avec stream_callback, la résolution émet sa progression et ses métriques (#112)."""
    from git_commit_release_notes_generator import config

    repo = _make_merge_conflict(tmp_path)
    events: list[dict] = []

    with patch.object(config, "MOCK_AI", True):
        result = core.action_resolve_conflict(str(repo), file_path="calc.py", stream_callback=events.append)

    assert result["success"] is True
    assert result["metrics"]["total_tokens"] > 0
    assert result["metrics"]["duration_ms"] > 0
    progress = [e for e in events if e.get("event") == "progress"]
    assert progress, "aucun événement de progression émis"
    assert any("Section 1/1 de calc.py" in (e.get("detail") or "") for e in progress)


def test_action_resolve_conflict_failure_still_returns_metrics(tmp_path):
    repo = _make_merge_conflict(tmp_path)

    with patch("git_commit_release_notes_generator.service.core.check_ollama_reachable", return_value=(True, None)):
        with patch(
            "git_commit_release_notes_generator.service.core.suggest_conflict_resolution",
            side_effect=RuntimeError("panne"),
        ):
            result = core.action_resolve_conflict(str(repo), file_path="calc.py")

    assert result["success"] is False
    assert "Erreur inattendue : panne" in result["error"]
    assert result["metrics"]["duration_ms"] >= 0


def test_action_resolve_conflict_rejects_file_not_in_conflict(tmp_path):
    repo = _make_merge_conflict(tmp_path)

    result = core.action_resolve_conflict(str(repo), file_path="README.md")

    assert result["success"] is False
    assert "n'est pas un fichier en conflit" in result["error"]


def test_action_resolve_conflict_requires_file():
    result = core.action_resolve_conflict(".", file_path="")
    assert result["success"] is False
    assert "--file" in result["error"]


def test_action_resolve_conflict_reports_llm_failure(tmp_path):
    repo = _make_merge_conflict(tmp_path)

    with patch("git_commit_release_notes_generator.service.core.check_ollama_reachable", return_value=(True, None)):
        with patch(
            "git_commit_release_notes_generator.service.core.suggest_conflict_resolution",
            side_effect=ConflictResolutionError("marqueurs restants après retry"),
        ):
            result = core.action_resolve_conflict(str(repo), file_path="calc.py")

    assert result["success"] is False
    assert "marqueurs restants" in result["error"]


def test_action_resolve_conflict_ollama_unreachable(tmp_path):
    repo = _make_merge_conflict(tmp_path)

    with patch("git_commit_release_notes_generator.service.core.check_ollama_reachable", return_value=(False, "Serveur Ollama injoignable")):
        with patch("git_commit_release_notes_generator.service.core.suggest_conflict_resolution") as mock_resolve:
            result = core.action_resolve_conflict(str(repo), file_path="calc.py")

    assert result["success"] is False
    assert "injoignable" in result["error"]
    mock_resolve.assert_not_called()


def test_action_apply_conflict_writes_validated_content(tmp_path):
    repo = _make_merge_conflict(tmp_path)
    content_file = tmp_path / "resolution.txt"
    content_file.write_bytes("def total(a, b):\n    return a + b  # validé\n".encode("utf-8"))

    result = core.action_apply_conflict(str(repo), file_path="calc.py", content_file=str(content_file))

    assert result["success"] is True
    assert (repo / "calc.py").read_bytes() == content_file.read_bytes()
    assert core.action_list_conflicts(str(repo))["conflicts"] == []


def test_action_apply_conflict_requires_parameters(tmp_path):
    assert core.action_apply_conflict(".", file_path="", content_file="x")["success"] is False
    assert core.action_apply_conflict(".", file_path="calc.py", content_file="")["success"] is False
    missing = core.action_apply_conflict(".", file_path="calc.py", content_file=str(tmp_path / "absent.txt"))
    assert missing["success"] is False
    assert "Impossible de lire" in missing["error"]


def test_action_save_config():
    result = core.action_save_config("http://localhost:11434", "gemma4:12b", "60")
    assert result["success"] is True
    assert "message" in result


def test_action_ping_ollama_reachable():
    fake_tags = {
        "models": [
            {"name": "gemma4:12b"},
            {"name": "mistral:latest"},
        ]
    }

    responses = [
        _FakeHTTPResponse({"version": "0.1.30"}),
        _FakeHTTPResponse(fake_tags),
    ]

    with patch("urllib.request.urlopen", side_effect=lambda *a, **k: responses.pop(0)):
        result = core.action_ping_ollama()
        assert result["success"] is True
        assert result["reachable"] is True
        assert "gemma4:12b" in result["installed_models"]
        assert "mistral:latest" in result["installed_models"]


def test_action_ping_ollama_unreachable():
    with patch("urllib.request.urlopen", side_effect=Exception("Connection refused")):
        result = core.action_ping_ollama()
        assert result["success"] is True
        assert result["reachable"] is False
        assert result["installed_models"] == []
        assert "error" in result


def test_action_check_env():
    result = core.action_check_env()
    assert result["success"] is True
    assert "version" in result
    assert "executable" in result
    assert result["status"] == "ready"


def test_action_commits_success():
    mock_commits = [
        CommitInfo(sha="02b90a2", message="fix(cli): fiabiliser la saisie", author="Maxence", date="2026-10-16", tag="HEAD"),
        CommitInfo(sha="76f5c21", message="feat(cli): masquer le bouton", author="Maxence", date="2026-10-16"),
    ]
    with patch("git_commit_release_notes_generator.service.core.GitWrapper.get_recent_commits", return_value=mock_commits):
        result = core.action_commits(str(ROOT), limit=10)
        assert result["success"] is True
        assert len(result["commits"]) == 2
        assert result["commits"][0]["sha"] == "02b90a2"
        assert result["commits"][0]["tag"] == "HEAD"
        assert result["commits"][1]["sha"] == "76f5c21"


def test_action_commits_error():
    with patch("git_commit_release_notes_generator.service.core.GitWrapper.get_recent_commits", side_effect=Exception("Git repository unreadable")):
        result = core.action_commits(str(ROOT))
        assert result["success"] is False
        assert "Git repository unreadable" in result["error"]
        assert result["commits"] == []


def test_action_status_detached_head_unborn_and_diff_errors(tmp_path):
    # Dépôt vide (HEAD invalide) : active_branch.name vaut master par défaut,
    # puis on vérifie le repli "HEAD" si active_branch lève TypeError/Exception.
    empty_repo = tmp_path / "empty_repo"
    Repo.init(empty_repo)
    st_empty = core.action_status(str(empty_repo))
    assert st_empty["is_git_repo"] is True
    assert st_empty["branch"]

    # Detached HEAD
    detached_repo = tmp_path / "detached"
    repo = Repo.init(detached_repo)
    repo.config_writer().set_value("user", "name", "T").set_value("user", "email", "t@t.fr").set_value("commit", "gpgsign", "false").release()
    (detached_repo / "a.txt").write_text("hi\n", encoding="utf-8")
    repo.index.add(["a.txt"])
    c = repo.index.commit("init")
    repo.git.checkout("--detach", c.hexsha)
    st_det = core.action_status(str(detached_repo))
    assert st_det["branch"] == c.hexsha[:7]

    # Branches TypeError (HEAD invalide) / Exception sur active_branch et erreurs git.diff
    class _BrokenGit:
        def diff(self, *_a, **_k):
            raise RuntimeError("diff broken")

    class _RaiseTypeErrorBranch:
        @property
        def name(self):
            raise TypeError("detached")

    class _RaiseRuntimeBranch:
        @property
        def name(self):
            raise RuntimeError("branch error")

    with patch.object(core, "GitWrapper") as mock_gw:
        mock_gw.return_value.repo.working_tree_dir = str(detached_repo)
        mock_gw.return_value.repo.git_dir = str(detached_repo / ".git")
        mock_gw.return_value.repo.active_branch = _RaiseTypeErrorBranch()
        mock_gw.return_value.repo.head.is_valid.return_value = False
        mock_gw.return_value.repo.git = _BrokenGit()
        mock_gw.return_value.repo.untracked_files = []
        st_err = core.action_status(str(detached_repo))
        assert st_err["branch"] == "HEAD"
        assert st_err["staged_count"] == 0
        assert st_err["unstaged_count"] == 0

        mock_gw.return_value.repo.active_branch = _RaiseRuntimeBranch()
        st_err2 = core.action_status(str(detached_repo))
        assert st_err2["branch"] == "HEAD"


def test_core_error_paths_on_non_git_and_exceptions(tmp_path):
    non_git = str(tmp_path / "not_a_repo")
    (tmp_path / "not_a_repo").mkdir()

    assert core.action_diff(non_git)["success"] is False
    assert core.action_stage_all(non_git)["success"] is False
    assert core.action_generate_commit(non_git)["success"] is False
    assert core.action_apply_commit(non_git, "feat: msg")["success"] is False
    assert core.action_list_conflicts(non_git)["success"] is False
    assert core.action_resolve_conflict(non_git, file_path="a.py")["success"] is False

    # action_generate_commit avec image absente de diff_files + exception inattendue
    fake_diff = [DiffFile(path="code.py", status="M", added=1, removed=0, patch="+x")]
    extra_img = ImageChange(path="absent.png", status="A", old_bytes=None, new_bytes=b"\x89PNG")
    with patch("git_commit_release_notes_generator.service.core.GitWrapper.get_staged_diff", return_value=fake_diff):
        with patch("git_commit_release_notes_generator.service.core.GitWrapper.get_staged_image_changes", return_value=[extra_img]):
            with patch("git_commit_release_notes_generator.service.core.check_ollama_reachable", return_value=(True, None)):
                with patch("git_commit_release_notes_generator.service.core.describe_image_change", return_value="img desc"):
                    with patch("git_commit_release_notes_generator.service.core.generate_commit_message", return_value=CommitMessage("feat", None, "ok", None)) as spy_gen:
                        res = core.action_generate_commit(str(ROOT))
                        assert res["success"] is True
                        assert any(df.path == "absent.png" for df in spy_gen.call_args.args[0])

                    with patch("git_commit_release_notes_generator.service.core.generate_commit_message", side_effect=RuntimeError("boom")):
                        res_boom = core.action_generate_commit(str(ROOT))
                        assert res_boom["success"] is False
                        assert "boom" in res_boom["error"]


def test_action_push_success_and_failure_with_bare_remote(tmp_path):
    bare = tmp_path / "remote.git"
    Repo.init(bare, bare=True)
    local_dir = tmp_path / "local"
    local = Repo.init(local_dir)
    local.config_writer().set_value("user", "name", "T").set_value("user", "email", "t@t.fr").set_value("commit", "gpgsign", "false").release()
    (local_dir / "f.txt").write_text("1\n", encoding="utf-8")
    local.index.add(["f.txt"])
    local.index.commit("init")
    local.create_remote("origin", str(bare))
    branch = local.active_branch.name
    local.git.push("-u", "origin", branch)

    (local_dir / "f.txt").write_text("2\n", encoding="utf-8")
    local.index.add(["f.txt"])
    local.index.commit("second")
    ok_res = core.action_push(str(local_dir))
    assert ok_res["success"] is True

    # Force l'échec du push (remote invalide)
    local.remotes.origin.set_url(str(tmp_path / "missing_remote.git"))
    err_res = core.action_push(str(local_dir))
    assert err_res["success"] is False
    assert "git push" in err_res["error"]


def test_action_release_notes_default_tags_and_conflict_edge_cases(tmp_path):
    with patch("git_commit_release_notes_generator.service.core.GitWrapper.get_commits_between_tags", return_value=[]):
        rn = core.action_release_notes(str(ROOT), from_tag="", to_tag="")
        assert rn["success"] is True
        assert rn["from_tag"] == "v0.1.0"
        assert rn["to_tag"] == "HEAD"

    # action_resolve_conflict sur conflit tronqué et erreur inattendue
    from git_commit_release_notes_generator.models import ConflictFile, ConflictSection

    repo = _make_merge_conflict(tmp_path)
    trunc_cf = ConflictFile(
        path="calc.py",
        conflict_type="both_modified",
        resolution_supported=True,
        truncated=True,
        sections=[ConflictSection(file_path="calc.py", ours="a", theirs="b")],
    )
    with patch("git_commit_release_notes_generator.service.core.GitWrapper.get_conflict_files", return_value=[trunc_cf]):
        res_trunc = core.action_resolve_conflict(str(repo), file_path="calc.py")
        assert res_trunc["success"] is False
        assert "volumineux" in res_trunc["error"]

    with patch("git_commit_release_notes_generator.service.core.check_ollama_reachable", return_value=(True, None)):
        with patch("git_commit_release_notes_generator.service.core.suggest_conflict_resolution", side_effect=RuntimeError("unexpected")):
            res_unexp = core.action_resolve_conflict(str(repo), file_path="calc.py")
            assert res_unexp["success"] is False
            assert "unexpected" in res_unexp["error"]

    # action_apply_conflict sur fichier non en conflit
    res_file = tmp_path / "res.txt"
    res_file.write_text("clean\n", encoding="utf-8")
    res_apply_err = core.action_apply_conflict(str(repo), file_path="README.md", content_file=str(res_file))
    assert res_apply_err["success"] is False


def test_core_main_unknown_action_and_uncaught_exception(monkeypatch, capsys):
    monkeypatch.setattr(sys, "argv", ["core.py", "--action", "action-bidon"])
    core.main()
    out_unknown = json.loads(capsys.readouterr().out.strip())
    assert out_unknown["success"] is False
    assert "action inconnue" in out_unknown["error"]

    monkeypatch.setattr(sys, "argv", ["core.py", "--action", "check-env"])
    with patch.object(core, "action_check_env", side_effect=RuntimeError("crash main")):
        core.main()
    out_crash = json.loads(capsys.readouterr().out.strip())
    assert out_crash["success"] is False
    assert "crash main" in out_crash["error"]


def test_action_generate_commit_includes_metrics():
    fake_diff = [
        DiffFile(path="calc.py", status="M", added=5, removed=1, is_binary=False, patch="+def add(a, b): return a + b")
    ]
    fake_commit = CommitMessage(
        type="feat",
        scope="calc",
        subject="ajout de la fonction addition",
        body="Permet d'effectuer des additions simples.",
    )

    with patch("git_commit_release_notes_generator.service.core.GitWrapper.get_staged_diff", return_value=fake_diff):
        with patch("git_commit_release_notes_generator.service.core.GitWrapper.get_staged_image_changes", return_value=[]):
            with patch("git_commit_release_notes_generator.service.core.check_ollama_reachable", return_value=(True, None)):
                with patch("git_commit_release_notes_generator.service.core.generate_commit_message", return_value=fake_commit):
                    result = core.action_generate_commit(str(ROOT))

    assert result["success"] is True
    assert "metrics" in result
    assert isinstance(result["metrics"]["duration_ms"], int)
    assert result["metrics"]["duration_ms"] >= 0
    assert "prompt_tokens" in result["metrics"]
    assert "completion_tokens" in result["metrics"]
    assert "total_tokens" in result["metrics"]


def test_core_stream_cli_emits_ndjson_progress_and_result(tmp_path):
    import os

    repo = Repo.init(tmp_path)
    with repo.config_writer() as cw:
        cw.set_value("user", "name", "Test")
        cw.set_value("user", "email", "test@example.com")
    sample = tmp_path / "app.py"
    sample.write_text("print('hello')\n", encoding="utf-8")
    repo.index.add(["app.py"])

    env = dict(os.environ)
    env["MOCK_AI"] = "true"
    env["LLM_PROVIDER"] = "ollama"
    env["GITELLIGENCE_APP_ROOT"] = str(tmp_path)
    env["PYTHONPATH"] = str(ROOT / "src")

    proc = subprocess.run(
        [
            sys.executable,
            "-m",
            "git_commit_release_notes_generator.service.core",
            "--action",
            "generate-commit",
            "--repo",
            str(tmp_path),
            "--stream",
        ],
        cwd=str(ROOT),
        env=env,
        capture_output=True,
        text=True,
    )

    assert proc.returncode == 0
    lines = [json.loads(line) for line in proc.stdout.splitlines() if line.strip()]
    assert len(lines) >= 3
    assert all(ev["event"] == "progress" for ev in lines[:-1])
    assert lines[-1]["event"] == "result"

    data = lines[-1]["data"]
    assert data["success"] is True
    assert data["metrics"]["model"] == "mock-ia"
    assert data["metrics"]["prompt_tokens"] > 0
    assert data["metrics"]["completion_tokens"] > 0
    assert data["metrics"]["total_tokens"] == data["metrics"]["prompt_tokens"] + data["metrics"]["completion_tokens"]
    assert data["metrics"]["duration_ms"] >= 0


# --- Fin de merge : vrai commit de merge, choix d'un côté, annulation, garde-fous ---

def _git_out(repo: Path, *args: str) -> str:
    return subprocess.run(["git", *args], cwd=repo, capture_output=True, text=True).stdout.strip()


def _is_finished_merge(repo: Path) -> bool:
    """Dernier commit à 2 parents, plus de MERGE_HEAD, dépôt propre."""
    parents = _git_out(repo, "log", "-1", "--format=%p").split()
    return len(parents) == 2 and not (repo / ".git" / "MERGE_HEAD").exists() and _git_out(repo, "status", "--porcelain") == ""


def _resolve_with_content(tmp_path: Path, repo: Path, content: bytes) -> None:
    resolution = tmp_path / "resolution.txt"
    resolution.write_bytes(content)
    assert core.action_apply_conflict(str(repo), file_path="calc.py", content_file=str(resolution))["success"] is True


def test_apply_commit_after_resolution_creates_real_merge_commit(tmp_path):
    """Avant : commit à 1 seul parent et MERGE_HEAD laissé en place (merge perdu)."""
    repo = _make_merge_conflict(tmp_path)
    _resolve_with_content(tmp_path, repo, b"def total(a, b):\n    return int(round(a + b, 2))\n")

    result = core.action_apply_commit(str(repo), message="chore(merge): intègre feature")

    assert result["success"] is True
    assert _is_finished_merge(repo)


def test_apply_commit_merge_keeping_our_version_unchanged(tmp_path):
    """Avant : refus "Aucune modification indexée" alors qu'un commit de merge reste nécessaire."""
    repo = _make_merge_conflict(tmp_path)
    _resolve_with_content(tmp_path, repo, b"def total(a, b):\n    return int(a) + int(b)\n")

    result = core.action_apply_commit(str(repo), message="chore(merge): garde main")

    assert result["success"] is True
    assert _is_finished_merge(repo)


def test_apply_commit_refused_while_conflicts_remain(tmp_path):
    repo = _make_merge_conflict(tmp_path)

    result = core.action_apply_commit(str(repo), message="chore(merge): trop tôt")

    assert result["success"] is False
    assert "Conflits non résolus" in result["error"]
    assert (repo / ".git" / "MERGE_HEAD").exists()


def test_stage_all_refused_during_conflict(tmp_path):
    """Avant : git add -A indexait les marqueurs <<<<<<< et Git considérait le conflit résolu."""
    repo = _make_merge_conflict(tmp_path)

    result = core.action_stage_all(str(repo))

    assert result["success"] is False
    assert "calc.py" in result["error"]
    assert core.action_list_conflicts(str(repo))["conflicts"] != []
    assert "<<<<<<<" not in _git_out(repo, "show", ":calc.py")


def test_status_reports_merge_in_progress(tmp_path):
    repo = _make_merge_conflict(tmp_path)

    status = core.action_status(str(repo))

    assert status["operation"] == "merge"
    assert status["conflict_count"] == 1
    assert status["staged_count"] == 0
    assert status["merge_message"] == "Merge branch 'feature'"
    assert core.action_list_conflicts(str(repo))["merge_message"] == "Merge branch 'feature'"


def test_status_without_operation(tmp_path):
    repo = tmp_path / "repo"
    repo.mkdir()
    _git(repo, "init", "-b", "main")

    status = core.action_status(str(repo))

    assert status["operation"] == "none"
    assert status["conflict_count"] == 0
    assert status["merge_message"] == ""


@pytest.mark.parametrize("side, expected", [
    ("ours", b"def total(a, b):\n    return int(a) + int(b)\n"),
    ("theirs", b"def total(a, b):\n    return round(a + b, 2)\n"),
])
def test_take_side_keeps_chosen_version_then_merge_commits(tmp_path, side, expected):
    repo = _make_merge_conflict(tmp_path)

    result = core.action_take_side(str(repo), file_path="calc.py", side=side)

    assert result["success"] is True
    assert result["result"] == "kept"
    assert (repo / "calc.py").read_bytes() == expected
    assert core.action_apply_commit(str(repo), message="chore(merge): côté choisi")["success"] is True
    assert _is_finished_merge(repo)


def test_take_side_resolves_binary_conflict(tmp_path):
    """Seule résolution possible pour un binaire : l'IA ne le prend pas en charge."""
    repo = tmp_path / "repo"
    repo.mkdir()
    _git(repo, "init", "-b", "main")
    _git(repo, "config", "user.email", "t@t.t")
    _git(repo, "config", "user.name", "T")
    (repo / "logo.bin").write_bytes(b"\x00base")
    _git(repo, "add", "-A")
    _git(repo, "commit", "-m", "base")
    _git(repo, "switch", "-c", "feature")
    (repo / "logo.bin").write_bytes(b"\x00feature")
    _git(repo, "commit", "-am", "feature")
    _git(repo, "switch", "main")
    (repo / "logo.bin").write_bytes(b"\x00main")
    _git(repo, "commit", "-am", "main")
    subprocess.run(["git", "merge", "feature"], cwd=repo, capture_output=True)
    assert core.action_list_conflicts(str(repo))["conflicts"][0]["resolution_supported"] is False

    result = core.action_take_side(str(repo), file_path="logo.bin", side="theirs")

    assert result["success"] is True
    assert (repo / "logo.bin").read_bytes() == b"\x00feature"


def test_take_side_on_deleted_side_removes_file(tmp_path):
    repo = tmp_path / "repo"
    repo.mkdir()
    _git(repo, "init", "-b", "main")
    _git(repo, "config", "user.email", "t@t.t")
    _git(repo, "config", "user.name", "T")
    (repo / "calc.py").write_bytes(b"x = 1\n")
    _git(repo, "add", "-A")
    _git(repo, "commit", "-m", "base")
    _git(repo, "switch", "-c", "feature")
    (repo / "calc.py").write_bytes(b"x = 2\n")
    _git(repo, "commit", "-am", "feature")
    _git(repo, "switch", "main")
    _git(repo, "rm", "-q", "calc.py")
    _git(repo, "commit", "-m", "main supprime")
    subprocess.run(["git", "merge", "feature"], cwd=repo, capture_output=True)

    result = core.action_take_side(str(repo), file_path="calc.py", side="ours")

    assert result["success"] is True
    assert result["result"] == "deleted"
    assert not (repo / "calc.py").exists()
    assert core.action_apply_commit(str(repo), message="chore(merge): suppression gardée")["success"] is True
    assert _is_finished_merge(repo)


def test_take_side_validates_parameters(tmp_path):
    repo = _make_merge_conflict(tmp_path)

    assert core.action_take_side(str(repo), file_path="", side="ours")["success"] is False
    assert "Côté inconnu" in core.action_take_side(str(repo), file_path="calc.py", side="les_deux")["error"]
    assert "n'est pas un fichier en conflit" in core.action_take_side(str(repo), file_path="README.md", side="ours")["error"]


def test_abort_operation_restores_previous_state(tmp_path):
    repo = _make_merge_conflict(tmp_path)
    head_before = _git_out(repo, "rev-parse", "HEAD")

    result = core.action_abort_operation(str(repo))

    assert result["success"] is True
    assert result["operation"] == "merge"
    assert _git_out(repo, "rev-parse", "HEAD") == head_before
    assert not (repo / ".git" / "MERGE_HEAD").exists()
    assert _git_out(repo, "status", "--porcelain") == ""
    assert "Aucun merge" in core.action_abort_operation(str(repo))["error"]


def test_apply_commit_refused_during_rebase(tmp_path):
    """Un rebase se termine par git rebase --continue, pas par un commit."""
    repo = tmp_path / "repo"
    repo.mkdir()
    _git(repo, "init", "-b", "main")
    _git(repo, "config", "user.email", "t@t.t")
    _git(repo, "config", "user.name", "T")
    (repo / "calc.py").write_bytes(b"x = 1\n")
    _git(repo, "add", "-A")
    _git(repo, "commit", "-m", "base")
    _git(repo, "switch", "-c", "feature")
    (repo / "calc.py").write_bytes(b"x = 3\n")
    _git(repo, "commit", "-am", "feature")
    _git(repo, "switch", "main")
    (repo / "calc.py").write_bytes(b"x = 2\n")
    _git(repo, "commit", "-am", "main")
    _git(repo, "switch", "feature")
    subprocess.run(["git", "rebase", "main"], cwd=repo, capture_output=True)
    _git(repo, "add", "calc.py")

    result = core.action_apply_commit(str(repo), message="x")

    assert result["success"] is False
    assert "git rebase --continue" in result["error"]

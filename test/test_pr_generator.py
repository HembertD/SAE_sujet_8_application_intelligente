"""Tests unitaires pour la génération et la création de Pull Request (#134)."""
from __future__ import annotations

import subprocess
from pathlib import Path
from types import SimpleNamespace
from unittest.mock import MagicMock, patch

import pytest
from git import Repo

from git_commit_release_notes_generator.ollama_client.exceptions import (
    MalformedResponseError,
    PRGenerationError,
)
from git_commit_release_notes_generator.ollama_client.pr_generator import (
    PRProposal,
    generate_pr_description,
)
from git_commit_release_notes_generator.service import core, pr_service
from git_commit_release_notes_generator.service.git_wrapper import GitWrapper, GitWrapperError


def _make_git_repo_with_feature_branch(tmp_path: Path) -> Path:
    """Crée un dépôt Git temporaire avec une branche `dev` et une branche `feat/demo`."""
    repo_dir = tmp_path / "repo"
    repo_dir.mkdir()
    repo = Repo.init(repo_dir)
    with repo.config_writer() as cfg:
        cfg.set_value("user", "name", "Test User")
        cfg.set_value("user", "email", "test@example.com")

    readme = repo_dir / "README.md"
    readme.write_text("# Projet\n", encoding="utf-8")
    repo.index.add(["README.md"])
    repo.index.commit("chore: initialisation du dépôt")
    repo.git.branch("-M", "dev")

    repo.git.checkout("-b", "feat/demo")
    feature_file = repo_dir / "feature.py"
    feature_file.write_text("def hello():\n    return 'world'\n", encoding="utf-8")
    repo.index.add(["feature.py"])
    repo.index.commit("feat(demo): ajout de hello (#134)")
    return repo_dir


def test_git_wrapper_pr_helpers(tmp_path: Path) -> None:
    repo_dir = _make_git_repo_with_feature_branch(tmp_path)
    wrapper = GitWrapper(repo_dir)

    assert wrapper.get_current_branch() == "feat/demo"
    assert "dev" in wrapper.list_base_branches()
    assert "feat/demo" not in wrapper.list_base_branches()
    assert wrapper.is_branch_pushed("feat/demo") is False

    commits = wrapper.get_commits_between("dev", "HEAD")
    assert len(commits) == 1
    assert "feat(demo): ajout de hello (#134)" in commits[0].message

    diff_summary = wrapper.get_diff_summary_between("dev", "HEAD")
    assert "feature.py" in diff_summary


def test_generate_pr_description_mock_ai(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setenv("MOCK_AI", "true")
    monkeypatch.setattr("git_commit_release_notes_generator.config.MOCK_AI", True)
    commits = [SimpleNamespace(sha="abc1234", message="feat(pr): ajout du générateur")]
    proposal = generate_pr_description(
        commits=commits,
        diff_summary="feature.py | 2 ++",
        head_branch="feat/demo",
        base_branch="dev",
        feedback="insiste sur les tests",
    )
    assert isinstance(proposal, PRProposal)
    assert proposal.title
    assert "## Contexte" in proposal.body


def test_generate_pr_description_empty_commits_raises() -> None:
    with pytest.raises(ValueError, match="au moins un commit"):
        generate_pr_description([], "", "feat/demo", "dev")


def test_generate_pr_description_retry_and_fail(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(
        "git_commit_release_notes_generator.ollama_client.llm.call_chat_json",
        lambda messages, schema: {"title": "", "body": ""},
    )
    commits = [SimpleNamespace(sha="abc1234", message="feat: test")]
    with pytest.raises(PRGenerationError):
        generate_pr_description(commits, "diff", "feat/demo", "dev")


def test_check_gh_status_missing(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr("shutil.which", lambda name: None)
    avail, auth, err = pr_service.check_gh_status(".")
    assert avail is False
    assert auth is False
    assert "gh" in err


def test_create_pull_request_branch_not_pushed(tmp_path: Path) -> None:
    repo_dir = _make_git_repo_with_feature_branch(tmp_path)
    res = pr_service.create_pull_request(
        repo_path=str(repo_dir),
        base_branch="dev",
        title="feat: ma PR",
        body="## Contexte\nTest",
    )
    assert res["success"] is False
    assert "poussée" in res["error"]


def test_create_pull_request_success_and_already_exists(tmp_path: Path) -> None:
    repo_dir = _make_git_repo_with_feature_branch(tmp_path)

    with (
        patch.object(GitWrapper, "is_branch_pushed", return_value=True),
        patch.object(pr_service, "check_gh_status", return_value=(True, True, "")),
        patch("subprocess.run") as mock_run,
    ):
        mock_run.return_value = MagicMock(
            returncode=0,
            stdout="https://github.com/HembertD/SAE_sujet_8_application_intelligente/pull/42\n",
            stderr="",
        )
        res = pr_service.create_pull_request(
            repo_path=str(repo_dir),
            base_branch="dev",
            title="feat: ma PR",
            body="## Contexte\nTest",
            draft=True,
            reviewers=["HembertD"],
            labels=["enhancement"],
        )
        assert res["success"] is True
        assert res["draft"] is True
        assert res["url"].endswith("/pull/42")
        called_cmd = mock_run.call_args[0][0]
        assert "--draft" in called_cmd
        assert "--reviewer" in called_cmd
        assert "--label" in called_cmd

        # Cas PR déjà existante
        mock_run.return_value = MagicMock(
            returncode=1,
            stdout="",
            stderr="a pull request for branch \"feat/demo\" into branch \"dev\" already exists",
        )
        res_dup = pr_service.create_pull_request(
            repo_path=str(repo_dir),
            base_branch="dev",
            title="feat: ma PR",
            body="## Contexte\nTest",
        )
        assert res_dup["success"] is False
        assert "existe déjà" in res_dup["error"]


def test_core_actions_pr_workflow(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setenv("MOCK_AI", "true")
    monkeypatch.setattr("git_commit_release_notes_generator.config.MOCK_AI", True)
    repo_dir = _make_git_repo_with_feature_branch(tmp_path)

    with patch.object(core, "check_gh_status", return_value=(True, True, "")):
        branches = core.action_list_pr_branches(str(repo_dir))
    assert branches["success"] is True
    assert branches["current_branch"] == "feat/demo"
    assert branches["default_base"] == "dev"

    gen = core.action_generate_pr(str(repo_dir), base_branch="dev", feedback="court")
    assert gen["success"] is True
    assert gen["commit_count"] == 1
    assert gen["head_branch"] == "feat/demo"
    assert gen["base_branch"] == "dev"
    assert gen["title"]
    assert gen["body"]

    # Cas aucun commit d'écart (même branche)
    same = core.action_generate_pr(str(repo_dir), base_branch="feat/demo")
    assert same["success"] is False
    assert "identique" in same["error"]


def test_generate_pr_description_malformed_json_then_valid(monkeypatch: pytest.MonkeyPatch) -> None:
    """Vérifie le retry sur MalformedResponseError et sur corps vide."""
    calls = 0

    def fake_call(messages, schema):
        nonlocal calls
        calls += 1
        if calls == 1:
            raise MalformedResponseError("not json", "JSON malformé")
        return {"title": "feat(pr): récupéré", "body": "## Contexte\nCorps valide"}

    monkeypatch.setattr("git_commit_release_notes_generator.ollama_client.llm.call_chat_json", fake_call)
    commits = [SimpleNamespace(sha="abc1234", message="feat: test")]
    prop = generate_pr_description(commits, "", "feat/demo", "dev")
    assert prop.title == "feat(pr): récupéré"
    assert calls == 2

    # Cas titre présent mais body vide -> échoue après retry
    monkeypatch.setattr(
        "git_commit_release_notes_generator.ollama_client.llm.call_chat_json",
        lambda messages, schema: {"title": "feat: ok", "body": "   "},
    )
    with pytest.raises(PRGenerationError, match="corps"):
        generate_pr_description(commits, "", "feat/demo", "dev")


def test_check_gh_status_all_branches(monkeypatch: pytest.MonkeyPatch) -> None:
    """Couvre check_gh_status : authentifié, non authentifié, timeout, OSError."""
    monkeypatch.setattr("shutil.which", lambda name: "/usr/bin/gh")

    with patch("subprocess.run", return_value=MagicMock(returncode=0, stdout="ok", stderr="")):
        assert pr_service.check_gh_status(".") == (True, True, "")

    with patch("subprocess.run", return_value=MagicMock(returncode=1, stdout="", stderr="not logged in")):
        avail, auth, err = pr_service.check_gh_status(".")
        assert (avail, auth) == (True, False)
        assert "authentifié" in err

    with patch("subprocess.run", side_effect=subprocess.TimeoutExpired(cmd="gh", timeout=10)):
        avail, auth, err = pr_service.check_gh_status(".")
        assert (avail, auth) == (True, False)
        assert "Délai dépassé" in err

    with patch("subprocess.run", side_effect=OSError("exec error")):
        avail, auth, err = pr_service.check_gh_status(".")
        assert (avail, auth) == (False, False)
        assert "Impossible" in err


def test_create_pull_request_validations_and_errors(tmp_path: Path) -> None:
    """Couvre toutes les validations et erreurs de pr_service.create_pull_request."""
    repo_dir = _make_git_repo_with_feature_branch(tmp_path)

    assert pr_service.create_pull_request(str(repo_dir), "dev", "   ", "body")["success"] is False
    assert pr_service.create_pull_request(str(repo_dir), "   ", "feat: x", "body")["success"] is False
    same = pr_service.create_pull_request(str(repo_dir), "feat/demo", "feat: x", "body")
    assert same["success"] is False and "identique" in same["error"]

    with (
        patch.object(GitWrapper, "is_branch_pushed", return_value=True),
        patch.object(pr_service, "check_gh_status", return_value=(False, False, "gh absent")),
    ):
        res_nogh = pr_service.create_pull_request(str(repo_dir), "dev", "feat: x", "body")
        assert res_nogh == {"success": False, "error": "gh absent"}

    with (
        patch.object(GitWrapper, "is_branch_pushed", return_value=True),
        patch.object(pr_service, "check_gh_status", return_value=(True, True, "")),
    ):
        with patch("subprocess.run", side_effect=subprocess.TimeoutExpired(cmd="gh", timeout=30)):
            assert "Délai dépassé" in pr_service.create_pull_request(str(repo_dir), "dev", "feat: x", "body")["error"]

        with patch("subprocess.run", side_effect=OSError("boom")):
            assert "Impossible" in pr_service.create_pull_request(str(repo_dir), "dev", "feat: x", "body")["error"]

        with patch("subprocess.run", return_value=MagicMock(returncode=1, stdout="", stderr="permission denied")):
            res_err = pr_service.create_pull_request(str(repo_dir), "dev", "feat: x", "body")
            assert res_err["success"] is False and "permission denied" in res_err["error"]

        # Sortie multi-ligne sans URL http (fallback stdout brut)
        with patch(
            "subprocess.run",
            return_value=MagicMock(returncode=0, stdout="Création en cours...\nPR #77 enregistrée\n", stderr=""),
        ):
            res_nourl = pr_service.create_pull_request(
                str(repo_dir),
                "dev",
                "feat: x",
                "body",
                reviewers=["  ", "HembertD"],
                labels=["", "bug"],
            )
            assert res_nourl["success"] is True
            assert "PR #77" in res_nourl["url"]


def test_core_pr_actions_edge_cases(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    """Couvre les branches de secours et d'erreur de action_list_pr_branches, action_generate_pr et action_create_pr."""
    monkeypatch.setenv("MOCK_AI", "true")
    monkeypatch.setattr("git_commit_release_notes_generator.config.MOCK_AI", True)
    repo_dir = _make_git_repo_with_feature_branch(tmp_path)

    # Dépôt invalide pour list-pr-branches
    bad_list = core.action_list_pr_branches(str(tmp_path / "inexistant"))
    assert bad_list["success"] is False

    # Base implicite (chaîne vide -> auto-sélection de dev)
    auto_gen = core.action_generate_pr(str(repo_dir), base_branch="")
    assert auto_gen["success"] is True and auto_gen["base_branch"] == "dev"

    # Aucune branche cible disponible
    with patch.object(GitWrapper, "list_base_branches", return_value=[]):
        no_base = core.action_generate_pr(str(repo_dir), base_branch="")
        assert no_base["success"] is False and "Aucune branche cible" in no_base["error"]

    # Aucun commit d'écart
    with patch.object(GitWrapper, "get_commits_between", return_value=[]):
        no_commits = core.action_generate_pr(str(repo_dir), base_branch="dev")
        assert no_commits["success"] is False and "Aucun commit d'écart" in no_commits["error"]

    # Erreur PRGenerationError dans action_generate_pr
    with patch.object(core, "generate_pr_description", side_effect=PRGenerationError("llm ko")):
        err_gen = core.action_generate_pr(str(repo_dir), base_branch="dev")
        assert err_gen == {"success": False, "error": "llm ko"}

    # action_create_pr avec body_file valide, body_file introuvable et exception interne
    body_file = tmp_path / "pr_body.md"
    body_file.write_text("## Contexte\nDepuis fichier", encoding="utf-8")
    with patch.object(core, "create_pull_request", return_value={"success": True, "url": "https://x/1"}) as mock_cpr:
        res_ok = core.action_create_pr(
            str(repo_dir),
            base_branch="dev",
            title="feat: ok",
            body_file=str(body_file),
            draft=True,
            reviewers="HembertD, Fr0st16",
            labels="enhancement",
        )
        assert res_ok["success"] is True
        assert mock_cpr.call_args.kwargs["body"] == "## Contexte\nDepuis fichier"
        assert mock_cpr.call_args.kwargs["reviewers"] == ["HembertD", "Fr0st16"]

    res_missing = core.action_create_pr(str(repo_dir), base_branch="dev", title="feat: ok", body_file=str(tmp_path / "nope.md"))
    assert res_missing["success"] is False and "Impossible de lire" in res_missing["error"]

    with patch.object(core, "create_pull_request", side_effect=RuntimeError("crash inattendu")):
        res_exc = core.action_create_pr(str(repo_dir), base_branch="dev", title="feat: ok", body="ok")
        assert res_exc == {"success": False, "error": "crash inattendu"}


def test_git_wrapper_pr_remote_and_errors(tmp_path: Path) -> None:
    """Couvre origin/<base>, troncature du diff et branche introuvable dans GitWrapper."""
    repo_dir = _make_git_repo_with_feature_branch(tmp_path)
    wrapper = GitWrapper(repo_dir)

    with pytest.raises(GitWrapperError, match="introuvable"):
        wrapper.get_commits_between("branche-inexistante", "HEAD")

    short_summary = wrapper.get_diff_summary_between("dev", "HEAD", max_chars=10)
    assert "[diff tronqué]" in short_summary

"""Tests unitaires pour la génération et la création de Pull Request (#134)."""
from __future__ import annotations

import subprocess
from pathlib import Path
from types import SimpleNamespace
from unittest.mock import MagicMock, patch

import pytest
from git import Repo

from git_commit_release_notes_generator.ollama_client.exceptions import PRGenerationError
from git_commit_release_notes_generator.ollama_client.pr_generator import (
    PRProposal,
    generate_pr_description,
)
from git_commit_release_notes_generator.service import core, pr_service
from git_commit_release_notes_generator.service.git_wrapper import GitWrapper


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

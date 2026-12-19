"""Tests unitaires pour le module de review assistée de branche / Pull Request (#121)."""
from __future__ import annotations

import json
import subprocess
from pathlib import Path
from unittest.mock import MagicMock, patch

import pytest

from git_commit_release_notes_generator import config
from git_commit_release_notes_generator.ollama_client import pr_reviewer
from git_commit_release_notes_generator.ollama_client.exceptions import (
    MalformedResponseError,
    PRReviewError,
)
from git_commit_release_notes_generator.ollama_client.pr_reviewer import (
    format_review_markdown,
    generate_pr_review,
)
from git_commit_release_notes_generator.service import core, pr_review


def _init_git_repo_with_branch(tmp_path: Path) -> Path:
    """Crée un dépôt Git temporaire avec une branche `dev` et une branche `feat/demo`."""
    repo = tmp_path / "repo"
    repo.mkdir()

    def git(*args: str) -> None:
        subprocess.run(
            ["git", *args],
            cwd=str(repo),
            check=True,
            capture_output=True,
            text=True,
        )

    git("init", "-b", "dev")
    git("config", "user.name", "Test User")
    git("config", "user.email", "test@example.com")

    (repo / "app.py").write_text("def hello():\n    return 'bonjour'\n", encoding="utf-8")
    git("add", "app.py")
    git("commit", "-m", "feat: commit initial")

    git("checkout", "-b", "feat/demo")
    (repo / "app.py").write_text(
        "def hello(name: str = 'monde') -> str:\n    return f'bonjour {name}'\n",
        encoding="utf-8",
    )
    git("add", "app.py")
    git("commit", "-m", "feat(app): personnaliser le message de salutation")

    return repo


class TestPRReviewerLLM:
    """Tests unitaires du client LLM de review de PR (`pr_reviewer.py`)."""

    def test_generate_pr_review_nominal(self) -> None:
        expected = {
            "summary": "Ajout d'un paramètre optionnel à hello().",
            "positives": ["Typage clair et rétrocompatible."],
            "blocking_issues": [],
            "suggestions": ["Ajouter une docstring."],
            "verdict": "approve",
            "markdown": "# Review\n\nTout est bon.",
        }
        with patch(
            "git_commit_release_notes_generator.ollama_client.llm.call_chat_json",
            return_value=expected,
        ):
            res = generate_pr_review(
                base_ref="dev",
                head_ref="feat/demo",
                commits=["abc1234 feat(app): personnaliser le message"],
                diff_text="+def hello(name: str = 'monde'):",
            )

        assert res["verdict"] == "approve"
        assert res["summary"] == expected["summary"]
        assert res["positives"] == expected["positives"]
        assert res["blocking_issues"] == []
        assert res["markdown"] == expected["markdown"]

    def test_generate_pr_review_retries_on_malformed_then_succeeds(self) -> None:
        valid = {
            "summary": "OK après retry.",
            "positives": ["Bon découpage"],
            "blocking_issues": [],
            "suggestions": [],
            "verdict": "comment",
            "markdown": "# Review\nOK",
        }
        with patch(
            "git_commit_release_notes_generator.ollama_client.llm.call_chat_json",
            side_effect=[MalformedResponseError("pas du json", "parse error"), valid],
        ) as mock_call:
            res = generate_pr_review(
                base_ref="dev",
                head_ref="feat/demo",
                commits=["abc1234 test"],
                diff_text="+x = 1",
            )

        assert mock_call.call_count == 2
        assert res["verdict"] == "comment"

    def test_generate_pr_review_raises_after_two_invalid_verdicts(self) -> None:
        invalid = {
            "summary": "Résumé",
            "positives": [],
            "blocking_issues": [],
            "suggestions": [],
            "verdict": "merge-now",
            "markdown": "# Review",
        }
        with patch(
            "git_commit_release_notes_generator.ollama_client.llm.call_chat_json",
            return_value=invalid,
        ):
            with pytest.raises(PRReviewError):
                generate_pr_review(
                    base_ref="dev",
                    head_ref="feat/demo",
                    commits=["abc1234 test"],
                    diff_text="+x = 1",
                )

    def test_generate_pr_review_requires_diff_or_commits(self) -> None:
        with pytest.raises(ValueError):
            generate_pr_review(base_ref="dev", head_ref="feat/demo", commits=[], diff_text="   ")

    def test_format_review_markdown_structure(self) -> None:
        md = format_review_markdown(
            summary="Synthèse test.",
            positives=["Propre"],
            blocking_issues=["Bug critique"],
            suggestions=["Optimiser"],
            verdict="request-changes",
            base_ref="dev",
            head_ref="feat/demo",
            pr_number=121,
        )
        assert "# Review PR #121 (`dev...feat/demo`)" in md
        assert "Modifications demandées (`request-changes`)" in md
        assert "- Bug critique" in md


class TestPRReviewService:
    """Tests unitaires du service `service/pr_review.py`."""

    def test_list_open_prs_graceful_when_gh_missing(self, tmp_path: Path) -> None:
        repo = _init_git_repo_with_branch(tmp_path)
        with patch("shutil.which", return_value=None):
            targets = pr_review.list_review_targets(repo)

        assert targets["success"] is True
        assert targets["gh_available"] is False
        assert targets["prs"] == []
        assert "dev" in targets["local_branches"]
        assert "feat/demo" in targets["local_branches"]
        assert targets["recommended_base"] == "dev"

    def test_list_open_prs_parses_gh_json(self, tmp_path: Path) -> None:
        repo = _init_git_repo_with_branch(tmp_path)
        fake_stdout = json.dumps(
            [
                {
                    "number": 121,
                    "title": "feat(pr-review): review assistée",
                    "headRefName": "feat/demo",
                    "baseRefName": "dev",
                    "author": {"login": "MaxenceLAURENCE"},
                    "url": "https://github.com/org/repo/pull/121",
                }
            ]
        )
        fake_proc = MagicMock(returncode=0, stdout=fake_stdout, stderr="")
        with patch("shutil.which", return_value="/usr/bin/gh"), patch(
            "git_commit_release_notes_generator.service.pr_review._run_cmd",
            return_value=fake_proc,
        ):
            prs, available, warning = pr_review.list_open_prs(repo)

        assert available is True
        assert warning == ""
        assert len(prs) == 1
        assert prs[0]["number"] == 121
        assert prs[0]["author"] == "MaxenceLAURENCE"

    def test_isolated_worktree_creates_and_cleans_up_without_touching_current_branch(
        self, tmp_path: Path
    ) -> None:
        repo = _init_git_repo_with_branch(tmp_path)
        created_path: Path | None = None

        with pr_review.isolated_worktree(repo, "dev") as wt_dir:
            created_path = wt_dir
            assert wt_dir.exists()
            assert (wt_dir / "app.py").exists()
            assert "def hello():" in (wt_dir / "app.py").read_text(encoding="utf-8")

        assert created_path is not None
        assert not created_path.exists()

        # La branche courante du dépôt principal n'a pas été modifiée
        branch = subprocess.check_output(
            ["git", "rev-parse", "--abbrev-ref", "HEAD"], cwd=str(repo), text=True
        ).strip()
        assert branch == "feat/demo"

    def test_review_pr_end_to_end_with_mock_ai_and_checks(
        self, tmp_path: Path, monkeypatch: pytest.MonkeyPatch
    ) -> None:
        repo = _init_git_repo_with_branch(tmp_path)
        monkeypatch.setenv("MOCK_AI", "true")
        monkeypatch.setattr(config, "MOCK_AI", True)

        res = core.action_review_pr(
            str(repo),
            base_ref="dev",
            head_ref="feat/demo",
            run_checks=True,
            check_cmd="python3 -c \"print('checks ok')\"",
            use_worktree=True,
        )

        assert res["success"] is True
        assert res["verdict"] == "approve"
        assert res["commit_count"] == 1
        assert res["check_summary"]["passed"] is True
        assert "checks ok" in res["check_summary"]["output"]
        assert "markdown" in res and res["markdown"]

    def test_review_pr_skips_checks_when_command_is_empty(
        self, tmp_path: Path, monkeypatch: pytest.MonkeyPatch
    ) -> None:
        repo = _init_git_repo_with_branch(tmp_path)
        monkeypatch.setenv("MOCK_AI", "true")
        monkeypatch.setattr(config, "MOCK_AI", True)

        with patch(
            "git_commit_release_notes_generator.service.pr_review.run_verification_command"
        ) as run_checks:
            res = core.action_review_pr(
                str(repo),
                base_ref="dev",
                head_ref="feat/demo",
                run_checks=True,
                check_cmd="",
                use_worktree=True,
            )

        assert res["success"] is True
        assert "check_summary" not in res
        run_checks.assert_not_called()

    def test_publish_pr_review_invokes_gh_with_expected_flag(self, tmp_path: Path) -> None:
        repo = _init_git_repo_with_branch(tmp_path)
        fake_proc = MagicMock(returncode=0, stdout="ok", stderr="")

        with patch("shutil.which", return_value="/usr/bin/gh"), patch(
            "git_commit_release_notes_generator.service.pr_review._run_cmd",
            side_effect=[
                MagicMock(returncode=0, stdout=str(repo), stderr=""),
                fake_proc,
            ],
        ) as mock_run:
            res = pr_review.publish_pr_review(
                repo,
                pr_number=121,
                verdict="approve",
                body="Très bon travail !",
            )

        assert res["success"] is True
        second_call_args = mock_run.call_args_list[1][0][0]
        assert second_call_args[:4] == ["gh", "pr", "review", "121"]
        assert "--approve" in second_call_args
        assert "--body" in second_call_args

    def test_publish_pr_review_rejects_invalid_verdict(self, tmp_path: Path) -> None:
        repo = _init_git_repo_with_branch(tmp_path)
        with pytest.raises(ValueError, match="Verdict invalide"):
            pr_review.publish_pr_review(repo, pr_number=121, verdict="invalid", body="corps")

    def test_resolve_existing_ref_fetches_missing_remote_branch(self, tmp_path: Path) -> None:
        bare = tmp_path / "origin.git"
        bare.mkdir()
        subprocess.run(["git", "init", "--bare"], cwd=bare, check=True, capture_output=True)

        source = _init_git_repo_with_branch(tmp_path)
        subprocess.run(["git", "remote", "add", "origin", str(bare)], cwd=source, check=True, capture_output=True)
        subprocess.run(["git", "push", "origin", "dev", "feat/demo"], cwd=source, check=True, capture_output=True)

        # Clone ne contenant initialement que dev (pas de fetch de feat/demo)
        clone = tmp_path / "clone"
        subprocess.run(
            ["git", "clone", "--single-branch", "--branch", "dev", str(bare), str(clone)],
            check=True,
            capture_output=True,
        )

        resolved = pr_review._resolve_existing_ref(clone, "feat/demo")
        assert resolved == "origin/feat/demo"

    def test_truncate_and_mask_secrets(self) -> None:
        assert pr_review._truncate_text("court", 20) == "court"
        truncated = pr_review._truncate_text("a" * 50, 10, label="diff")
        assert "tronqué" in truncated
        assert "40 caractères omis" in truncated

        secret_text = "api_key=super_secret_value_123456 token: ghp_123456789012345678901234567890 sk-123456789012345678901234567890"
        masked = pr_review._mask_secrets(secret_text)
        assert "super_secret_value_123456" not in masked
        assert "ghp_123456789012345678901234567890" not in masked
        assert "sk-123456789012345678901234567890" not in masked
        assert "[REDACTED_SECRET]" in masked

    def test_resolve_repo_root_non_git_raises(self, tmp_path: Path) -> None:
        with pytest.raises(RuntimeError, match="non-Git"):
            pr_review._resolve_repo_root(tmp_path)

    def test_list_open_prs_error_paths(self, tmp_path: Path) -> None:
        with patch("shutil.which", return_value="/usr/bin/gh"), patch(
            "git_commit_release_notes_generator.service.pr_review._run_cmd",
            side_effect=OSError("boom"),
        ):
            prs, ok, warn = pr_review.list_open_prs(tmp_path)
            assert prs == [] and ok is False and "boom" in warn

        with patch("shutil.which", return_value="/usr/bin/gh"), patch(
            "git_commit_release_notes_generator.service.pr_review._run_cmd",
            return_value=MagicMock(returncode=1, stdout="", stderr="not logged in"),
        ):
            prs, ok, warn = pr_review.list_open_prs(tmp_path)
            assert prs == [] and ok is False and "not logged in" in warn

        with patch("shutil.which", return_value="/usr/bin/gh"), patch(
            "git_commit_release_notes_generator.service.pr_review._run_cmd",
            return_value=MagicMock(returncode=0, stdout="{invalid-json", stderr=""),
        ):
            prs, ok, warn = pr_review.list_open_prs(tmp_path)
            assert prs == [] and ok is True and "illisible" in warn

        payload = json.dumps(["not-a-dict", {"number": 5, "title": "T", "headRefName": "h", "baseRefName": "b", "author": "alice", "url": "u"}])
        with patch("shutil.which", return_value="/usr/bin/gh"), patch(
            "git_commit_release_notes_generator.service.pr_review._run_cmd",
            return_value=MagicMock(returncode=0, stdout=payload, stderr=""),
        ):
            prs, ok, warn = pr_review.list_open_prs(tmp_path)
            assert ok is True and warn == "" and len(prs) == 1 and prs[0]["author"] == "alice"

    def test_recommend_base_branch_fallbacks(self) -> None:
        assert pr_review.recommend_base_branch(["feature/a"], []) == "feature/a"
        assert pr_review.recommend_base_branch([], []) == "main"

    def test_isolated_worktree_failure_and_prune_fallback(self, tmp_path: Path) -> None:
        repo = _init_git_repo_with_branch(tmp_path)
        with pytest.raises(RuntimeError, match="Impossible de créer la worktree"):
            with pr_review.isolated_worktree(repo, "ref-inexistante"):
                pass

        # Simuler un échec de `git worktree remove` pour couvrir le fallback `git worktree prune`
        real_run = pr_review._run_cmd
        calls: list[list[str]] = []

        def fake_run(args: list[str], *, cwd: str | Path, timeout: int = 30):
            calls.append(args)
            if args[:3] == ["git", "worktree", "remove"]:
                return MagicMock(returncode=1, stdout="", stderr="remove failed")
            return real_run(args, cwd=cwd, timeout=timeout)

        with patch("git_commit_release_notes_generator.service.pr_review._run_cmd", side_effect=fake_run):
            with pr_review.isolated_worktree(repo, "feat/demo") as wt_dir:
                assert wt_dir.exists()
        assert any(c[:3] == ["git", "worktree", "prune"] for c in calls)

    def test_run_verification_command_empty_and_timeout(self, tmp_path: Path) -> None:
        with pytest.raises(ValueError, match="ne peut pas être vide"):
            pr_review.run_verification_command(tmp_path, "   ")

        timeout_err = subprocess.TimeoutExpired(cmd="sleep 10", timeout=1, output="out", stderr="err")
        with patch("subprocess.run", side_effect=timeout_err):
            res = pr_review.run_verification_command(tmp_path, "sleep 10", timeout=1)
        assert res["exit_code"] == -1
        assert res["passed"] is False
        assert "Délai dépassé" in res["output"]

    def test_extract_review_context_errors(self, tmp_path: Path) -> None:
        repo = _init_git_repo_with_branch(tmp_path)
        with pytest.raises(RuntimeError, match="commits"):
            pr_review.extract_review_context(repo, "inexistant-a", "inexistant-b")

        with patch(
            "git_commit_release_notes_generator.service.pr_review._run_cmd",
            side_effect=[
                MagicMock(returncode=0, stdout=str(repo), stderr=""),
                MagicMock(returncode=0, stdout="abc123 msg", stderr=""),
                MagicMock(returncode=1, stdout="", stderr="diff error"),
            ],
        ):
            with pytest.raises(RuntimeError, match="diff"):
                pr_review.extract_review_context(repo, "dev", "feat/demo")

    def test_resolve_pr_metadata_and_review_pr_edge_cases(self, tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
        repo = _init_git_repo_with_branch(tmp_path)

        with patch("shutil.which", return_value=None):
            with pytest.raises(RuntimeError, match="gh"):
                pr_review._resolve_pr_metadata(repo, 12)

        with patch("shutil.which", return_value="/usr/bin/gh"), patch(
            "git_commit_release_notes_generator.service.pr_review._run_cmd",
            return_value=MagicMock(returncode=1, stdout="", stderr="not found"),
        ):
            with pytest.raises(RuntimeError, match="PR #12"):
                pr_review._resolve_pr_metadata(repo, 12)

        with pytest.raises(ValueError, match="requises"):
            pr_review.review_pr(repo, base_ref="", head_ref="")

        with pytest.raises(ValueError, match="Aucune différence"):
            pr_review.review_pr(repo, base_ref="dev", head_ref="dev")

        # Résolution via pr_number + use_worktree=False + MOCK_AI
        monkeypatch.setenv("MOCK_AI", "true")
        monkeypatch.setattr(config, "MOCK_AI", True)
        with patch(
            "git_commit_release_notes_generator.service.pr_review._resolve_pr_metadata",
            return_value=("dev", "feat/demo", "Ma PR"),
        ):
            res = pr_review.review_pr(
                repo,
                pr_number=42,
                run_checks=True,
                check_cmd="echo ok",
                use_worktree=False,
            )
        assert res["success"] is True
        assert res["pr_number"] == 42
        assert res["pr_title"] == "Ma PR"
        assert res["check_summary"]["passed"] is True

    def test_publish_pr_review_error_paths(self, tmp_path: Path) -> None:
        repo = _init_git_repo_with_branch(tmp_path)
        with pytest.raises(ValueError, match="numéro"):
            pr_review.publish_pr_review(repo, pr_number=0, verdict="approve", body="ok")
        with pytest.raises(ValueError, match="vide"):
            pr_review.publish_pr_review(repo, pr_number=1, verdict="approve", body="   ")
        with patch("shutil.which", return_value=None):
            with pytest.raises(RuntimeError, match="introuvable"):
                pr_review.publish_pr_review(repo, pr_number=1, verdict="approve", body="ok")
        with patch("shutil.which", return_value="/usr/bin/gh"), patch(
            "git_commit_release_notes_generator.service.pr_review._run_cmd",
            side_effect=[
                MagicMock(returncode=0, stdout=str(repo), stderr=""),
                MagicMock(returncode=1, stdout="", stderr="403 forbidden"),
            ],
        ):
            with pytest.raises(RuntimeError, match="403 forbidden"):
                pr_review.publish_pr_review(repo, pr_number=1, verdict="comment", body="ok")


class TestPRReviewerHelpersAndCoreActions:
    """Couvre les helpers de pr_reviewer.py et les actions core.py."""

    def test_prompt_validation_and_empty_markdown_sections(self) -> None:
        prompt = pr_reviewer._build_review_prompt(
            base_ref="dev",
            head_ref="feat/demo",
            commits=[],
            diff_text="+x = 1",
            pr_title="Titre PR",
            pr_number=99,
            check_summary={"command": "pytest", "exit_code": 1, "passed": False, "output": ""},
        )
        assert "Pull Request #99 : Titre PR" in prompt
        assert "ÉCHEC (code 1)" in prompt

        assert pr_reviewer._validate("pas un dict") == "réponse non-objet"  # type: ignore[arg-type]
        assert "summary" in (pr_reviewer._validate({"summary": ""}) or "")
        assert "positives" in (
            pr_reviewer._validate({"summary": "ok", "verdict": "approve", "positives": "bad"}) or ""
        )
        assert "markdown" in (
            pr_reviewer._validate(
                {
                    "summary": "ok",
                    "verdict": "approve",
                    "positives": [],
                    "blocking_issues": [],
                    "suggestions": [],
                    "markdown": "   ",
                }
            )
            or ""
        )

        md = pr_reviewer.format_review_markdown(
            summary="Synthèse",
            positives=[],
            blocking_issues=[],
            suggestions=[],
            verdict="comment",
        )
        assert "Aucun point positif" in md
        assert "Aucun point bloquant" in md
        assert "Aucune suggestion" in md

    def test_core_pr_review_actions(self, tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
        repo = _init_git_repo_with_branch(tmp_path)

        # action_list_review_targets nominal & erreur
        targets = core.action_list_review_targets(str(repo))
        assert targets["success"] is True
        err_targets = core.action_list_review_targets(str(tmp_path / "absent"))
        assert err_targets["success"] is False

        # action_review_pr quand Ollama est injoignable
        with patch(
            "git_commit_release_notes_generator.service.core.check_ollama_reachable",
            return_value=(False, "Ollama hors ligne"),
        ):
            res_down = core.action_review_pr(str(repo), base_ref="dev", head_ref="feat/demo")
        assert res_down["success"] is False
        assert "Ollama hors ligne" in res_down["error"]

        # action_review_pr nominal avec MOCK_AI + erreur métier
        monkeypatch.setenv("MOCK_AI", "true")
        monkeypatch.setattr(config, "MOCK_AI", True)
        with patch(
            "git_commit_release_notes_generator.service.core.check_ollama_reachable",
            return_value=(True, ""),
        ):
            res_ok = core.action_review_pr(str(repo), base_ref="dev", head_ref="feat/demo")
            assert res_ok["success"] is True
            assert "metrics" in res_ok

            res_err = core.action_review_pr(str(repo), base_ref="dev", head_ref="dev")
            assert res_err["success"] is False
            assert "metrics" in res_err

        # action_publish_pr_review avec body_file inexistant, valide, puis exception
        res_missing = core.action_publish_pr_review(str(repo), pr_number=1, verdict="approve", body_file=str(tmp_path / "nope.md"))
        assert res_missing["success"] is False

        body_file = tmp_path / "review.md"
        body_file.write_text("# Ma review\nOK", encoding="utf-8")
        with patch(
            "git_commit_release_notes_generator.service.core.publish_pr_review",
            return_value={"success": True, "message": "publié"},
        ):
            res_pub = core.action_publish_pr_review(str(repo), pr_number=1, verdict="approve", body_file=str(body_file))
            assert res_pub["success"] is True

        with patch(
            "git_commit_release_notes_generator.service.core.publish_pr_review",
            side_effect=RuntimeError("gh failed"),
        ):
            res_pub_err = core.action_publish_pr_review(str(repo), pr_number=1, verdict="approve", message="ok")
            assert res_pub_err["success"] is False
            assert "gh failed" in res_pub_err["error"]

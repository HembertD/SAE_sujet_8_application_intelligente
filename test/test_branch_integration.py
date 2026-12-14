"""Tests de l'intégration de branches (merge / rebase), issue #135.

Chaque scénario crée un vrai dépôt Git temporaire et passe par les actions
JSON de `core.py`, comme le fait le bridge Go.
"""
import subprocess
from pathlib import Path

from git_commit_release_notes_generator.service import core


def _git(repo: Path, *args: str) -> str:
    return subprocess.run(["git", *args], cwd=repo, check=True, text=True, capture_output=True).stdout.strip()


def _commit(repo: Path, path: str, content: str, message: str) -> None:
    (repo / path).write_text(content, encoding="utf-8")
    _git(repo, "add", path)
    _git(repo, "commit", "-m", message)


def _repo(tmp_path: Path) -> Path:
    """Dépôt avec `main` (un commit de base) et `feature` créée depuis ce commit."""
    repo = tmp_path / "repo"
    repo.mkdir()
    _git(repo, "init", "-b", "main")
    _git(repo, "config", "user.email", "t@t.t")
    _git(repo, "config", "user.name", "T")
    _git(repo, "config", "commit.gpgsign", "false")
    _commit(repo, "a.txt", "base\n", "base")
    _git(repo, "branch", "feature")
    return repo


def _diverge(repo: Path, conflict: bool = False) -> None:
    """main et feature avancent chacune d'un commit ; sur le même fichier si `conflict`."""
    _commit(repo, "a.txt" if conflict else "main.txt", "main\n", "main")
    _git(repo, "switch", "feature")
    _commit(repo, "a.txt" if conflict else "feature.txt", "feature\n", "feature")


def _parents(repo: Path) -> list[str]:
    return _git(repo, "rev-list", "--parents", "-n", "1", "HEAD").split()[1:]


# --- Analyse et recommandation ------------------------------------------------------


def test_branches_lists_current_local_and_remote(tmp_path):
    repo = _repo(tmp_path)
    remote = tmp_path / "remote.git"
    _git(tmp_path, "init", "--bare", str(remote))
    _git(repo, "remote", "add", "origin", str(remote))
    _git(repo, "push", "origin", "main")

    result = core.action_branches(str(repo))

    assert result == {"success": True, "current": "main", "local": ["feature", "main"], "remote": ["origin/main"]}


def test_fast_forward_recommended_then_applied(tmp_path):
    repo = _repo(tmp_path)
    _commit(repo, "main.txt", "main\n", "main")
    _git(repo, "switch", "feature")

    analysis = core.action_analyze_integration(str(repo), "main")
    assert analysis["success"] and analysis["blockers"] == []
    assert (analysis["ahead"], analysis["behind"]) == (0, 1)
    assert analysis["can_fast_forward"] and analysis["recommended"] == "merge"
    assert "Avance rapide" in analysis["reason"]

    result = core.action_integrate(str(repo), "main", "merge")
    assert result["success"] and result["status"] == "done" and result["fast_forward"]
    assert "avance rapide" in result["message"]
    assert _git(repo, "rev-parse", "HEAD") == _git(repo, "rev-parse", "main")


def test_local_linear_branch_recommends_rebase_and_rebases_cleanly(tmp_path):
    repo = _repo(tmp_path)
    _diverge(repo)

    analysis = core.action_analyze_integration(str(repo), "main")
    assert (analysis["ahead"], analysis["behind"]) == (1, 1)
    assert analysis["recommended"] == "rebase" and not analysis["current_published"]

    result = core.action_integrate(str(repo), "main", "rebase")
    assert result["success"] and result["status"] == "done", result
    assert _parents(repo) == [_git(repo, "rev-parse", "main")], "historique linéaire attendu après le rebase"
    assert (repo / "feature.txt").exists() and (repo / "main.txt").exists()


def test_published_branch_recommends_merge_and_creates_merge_commit(tmp_path):
    repo = _repo(tmp_path)
    remote = tmp_path / "remote.git"
    _git(tmp_path, "init", "--bare", str(remote))
    _git(repo, "remote", "add", "origin", str(remote))
    _diverge(repo)
    _git(repo, "push", "-u", "origin", "feature")

    analysis = core.action_analyze_integration(str(repo), "main")
    assert analysis["current_published"] and analysis["recommended"] == "merge"
    assert "publiée" in analysis["reason"]

    result = core.action_integrate(str(repo), "main", "merge")
    assert result["success"] and result["status"] == "done" and not result["fast_forward"]
    assert len(_parents(repo)) == 2, "un commit de merge attendu"


def test_target_history_with_merge_commits_recommends_merge(tmp_path):
    repo = _repo(tmp_path)
    _git(repo, "switch", "-c", "topic")
    _commit(repo, "topic.txt", "t\n", "topic")
    _git(repo, "switch", "main")
    _commit(repo, "main.txt", "m\n", "main")
    _git(repo, "merge", "--no-ff", "--no-edit", "topic")
    _git(repo, "switch", "feature")
    _commit(repo, "feature.txt", "f\n", "feature")

    analysis = core.action_analyze_integration(str(repo), "main")

    assert analysis["uses_merge_commits"] and analysis["recommended"] == "merge"
    assert "commits de merge" in analysis["reason"]


def test_up_to_date_branch_has_nothing_to_integrate(tmp_path):
    repo = _repo(tmp_path)
    _git(repo, "switch", "feature")
    _commit(repo, "feature.txt", "f\n", "feature")

    analysis = core.action_analyze_integration(str(repo), "main")
    assert analysis["recommended"] == "none" and "contient déjà" in analysis["reason"]

    result = core.action_integrate(str(repo), "main", "merge")
    assert result["success"] and result["status"] == "up_to_date"
    assert "Rien à intégrer" in result["message"]


# --- Pré-vérifications bloquantes -------------------------------------------------


def test_dirty_working_tree_blocks_integration(tmp_path):
    repo = _repo(tmp_path)
    _diverge(repo)
    (repo / "feature.txt").write_text("modifié sans commit\n", encoding="utf-8")
    head_before = _git(repo, "rev-parse", "HEAD")

    analysis = core.action_analyze_integration(str(repo), "main")
    assert analysis["recommended"] == "none"
    assert any("non commitées" in b for b in analysis["blockers"])

    result = core.action_integrate(str(repo), "main", "merge")
    assert not result["success"] and "non commitées" in result["error"]
    assert _git(repo, "rev-parse", "HEAD") == head_before


def test_untracked_files_do_not_block(tmp_path):
    repo = _repo(tmp_path)
    _diverge(repo)
    (repo / "brouillon.txt").write_text("non suivi\n", encoding="utf-8")

    assert core.action_analyze_integration(str(repo), "main")["blockers"] == []


def test_unknown_same_and_missing_target_are_refused(tmp_path):
    repo = _repo(tmp_path)

    assert any("n'existe pas" in b for b in core.action_analyze_integration(str(repo), "inexistante")["blockers"])
    assert any("branche courante" in b for b in core.action_analyze_integration(str(repo), "main")["blockers"])
    assert "--target" in core.action_analyze_integration(str(repo), "  ")["error"]
    assert "--target" in core.action_integrate(str(repo), "", "merge")["error"]


def test_unknown_strategy_is_refused(tmp_path):
    repo = _repo(tmp_path)
    _diverge(repo)

    result = core.action_integrate(str(repo), "main", "squash")

    assert not result["success"] and "Stratégie inconnue" in result["error"]


def test_detached_head_blocks_integration(tmp_path):
    repo = _repo(tmp_path)
    _diverge(repo)
    _git(repo, "checkout", "--detach")

    assert any("détaché" in b for b in core.action_analyze_integration(str(repo), "main")["blockers"])


# --- Conflits : relais vers le module de résolution --------------------------------------


def test_merge_conflict_leaves_merge_in_progress_for_conflict_screen(tmp_path):
    repo = _repo(tmp_path)
    _diverge(repo, conflict=True)

    result = core.action_integrate(str(repo), "main", "merge")

    assert result["success"] and result["status"] == "conflicts" and result["conflict_count"] == 1
    assert "en pause" in result["message"]
    conflicts = core.action_list_conflicts(str(repo))
    assert conflicts["operation"] == "merge" and [c["path"] for c in conflicts["conflicts"]] == ["a.txt"]
    # Une 2e intégration est refusée tant que le merge est en cours.
    assert "déjà en cours" in core.action_integrate(str(repo), "main", "merge")["error"]


def test_rebase_conflict_then_continue_finishes_the_rebase(tmp_path):
    repo = _repo(tmp_path)
    _diverge(repo, conflict=True)

    result = core.action_integrate(str(repo), "main", "rebase")
    assert result["status"] == "conflicts" and core.action_status(str(repo))["operation"] == "rebase"

    # Continuer est refusé tant que le conflit n'est pas résolu.
    refused = core.action_continue_rebase(str(repo))
    assert not refused["success"] and "Conflits non résolus" in refused["error"]

    resolved = tmp_path / "resolution.txt"
    resolved.write_text("main + feature\n", encoding="utf-8")
    assert core.action_apply_conflict(str(repo), "a.txt", str(resolved))["success"]

    done = core.action_continue_rebase(str(repo))
    assert done["success"] and done["status"] == "done", done
    assert core.action_status(str(repo))["operation"] == "none"
    assert (repo / "a.txt").read_text(encoding="utf-8") == "main + feature\n"
    assert _parents(repo) == [_git(repo, "rev-parse", "main")]


def test_continue_rebase_without_rebase_is_refused(tmp_path):
    repo = _repo(tmp_path)

    result = core.action_continue_rebase(str(repo))

    assert not result["success"] and "Aucun rebase" in result["error"]


def test_core_main_dispatches_integration_actions(tmp_path, monkeypatch, capsys):
    import json
    import sys

    repo = _repo(tmp_path)
    _commit(repo, "main.txt", "main\n", "main")
    _git(repo, "switch", "feature")

    monkeypatch.setattr(sys, "argv", ["core", "--action", "integrate", "--repo", str(repo),
                                      "--target", "main", "--strategy", "merge"])
    core.main()
    payload = json.loads(capsys.readouterr().out)

    assert payload["success"] and payload["status"] == "done" and payload["strategy"] == "merge"

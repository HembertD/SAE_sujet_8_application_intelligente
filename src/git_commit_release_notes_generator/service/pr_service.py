"""Service de création de Pull Request via le CLI GitHub (`gh`).

Vérifie la disponibilité et l'authentification de `gh`, contrôle que la branche
courante est poussée sur `origin`, puis crée la Pull Request en gérant
proprement les erreurs courantes (`gh` absent, non authentifié, PR déjà
existante, branche non poussée).
"""
from __future__ import annotations

import logging
import shutil
import subprocess
from typing import Any

from git_commit_release_notes_generator.service.git_wrapper import GitWrapper

logger = logging.getLogger(__name__)


def check_gh_status(repo_path: str = ".") -> tuple[bool, bool, str]:
    """Vérifie si `gh` est installé et authentifié.

    Retourne `(gh_available, gh_authenticated, error_message)`.
    """
    if shutil.which("gh") is None:
        return (
            False,
            False,
            "Le CLI GitHub (`gh`) n'est pas installé ou introuvable dans le PATH.",
        )

    try:
        proc = subprocess.run(
            ["gh", "auth", "status"],
            cwd=repo_path,
            capture_output=True,
            text=True,
            timeout=10,
            check=False,
        )
    except subprocess.TimeoutExpired:
        return True, False, "Délai dépassé lors de la vérification de `gh auth status`."
    except OSError as exc:
        return False, False, f"Impossible d'exécuter `gh` : {exc}"

    if proc.returncode != 0:
        detail = (proc.stderr or proc.stdout or "").strip()
        return (
            True,
            False,
            f"GitHub CLI (`gh`) n'est pas authentifié. Exécutez `gh auth login`. ({detail})",
        )

    return True, True, ""


def create_pull_request(
    repo_path: str,
    base_branch: str,
    title: str,
    body: str,
    *,
    draft: bool = False,
    reviewers: list[str] | None = None,
    labels: list[str] | None = None,
) -> dict[str, Any]:
    """Crée une Pull Request sur GitHub via `gh pr create`."""
    title = title.strip()
    base_branch = base_branch.strip()
    if not title:
        return {"success": False, "error": "Le titre de la Pull Request ne peut pas être vide."}
    if not base_branch:
        return {"success": False, "error": "La branche cible (--base) est requise."}

    wrapper = GitWrapper(repo_path)
    current_branch = wrapper.get_current_branch()
    if current_branch == base_branch:
        return {
            "success": False,
            "error": f"La branche courante ('{current_branch}') est identique à la branche cible.",
        }
    if not wrapper.is_branch_pushed(current_branch):
        return {
            "success": False,
            "error": (
                f"La branche '{current_branch}' n'est pas encore poussée sur origin. "
                "Poussez-la d'abord avant de créer la Pull Request."
            ),
        }

    gh_available, gh_authenticated, gh_err = check_gh_status(repo_path)
    if not gh_available or not gh_authenticated:
        return {"success": False, "error": gh_err}

    cmd = [
        "gh",
        "pr",
        "create",
        "--base",
        base_branch,
        "--head",
        current_branch,
        "--title",
        title,
        "--body",
        body,
    ]
    if draft:
        cmd.append("--draft")
    for reviewer in reviewers or []:
        if reviewer.strip():
            cmd.extend(["--reviewer", reviewer.strip()])
    for label in labels or []:
        if label.strip():
            cmd.extend(["--label", label.strip()])

    try:
        proc = subprocess.run(
            cmd,
            cwd=repo_path,
            capture_output=True,
            text=True,
            timeout=30,
            check=False,
        )
    except subprocess.TimeoutExpired:
        return {"success": False, "error": "Délai dépassé lors de la création de la Pull Request via `gh`."}
    except OSError as exc:
        return {"success": False, "error": f"Impossible d'exécuter `gh pr create` : {exc}"}

    stdout = (proc.stdout or "").strip()
    stderr = (proc.stderr or "").strip()
    if proc.returncode != 0:
        combined = f"{stderr}\n{stdout}".strip()
        lower = combined.lower()
        if "already exists" in lower:
            return {
                "success": False,
                "error": f"Une Pull Request existe déjà pour la branche '{current_branch}' : {combined}",
            }
        return {
            "success": False,
            "error": f"Échec de `gh pr create` : {combined or 'erreur inconnue'}",
        }

    url = ""
    for line in stdout.splitlines():
        candidate = line.strip()
        if candidate.startswith("http://") or candidate.startswith("https://"):
            url = candidate
            break
    if not url:
        url = stdout

    return {
        "success": True,
        "url": url,
        "draft": draft,
        "message": f"Pull Request créée avec succès : {url}" if url else "Pull Request créée avec succès.",
    }

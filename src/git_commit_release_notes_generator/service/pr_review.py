"""Service de review assistée de branche ou Pull Request par IA.

Responsabilités :
- Lister les Pull Requests ouvertes via GitHub CLI (`gh pr list`) avec
  dégradation gracieuse si `gh` est absent ou non authentifié, ainsi que les
  branches locales et distantes.
- Isoler la révision cible dans une worktree Git temporaire (`--detach`) avec
  nettoyage garanti (`git worktree remove --force`), sans jamais modifier la
  branche courante ni l'index de l'utilisateur.
- Exécuter optionnellement une commande de vérification (tests/lint) dans la
  worktree isolée et injecter son résumé dans le contexte LLM.
- Extraire les commits et le diff `<base>...<head>` en masquant les secrets.
- Publier explicitement une review sur GitHub via `gh pr review` (uniquement
  sur appel dédié `publish_pr_review`).
"""
from __future__ import annotations

import contextlib
import json
import logging
import os
import re
import shutil
import subprocess
import tempfile
from pathlib import Path
from typing import Any, Iterator

from git_commit_release_notes_generator.ollama_client.pr_reviewer import (
    VALID_VERDICTS,
    generate_pr_review,
)

logger = logging.getLogger(__name__)

_MAX_DIFF_CHARS = 40_000
_MAX_CHECK_OUTPUT_CHARS = 6_000
_DEFAULT_CHECK_TIMEOUT_S = 180

# Motifs simples de masquage de secrets avant envoi au LLM
_SECRET_PATTERNS = (
    re.compile(r"(?i)(api[_-]?key|token|secret|password|passwd)\s*[:=]\s*['\"]?([A-Za-z0-9_\-./+=]{12,})['\"]?"),
    re.compile(r"gh[pousr]_[A-Za-z0-9]{20,}"),
    re.compile(r"sk-[A-Za-z0-9]{20,}"),
)


def _run_cmd(
    args: list[str],
    *,
    cwd: str | Path,
    timeout: int = 30,
) -> subprocess.CompletedProcess[str]:
    """Exécute une commande externe sans shell et retourne le résultat décodé UTF-8."""
    return subprocess.run(
        args,
        cwd=str(cwd),
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
        timeout=timeout,
        check=False,
    )


def _mask_secrets(text: str) -> str:
    """Masque les chaînes ressemblant à des secrets dans un diff ou une sortie."""
    masked = text
    for pattern in _SECRET_PATTERNS:
        masked = pattern.sub("[REDACTED_SECRET]", masked)
    return masked


def _truncate_text(text: str, max_chars: int, label: str = "contenu") -> str:
    """Tronque proprement un texte trop volumineux en indiquant la troncature."""
    if len(text) <= max_chars:
        return text
    kept = text[:max_chars].rstrip()
    return f"{kept}\n\n[... {label} tronqué : {len(text) - max_chars} caractères omis ...]"


def _resolve_repo_root(repo_path: str | Path) -> Path:
    """Résout la racine du dépôt Git à partir d'un chemin quelconque."""
    proc = _run_cmd(["git", "rev-parse", "--show-toplevel"], cwd=repo_path)
    if proc.returncode != 0 or not proc.stdout.strip():
        raise RuntimeError(f"Répertoire non-Git ou inaccessible : {repo_path} ({proc.stderr.strip()})")
    return Path(proc.stdout.strip())


def list_open_prs(repo_path: str | Path) -> tuple[list[dict[str, Any]], bool, str]:
    """Liste les Pull Requests ouvertes via `gh pr list`.

    Retourne `(prs, gh_available, warning)`. Si `gh` n'est pas installé, non
    authentifié ou hors dépôt GitHub, dégrade gracieusement en renvoyant une
    liste vide et un message d'avertissement non bloquant.
    """
    if shutil.which("gh") is None:
        return [], False, "GitHub CLI (gh) non installé : sélection par branche locale/distante uniquement."

    try:
        proc = _run_cmd(
            [
                "gh",
                "pr",
                "list",
                "--state",
                "open",
                "--json",
                "number,title,headRefName,baseRefName,author,url",
            ],
            cwd=repo_path,
            timeout=20,
        )
    except Exception as e:
        logger.warning("Échec de l'invocation de gh pr list : %s", e)
        return [], False, f"Impossible d'exécuter gh pr list : {e}"

    if proc.returncode != 0:
        err_msg = proc.stderr.strip() or proc.stdout.strip() or "gh non authentifié ou dépôt sans remote GitHub"
        logger.info("gh pr list indisponible : %s", err_msg)
        return [], False, f"PRs GitHub indisponibles ({err_msg})."

    try:
        raw_prs = json.loads(proc.stdout or "[]")
    except json.JSONDecodeError as e:
        logger.warning("Sortie JSON invalide de gh pr list : %s", e)
        return [], True, f"Réponse gh pr list illisible : {e}"

    prs: list[dict[str, Any]] = []
    if isinstance(raw_prs, list):
        for item in raw_prs:
            if not isinstance(item, dict):
                continue
            author_obj = item.get("author")
            author_login = ""
            if isinstance(author_obj, dict):
                author_login = str(author_obj.get("login") or author_obj.get("name") or "")
            elif isinstance(author_obj, str):
                author_login = author_obj
            prs.append(
                {
                    "number": int(item.get("number") or 0),
                    "title": str(item.get("title") or ""),
                    "head_ref": str(item.get("headRefName") or ""),
                    "base_ref": str(item.get("baseRefName") or ""),
                    "author": author_login,
                    "url": str(item.get("url") or ""),
                }
            )
    return prs, True, ""


def list_branches(repo_path: str | Path) -> tuple[list[str], list[str], str]:
    """Retourne `(local_branches, remote_branches, current_branch)`."""
    local_proc = _run_cmd(
        ["git", "for-each-ref", "--format=%(refname:short)", "refs/heads"],
        cwd=repo_path,
    )
    local_branches = (
        [line.strip() for line in local_proc.stdout.splitlines() if line.strip()]
        if local_proc.returncode == 0
        else []
    )

    remote_proc = _run_cmd(
        ["git", "for-each-ref", "--format=%(refname:short)", "refs/remotes"],
        cwd=repo_path,
    )
    remote_branches = (
        [
            line.strip()
            for line in remote_proc.stdout.splitlines()
            if line.strip() and not line.strip().endswith("/HEAD")
        ]
        if remote_proc.returncode == 0
        else []
    )

    head_proc = _run_cmd(["git", "rev-parse", "--abbrev-ref", "HEAD"], cwd=repo_path)
    current_branch = head_proc.stdout.strip() if head_proc.returncode == 0 else ""
    return local_branches, remote_branches, current_branch


def recommend_base_branch(local_branches: list[str], remote_branches: list[str]) -> str:
    """Choisit la branche de base recommandée (`dev` prioritaire, puis `main`, puis `master`)."""
    all_refs = set(local_branches) | set(remote_branches)
    for candidate in ("dev", "origin/dev", "main", "origin/main", "master", "origin/master"):
        if candidate in all_refs:
            return candidate
    return local_branches[0] if local_branches else "main"


def list_review_targets(repo_path: str | Path = ".") -> dict[str, Any]:
    """Agrège les PRs ouvertes et les branches disponibles pour l'interface de review."""
    root = _resolve_repo_root(repo_path)
    prs, gh_available, gh_warning = list_open_prs(root)
    local_branches, remote_branches, current_branch = list_branches(root)
    recommended_base = recommend_base_branch(local_branches, remote_branches)

    return {
        "success": True,
        "gh_available": gh_available,
        "gh_warning": gh_warning,
        "prs": prs,
        "local_branches": local_branches,
        "remote_branches": remote_branches,
        "current_branch": current_branch,
        "recommended_base": recommended_base,
    }


@contextlib.contextmanager
def isolated_worktree(repo_path: str | Path, ref: str) -> Iterator[Path]:
    """Crée une worktree Git temporaire détachée sur `ref` et garantit sa suppression.

    Ne modifie jamais la branche courante, le working tree ni l'index de
    l'utilisateur. Le répertoire temporaire est systématiquement retiré via
    `git worktree remove --force` dans le bloc `finally`.
    """
    root = _resolve_repo_root(repo_path)
    tmp_parent = Path(tempfile.mkdtemp(prefix="gitelligence_review_"))
    wt_dir = tmp_parent / "wt"

    add_proc = _run_cmd(
        ["git", "worktree", "add", "--detach", str(wt_dir), ref],
        cwd=root,
        timeout=60,
    )
    if add_proc.returncode != 0:
        shutil.rmtree(tmp_parent, ignore_errors=True)
        raise RuntimeError(
            f"Impossible de créer la worktree isolée pour '{ref}' : "
            f"{add_proc.stderr.strip() or add_proc.stdout.strip()}"
        )

    try:
        yield wt_dir
    finally:
        rm_proc = _run_cmd(
            ["git", "worktree", "remove", "--force", str(wt_dir)],
            cwd=root,
            timeout=60,
        )
        if rm_proc.returncode != 0:
            logger.warning(
                "Nettoyage git worktree remove échoué pour %s : %s",
                wt_dir,
                rm_proc.stderr.strip(),
            )
            _run_cmd(["git", "worktree", "prune"], cwd=root, timeout=30)
        shutil.rmtree(tmp_parent, ignore_errors=True)


def run_verification_command(
    work_dir: str | Path,
    command: str,
    *,
    timeout: int = _DEFAULT_CHECK_TIMEOUT_S,
) -> dict[str, Any]:
    """Exécute une commande de vérification (tests/lint) et capture un résumé borné."""
    cmd = command.strip()
    if not cmd:
        raise ValueError("La commande de vérification ne peut pas être vide.")

    try:
        proc = subprocess.run(
            cmd,
            cwd=str(work_dir),
            shell=True,
            capture_output=True,
            text=True,
            encoding="utf-8",
            errors="replace",
            timeout=timeout,
            check=False,
        )
        combined = "\n".join(part for part in (proc.stdout.strip(), proc.stderr.strip()) if part)
        combined = _truncate_text(_mask_secrets(combined), _MAX_CHECK_OUTPUT_CHARS, label="sortie de vérification")
        return {
            "command": cmd,
            "exit_code": proc.returncode,
            "passed": proc.returncode == 0,
            "output": combined,
        }
    except subprocess.TimeoutExpired as e:
        out_str = ""
        if e.stdout:
            out_str += e.stdout if isinstance(e.stdout, str) else e.stdout.decode("utf-8", errors="replace")
        if e.stderr:
            out_str += "\n" + (e.stderr if isinstance(e.stderr, str) else e.stderr.decode("utf-8", errors="replace"))
        return {
            "command": cmd,
            "exit_code": -1,
            "passed": False,
            "output": _truncate_text(
                f"Délai dépassé ({timeout}s).\n{_mask_secrets(out_str.strip())}",
                _MAX_CHECK_OUTPUT_CHARS,
                label="sortie de vérification",
            ),
        }


def extract_review_context(
    repo_path: str | Path,
    base_ref: str,
    head_ref: str,
) -> tuple[list[str], str]:
    """Extrait la liste des commits et le diff `<base_ref>...<head_ref>`."""
    root = _resolve_repo_root(repo_path)
    rev_range = f"{base_ref}...{head_ref}"

    log_proc = _run_cmd(
        ["git", "log", "--pretty=format:%h %s (%an)", rev_range],
        cwd=root,
        timeout=30,
    )
    if log_proc.returncode != 0:
        raise RuntimeError(
            f"Impossible d'extraire les commits pour '{rev_range}' : {log_proc.stderr.strip()}"
        )
    commits = [line.strip() for line in log_proc.stdout.splitlines() if line.strip()]

    diff_proc = _run_cmd(
        ["git", "diff", rev_range],
        cwd=root,
        timeout=60,
    )
    if diff_proc.returncode != 0:
        raise RuntimeError(
            f"Impossible d'extraire le diff pour '{rev_range}' : {diff_proc.stderr.strip()}"
        )
    diff_text = _truncate_text(_mask_secrets(diff_proc.stdout), _MAX_DIFF_CHARS, label="diff")
    return commits, diff_text


def _resolve_pr_metadata(repo_path: Path, pr_number: int) -> tuple[str, str, str]:
    """Résout `(base_ref, head_ref, title)` d'une PR via `gh pr view`."""
    if shutil.which("gh") is None:
        raise RuntimeError("GitHub CLI (gh) est requis pour résoudre une PR par numéro.")
    proc = _run_cmd(
        ["gh", "pr", "view", str(pr_number), "--json", "title,baseRefName,headRefName"],
        cwd=repo_path,
        timeout=20,
    )
    if proc.returncode != 0:
        raise RuntimeError(
            f"Impossible de récupérer la PR #{pr_number} : {proc.stderr.strip() or proc.stdout.strip()}"
        )
    data = json.loads(proc.stdout)
    return (
        str(data.get("baseRefName") or ""),
        str(data.get("headRefName") or ""),
        str(data.get("title") or ""),
    )


def _fetch_remote_ref(repo_path: Path, ref: str) -> bool:
    """Tente de récupérer la référence distante à jour via `git fetch` (non bloquant).

    Retourne True si le fetch a réussi, False sinon (pas de remote `origin`,
    hors ligne ou branche purement locale).
    """
    clean_ref = ref.removeprefix("origin/").strip()
    if not clean_ref:
        return False

    remote_proc = _run_cmd(["git", "remote", "get-url", "origin"], cwd=repo_path, timeout=10)
    if remote_proc.returncode != 0:
        return False

    fetch_proc = _run_cmd(
        ["git", "fetch", "origin", f"refs/heads/{clean_ref}:refs/remotes/origin/{clean_ref}"],
        cwd=repo_path,
        timeout=30,
    )
    if fetch_proc.returncode != 0:
        logger.info(
            "git fetch origin %s ignoré (hors ligne ou branche locale uniquement) : %s",
            clean_ref,
            fetch_proc.stderr.strip(),
        )
        return False
    return True


def _resolve_existing_ref(repo_path: Path, ref: str, *, prefer_remote: bool = False) -> str:
    """Résout une référence Git existante en tentant un `git fetch` si nécessaire.

    Si `prefer_remote` est True (cas d'une PR GitHub), tente d'abord de rafraîchir
    `origin/<ref>` afin d'analyser les derniers commits distants.
    """
    clean_ref = ref.removeprefix("origin/").strip()
    if prefer_remote:
        _fetch_remote_ref(repo_path, clean_ref)
        candidates = (f"origin/{clean_ref}", ref)
    else:
        candidates = (ref, f"origin/{clean_ref}")

    for candidate in candidates:
        proc = _run_cmd(["git", "rev-parse", "--verify", "--quiet", candidate], cwd=repo_path)
        if proc.returncode == 0:
            return candidate

    if not prefer_remote and _fetch_remote_ref(repo_path, clean_ref):
        for candidate in (f"origin/{clean_ref}", ref):
            proc = _run_cmd(["git", "rev-parse", "--verify", "--quiet", candidate], cwd=repo_path)
            if proc.returncode == 0:
                return candidate

    return ref


def review_pr(
    repo_path: str | Path = ".",
    *,
    base_ref: str = "",
    head_ref: str = "",
    pr_number: int = 0,
    run_checks: bool = False,
    check_cmd: str = "",
    use_worktree: bool = True,
) -> dict[str, Any]:
    """Orchestre la review complète d'une branche ou d'une Pull Request."""
    root = _resolve_repo_root(repo_path)
    pr_title = ""

    if pr_number > 0 and (not base_ref.strip() or not head_ref.strip()):
        resolved_base, resolved_head, pr_title = _resolve_pr_metadata(root, pr_number)
        base_ref = base_ref.strip() or resolved_base
        head_ref = head_ref.strip() or resolved_head

    base_ref = base_ref.strip()
    head_ref = head_ref.strip()
    if not base_ref or not head_ref:
        raise ValueError("Les références --base et --head (ou --pr-number) sont requises.")

    prefer_remote = pr_number > 0
    resolved_base = _resolve_existing_ref(root, base_ref, prefer_remote=prefer_remote)
    resolved_head = _resolve_existing_ref(root, head_ref, prefer_remote=prefer_remote)

    commits, diff_text = extract_review_context(root, resolved_base, resolved_head)
    if not commits and not diff_text.strip():
        raise ValueError(f"Aucune différence détectée entre '{resolved_base}' et '{resolved_head}'.")

    check_summary: dict[str, Any] | None = None
    effective_check_cmd = check_cmd.strip()
    if run_checks and effective_check_cmd:
        if use_worktree:
            with isolated_worktree(root, resolved_head) as wt_dir:
                check_summary = run_verification_command(wt_dir, effective_check_cmd)
        else:
            check_summary = run_verification_command(root, effective_check_cmd)

    review = generate_pr_review(
        base_ref=base_ref,
        head_ref=head_ref,
        commits=commits,
        diff_text=diff_text,
        pr_title=pr_title,
        pr_number=pr_number,
        check_summary=check_summary,
    )

    result: dict[str, Any] = {
        "success": True,
        "base_ref": base_ref,
        "head_ref": head_ref,
        "pr_number": pr_number,
        "pr_title": pr_title,
        "commit_count": len(commits),
        "summary": review["summary"],
        "positives": review["positives"],
        "blocking_issues": review["blocking_issues"],
        "suggestions": review["suggestions"],
        "verdict": review["verdict"],
        "markdown": review["markdown"],
    }
    if check_summary is not None:
        result["check_summary"] = check_summary
    return result


def publish_pr_review(
    repo_path: str | Path,
    *,
    pr_number: int,
    verdict: str,
    body: str,
) -> dict[str, Any]:
    """Publie une review sur GitHub via `gh pr review` (jamais automatique)."""
    if pr_number <= 0:
        raise ValueError("Un numéro de Pull Request valide (--pr-number) est requis.")

    normalized_verdict = verdict.strip().lower()
    if normalized_verdict not in VALID_VERDICTS:
        raise ValueError(f"Verdict invalide : '{verdict}'. Attendu : {', '.join(VALID_VERDICTS)}.")

    cleaned_body = body.strip()
    if not cleaned_body:
        raise ValueError("Le contenu de la review ne peut pas être vide.")

    if shutil.which("gh") is None:
        raise RuntimeError("GitHub CLI (gh) est introuvable : impossible de publier la review.")

    flag_map = {
        "approve": "--approve",
        "request-changes": "--request-changes",
        "comment": "--comment",
    }

    root = _resolve_repo_root(repo_path)
    proc = _run_cmd(
        ["gh", "pr", "review", str(pr_number), flag_map[normalized_verdict], "--body", cleaned_body],
        cwd=root,
        timeout=30,
    )
    if proc.returncode != 0:
        raise RuntimeError(
            f"Échec de la publication de la review sur la PR #{pr_number} : "
            f"{proc.stderr.strip() or proc.stdout.strip()}"
        )

    return {
        "success": True,
        "message": f"Review publiée sur la PR #{pr_number} ({normalized_verdict}).",
    }

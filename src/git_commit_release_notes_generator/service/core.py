"""Point d'entrée du backend Python appelé par le CLI Go.

Ce fichier est exécuté en sous-processus par src/bridge/python_client.go :
python -m git_commit_release_notes_generator.service.core --action <NOM> [args]

Règles impératives :
- Un unique objet JSON valide est écrit sur stdout à la fin.
- Tous les messages de logs et diagnostics passent sur stderr via logging.
"""
from __future__ import annotations

import argparse
import json
import logging
import sys
import time
from pathlib import Path

from typing import Any, Callable

from git_commit_release_notes_generator.models import DiffFile
from git_commit_release_notes_generator.ollama_client.conflict_resolver import (
    suggest_conflict_resolution,
)
from git_commit_release_notes_generator.ollama_client.exceptions import (
    CommitMessageValidationError,
    ConflictResolutionError,
    OllamaCallError,
    PRGenerationError,
)
from git_commit_release_notes_generator.ollama_client.pr_generator import (
    generate_pr_description,
)
from git_commit_release_notes_generator.ollama_client.llm import (
    CancelledByUserError,
    check_ollama_reachable,
    generate_commit_message,
    install_signal_handlers,
    is_interrupted,
    ping_ollama,
    track_generation,
)
from git_commit_release_notes_generator.ollama_client.release_notes import (
    generate_release_notes,
)
from git_commit_release_notes_generator.ollama_client.sprint_report import (
    generate_sprint_report,
)
from git_commit_release_notes_generator.ollama_client.vision import (
    describe_image_change,
)
from git_commit_release_notes_generator.service.git_wrapper import GitWrapper
from git_commit_release_notes_generator.service.pr_review import (
    list_review_targets,
    publish_pr_review,
    review_pr,
)
from git_commit_release_notes_generator.service.pr_service import (
    check_gh_status,
    create_pull_request,
)

logger = logging.getLogger(__name__)
logging.basicConfig(level=logging.INFO, stream=sys.stderr, format="%(levelname)s: %(message)s")


def action_status(repo_path: str = ".") -> dict:
    """Renvoie l'état du dépôt Git pour le TUI Go.

    Format attendu côté Go :
    {"is_git_repo": bool, "repo_path": str, "branch": str, "staged_count": int, "unstaged_count": int,
     "operation": str, "conflict_count": int, "merge_message": str}

    `operation` vaut none, merge, rebase, cherry-pick ou revert : l'interface
    doit orienter vers la résolution des conflits plutôt que vers un commit
    classique tant que `conflict_count` > 0.
    """
    try:
        wrapper = GitWrapper(repo_path)
        repo = wrapper.repo

        path_str = str(repo.working_tree_dir or repo.git_dir)

        # Récupération de la branche courante (supporte detached HEAD et initial commit)
        try:
            branch = repo.active_branch.name
        except TypeError:
            branch = repo.head.commit.hexsha[:7] if repo.head.is_valid() else "HEAD"
        except Exception:
            branch = "HEAD"

        # Nombre de fichiers indexés (staged). Les fichiers en conflit (U) sont
        # exclus : ils ne sont pas prêts à être commités, et l'interface
        # affichait sinon "Staged : 1" avec une liste de fichiers vide.
        try:
            staged_count = len(wrapper.get_staged_file_names())
        except Exception:
            staged_count = 0

        try:
            state = wrapper.get_git_state()
            operation = state.operation
            conflict_count = len(wrapper.get_unmerged_paths())
            merge_message = wrapper.get_merge_message()
        except Exception:
            operation, conflict_count, merge_message = "none", 0, ""

        # Nombre de fichiers non indexés (unstaged + untracked)
        try:
            unstaged_lines = [l for l in repo.git.diff("--name-only").splitlines() if l.strip()]
            unstaged_count = len(unstaged_lines) + len(repo.untracked_files)
        except Exception:
            unstaged_count = 0

        return {
            "is_git_repo": True,
            "repo_path": path_str,
            "branch": branch,
            "staged_count": staged_count,
            "unstaged_count": unstaged_count,
            "operation": operation,
            "conflict_count": conflict_count,
            "merge_message": merge_message,
        }
    except Exception as e:
        logger.debug(f"action_status non git repo: {e}")
        return {
            "is_git_repo": False,
            "repo_path": str(repo_path),
            "branch": "",
            "staged_count": 0,
            "unstaged_count": 0,
            "error": str(e),
        }


def action_diff(repo_path: str = ".") -> dict:
    """Renvoie le diff indexé analysé et assaini pour le TUI Go.

    Format attendu côté Go :
    {"success": bool, "files": [{"path", "status", "added", "removed", "binary", "patch", "has_secrets_masked"}], "staged_count": int}
    """
    try:
        wrapper = GitWrapper(repo_path)
        parsed_files = wrapper.get_staged_diff()

        files = [
            {
                "path": df.path,
                "status": df.status,
                "added": df.added,
                "removed": df.removed,
                "binary": bool(df.is_binary),
                "patch": df.patch,
                "has_secrets_masked": "[REDACTED_SECRET]" in df.patch,
            }
            for df in parsed_files
        ]

        return {
            "success": True,
            "files": files,
            "staged_count": len(files),
        }
    except Exception as e:
        logger.error(f"action_diff error: {e}")
        return {
            "success": False,
            "error": str(e),
            "files": [],
            "staged_count": 0,
        }


def action_stage_all(repo_path: str = ".") -> dict:
    """Indexe l'ensemble des modifications locales (git add -A).

    Format attendu côté Go :
    {"success": bool, "message": str}
    """
    try:
        wrapper = GitWrapper(repo_path)
        # Pendant un conflit, `git add -A` indexerait les fichiers avec leurs
        # marqueurs <<<<<<< et Git les considérerait comme résolus.
        unresolved = wrapper.get_unmerged_paths()
        if unresolved:
            return {
                "success": False,
                "error": (
                    f"Conflits non résolus ({', '.join(unresolved)}) : résolvez-les avant d'indexer, "
                    "sinon les marqueurs de conflit seraient indexés comme une résolution."
                ),
            }
        wrapper.repo.git.add("-A")
        return {
            "success": True,
            "message": "Tous les fichiers ont été indexés (git add -A)",
        }
    except Exception as e:
        logger.error(f"action_stage_all error: {e}")
        return {
            "success": False,
            "error": f"Erreur lors de l'indexation : {e}",
        }


def action_generate_commit(
    repo_path: str = ".",
    feedback: str = "",
    *,
    stream_callback: Callable[[dict[str, Any]], None] | None = None,
) -> dict:
    """Génère une proposition de message de commit via le LLM.

    Format attendu côté Go :
    {"success": bool, "type": str, "scope": str, "subject": str, "body": str, "raw_formatted": str, "metrics": dict}
    """
    start_wall = time.perf_counter()
    try:
        wrapper = GitWrapper(repo_path)
        diff_files = wrapper.get_staged_diff()
        image_changes = wrapper.get_staged_image_changes()
    except Exception as e:
        logger.error(f"action_generate_commit git error: {e}")
        return {"success": False, "error": str(e)}

    if not diff_files:
        return {
            "success": False,
            "error": "Aucune modification indexée (staged) exploitable pour le modèle LLM.",
        }

    reachable, ping_error = check_ollama_reachable(validate_model=True)
    if not reachable:
        logger.warning(f"Serveur Ollama non joignable ou modèle absent : {ping_error}")
        return {
            "success": False,
            "error": ping_error or "Serveur Ollama non joignable.",
        }

    with track_generation(on_progress=stream_callback, stream=stream_callback is not None) as tracker:
        # Les images sont déjà dans diff_files comme binaires sans contenu : on
        # remplace leur entrée par la description du modèle de vision (appelé ici
        # seulement, get_staged_diff() restant sans réseau). Si la description
        # échoue, l'entrée binaire reste : le LLM sait au moins que le fichier a changé.
        all_diff_files = list(diff_files)
        index_by_path = {f.path: i for i, f in enumerate(all_diff_files)}
        for idx, image in enumerate(image_changes, 1):
            tracker.set_phase("vision", detail=f"{image.path} ({idx}/{len(image_changes)})")
            try:
                description = describe_image_change(
                    image.path, image.status, image.new_bytes, old_image=image.old_bytes
                )
            except Exception as e:
                logger.warning(f"Description visuelle de '{image.path}' échouée, gardé comme binaire : {e}")
                continue
            described = DiffFile(
                path=image.path,
                status=image.status,
                added=0,
                removed=0,
                is_binary=False,
                patch=f"[Analyse visuelle] {description}",
            )
            if image.path in index_by_path:
                all_diff_files[index_by_path[image.path]] = described
            else:
                all_diff_files.append(described)

        tracker.set_phase("prompt", detail="Analyse du diff Git...")
        try:
            msg = generate_commit_message(all_diff_files, feedback=feedback)
        except (OllamaCallError, CommitMessageValidationError, ValueError) as e:
            logger.warning(f"Génération commit échouée : {e}")
            metrics = tracker.to_metrics()
            metrics.duration_ms = max(metrics.duration_ms, int((time.perf_counter() - start_wall) * 1000))
            return {"success": False, "error": str(e), "metrics": metrics.to_dict()}
        except Exception as e:
            logger.error(f"Erreur inattendue génération commit : {e}")
            metrics = tracker.to_metrics()
            metrics.duration_ms = max(metrics.duration_ms, int((time.perf_counter() - start_wall) * 1000))
            return {"success": False, "error": f"Erreur inattendue : {e}", "metrics": metrics.to_dict()}

    metrics = tracker.to_metrics()
    if msg.metrics is not None and metrics.total_tokens == 0:
        metrics = msg.metrics
    metrics.duration_ms = max(metrics.duration_ms, int((time.perf_counter() - start_wall) * 1000))

    raw_formatted = f"{msg.type}" + (f"({msg.scope})" if msg.scope else "") + f": {msg.subject}"
    if msg.body:
        raw_formatted += f"\n\n{msg.body}"

    return {
        "success": True,
        "type": msg.type,
        "scope": msg.scope or "",
        "subject": msg.subject,
        "body": msg.body or "",
        "raw_formatted": raw_formatted,
        "metrics": metrics.to_dict(),
    }


def action_apply_commit(repo_path: str = ".", message: str = "") -> dict:
    """Applique le commit Git sur les modifications indexées.

    Format attendu côté Go :
    {"success": bool, "sha": str, "message": str}
    """
    if not message or not message.strip():
        return {
            "success": False,
            "error": "Le message de commit ne peut pas être vide.",
        }

    try:
        wrapper = GitWrapper(repo_path)
        sha = wrapper.commit(message.strip())
        return {
            "success": True,
            "sha": sha,
            "message": f"Commit appliqué avec succès ({sha}).",
        }
    except Exception as e:
        logger.error(f"action_apply_commit error: {e}")
        return {
            "success": False,
            "error": str(e),
        }


def action_push(repo_path: str = ".") -> dict:
    """Pousse les modifications vers le dépôt distant.

    Format attendu côté Go :
    {"success": bool, "message": str}
    """
    try:
        wrapper = GitWrapper(repo_path)
        repo = wrapper.repo
        if not repo.remotes:
            return {
                "success": False,
                "error": "Aucun dépôt distant (remote) configuré pour ce dépôt Git local.",
            }
        _ = repo.git.push()
        return {
            "success": True,
            "message": "Modifications poussées avec succès vers le dépôt distant.",
        }
    except Exception as e:
        logger.error(f"action_push error: {e}")
        return {
            "success": False,
            "error": f"Échec lors du git push : {e}",
        }


def action_release_notes(
    repo_path: str = ".",
    from_tag: str = "",
    to_tag: str = "",
    *,
    stream_callback: Callable[[dict[str, Any]], None] | None = None,
) -> dict:
    """Génère les notes de version entre deux tags.

    Format attendu côté Go :
    {"success": bool, "from_tag": str, "to_tag": str, "markdown": str, "commit_count": int, "metrics": dict}
    """
    start_wall = time.perf_counter()
    if not from_tag:
        from_tag = "v0.1.0"
    if not to_tag:
        to_tag = "HEAD"

    try:
        wrapper = GitWrapper(repo_path)
        commits = wrapper.get_commits_between_tags(from_tag, to_tag)
    except Exception as e:
        logger.error(f"action_release_notes git error: {e}")
        return {
            "success": False,
            "error": str(e),
            "from_tag": from_tag,
            "to_tag": to_tag,
            "markdown": "",
            "commit_count": 0,
        }

    if not commits:
        return {
            "success": True,
            "from_tag": from_tag,
            "to_tag": to_tag,
            "markdown": f"# Release Notes ({from_tag} ➔ {to_tag})\n\nAucun commit trouvé dans cet intervalle.",
            "commit_count": 0,
        }

    # Vérification stricte de joignabilité d'Ollama avant génération (simulée
    # au niveau du transport HTTP en mode MOCK_AI dans ollama_client.llm).
    # validate_model=True : échoue explicitement si OLLAMA_MODEL n'est pas
    # installé sur le serveur, plutôt que de le découvrir après une tentative
    # de génération (erreur HTTP 404 réactive).
    reachable, ping_error = check_ollama_reachable(timeout=3.0, validate_model=True)
    if not reachable:
        logger.warning(f"Serveur Ollama non joignable ou modèle absent pour release-notes : {ping_error}")
        return {
            "success": False,
            "error": ping_error or "Serveur Ollama non joignable.",
            "from_tag": from_tag,
            "to_tag": to_tag,
            "markdown": "",
            "commit_count": 0,
        }

    # Tentative d'inférence LLM (moteur unifié avec action_generate_commit,
    # cf. ollama_client.release_notes). Aucun repli silencieux : un échec
    # (timeout, réponse invalide après retry) doit se voir, pas se faire
    # discrètement remplacer par un tri Regex statique présenté comme une
    # sortie du LLM (success=True sur un contenu qui n'en vient pas).
    with track_generation(on_progress=stream_callback, stream=stream_callback is not None) as tracker:
        tracker.set_phase("prompt", detail=f"Synthèse de {len(commits)} commits...")
        try:
            md_content = generate_release_notes(commits, from_tag, to_tag)
        except Exception as e:
            logger.warning(f"Échec de génération des release notes par Ollama : {e}")
            metrics = tracker.to_metrics()
            metrics.duration_ms = max(metrics.duration_ms, int((time.perf_counter() - start_wall) * 1000))
            return {
                "success": False,
                "error": f"Le serveur LLM n'a pas répondu ou a retourné une réponse invalide : {e}",
                "from_tag": from_tag,
                "to_tag": to_tag,
                "markdown": "",
                "commit_count": len(commits),
                "metrics": metrics.to_dict(),
            }

    metrics = tracker.to_metrics()
    metrics.duration_ms = max(metrics.duration_ms, int((time.perf_counter() - start_wall) * 1000))
    return {
        "success": True,
        "from_tag": from_tag,
        "to_tag": to_tag,
        "markdown": md_content,
        "commit_count": len(commits),
        "metrics": metrics.to_dict(),
    }


def action_sprint_report(
    repo_path: str = ".",
    sprint_number: int = 0,
    since: str = "",
    until: str = "",
    limit: int = 0,
    *,
    stream_callback: Callable[[dict[str, Any]], None] | None = None,
) -> dict:
    """Génère un compte-rendu de sprint structuré sur une plage de dates.

    Format attendu côté Go :
    {"success": bool, "sprint_number": int, "since": str, "until": str,
     "markdown": str, "commit_count": int, "metrics": dict}

    `since` : date de début (ex: "7 days ago", "2024-01-01"). Défaut: "7 days ago".
    `until` : date de fin optionnelle (ex: "now", "2024-01-14").
    `sprint_number` : numéro du sprint (0 = auto depuis le nombre de sprints existants).
    `limit` : max commits à analyser (0 = illimité).
    """
    start_wall = time.perf_counter()
    if not since:
        since = "7 days ago"
    if not until:
        until = "now"
    if sprint_number <= 0:
        sprint_number = 1  # Sera amélioré plus tard

    try:
        wrapper = GitWrapper(repo_path)
        commits = wrapper.get_commits_since(since=since, until=until, limit=limit)
    except Exception as e:
        logger.error(f"action_sprint_report git error: {e}")
        return {"success": False, "error": str(e)}

    if not commits:
        return {
            "success": True,
            "sprint_number": sprint_number,
            "since": since,
            "until": until,
            "markdown": f"# Sprint #{sprint_number}\n\n**Période** : {since} → {until}\n\nAucun commit trouvé sur cette période.",
            "commit_count": 0,
            "metrics": {"duration_ms": int((time.perf_counter() - start_wall) * 1000)},
        }

    # Vérification joignabilité Ollama (même logique que release-notes)
    reachable, ping_error = check_ollama_reachable(timeout=3.0, validate_model=True)
    if not reachable:
        logger.warning(f"Serveur Ollama non joignable pour sprint report : {ping_error}")
        return {
            "success": False,
            "error": ping_error or "Serveur Ollama non joignable.",
            "sprint_number": sprint_number,
            "since": since,
            "until": until,
        }

    with track_generation(on_progress=stream_callback, stream=stream_callback is not None) as tracker:
        tracker.set_phase("prompt", detail=f"Analyse de {len(commits)} commits pour sprint #{sprint_number}")
        try:
            md_content = generate_sprint_report(commits, sprint_number, since, until)
        except Exception as e:
            logger.warning(f"Échec de la génération du sprint report par Ollama : {e}")
            metrics = tracker.to_metrics()
            metrics.duration_ms = max(metrics.duration_ms, int((time.perf_counter() - start_wall) * 1000))
            return {
                "success": False,
                "error": f"Le serveur LLM n'a pas répondu ou a retourné une réponse invalide : {e}",
                "sprint_number": sprint_number,
                "since": since,
                "until": until,
                "metrics": metrics.to_dict(),
            }

    metrics = tracker.to_metrics()
    metrics.duration_ms = max(metrics.duration_ms, int((time.perf_counter() - start_wall) * 1000))
    return {
        "success": True,
        "sprint_number": sprint_number,
        "since": since,
        "until": until,
        "markdown": md_content,
        "commit_count": len(commits),
        "metrics": metrics.to_dict(),
    }


def action_commits(repo_path: str = ".", limit: int = 0) -> dict:
    """Récupère l'historique complet ou récent des commits pour l'interface de sélection.

    Format attendu côté Go :
    {"success": bool, "commits": [{"sha", "message", "author", "date", "tag"}]}
    """
    try:
        wrapper = GitWrapper(repo_path)
        commits = wrapper.get_recent_commits(limit=limit)
        return {
            "success": True,
            "commits": [c.to_dict() for c in commits],
        }
    except Exception as e:
        logger.error(f"action_commits error: {e}")
        return {
            "success": False,
            "error": str(e),
            "commits": [],
        }


# Le résolveur doit voir les sections en entier : une section tronquée produirait
# une résolution qui ampute le fichier. 200 000 caractères restent loin de la
# fenêtre de contexte du modèle (262K tokens).
_RESOLVE_MAX_CHARS = 200_000


def action_list_conflicts(repo_path: str = ".") -> dict:
    """Liste les fichiers en conflit de merge (ou rebase, cherry-pick...).

    Format attendu côté Go :
    {"success": bool, "operation": str, "in_progress": bool, "merge_message": str,
     "conflicts": [{"path", "conflict_type", "resolution_supported", "is_binary",
                    "reason", "section_count"}]}

    `merge_message` est le message préparé par Git (ex: "Merge branch 'feature'"),
    à proposer pour le commit qui termine le merge.
    """
    try:
        wrapper = GitWrapper(repo_path)
        state = wrapper.get_git_state()
        conflict_files = wrapper.get_conflict_files()
        merge_message = wrapper.get_merge_message()
    except Exception as e:
        logger.error(f"action_list_conflicts error: {e}")
        return {"success": False, "error": str(e), "conflicts": []}

    return {
        "success": True,
        "operation": state.operation,
        "in_progress": state.in_progress,
        "merge_message": merge_message,
        "conflicts": [
            {
                "path": cf.path,
                "conflict_type": cf.conflict_type,
                "resolution_supported": cf.resolution_supported,
                "is_binary": cf.is_binary,
                "reason": cf.reason,
                "section_count": len(cf.sections),
            }
            for cf in conflict_files
        ],
    }


def action_resolve_conflict(
    repo_path: str = ".",
    file_path: str = "",
    *,
    stream_callback: Callable[[dict[str, Any]], None] | None = None,
) -> dict:
    """Propose une résolution LLM pour chaque section de conflit d'un fichier.

    N'écrit jamais sur disque : la proposition doit être relue et validée
    dans l'interface avant tout appel à `apply-conflict`.

    Format attendu côté Go :
    {"success": bool, "file_path": str,
     "sections": [{"section_index", "start_line", "end_line", "base", "ours", "theirs",
                   "resolved_code", "explanation"}],
     "resolved_full_content": str, "metrics": dict}

    Avec `stream_callback`, la progression (tokens, durée, section en cours)
    est émise en temps réel, comme pour la génération de commit.
    """
    start_wall = time.perf_counter()
    if not file_path.strip():
        return {"success": False, "error": "Le paramètre --file (fichier en conflit) est requis."}

    try:
        wrapper = GitWrapper(repo_path)
        conflict_files = wrapper.get_conflict_files(max_chars=_RESOLVE_MAX_CHARS)
    except Exception as e:
        logger.error(f"action_resolve_conflict git error: {e}")
        return {"success": False, "error": str(e)}

    conflict = next((cf for cf in conflict_files if cf.path == file_path), None)
    if conflict is None:
        return {"success": False, "error": f"'{file_path}' n'est pas un fichier en conflit dans ce dépôt."}
    if not conflict.resolution_supported:
        return {"success": False, "error": f"Résolution assistée impossible pour '{file_path}' : {conflict.reason}."}
    if conflict.truncated:
        return {"success": False, "error": f"Conflit trop volumineux dans '{file_path}' pour être résolu par l'IA."}

    reachable, ping_error = check_ollama_reachable(validate_model=True)
    if not reachable:
        logger.warning(f"Serveur Ollama non joignable ou modèle absent : {ping_error}")
        return {"success": False, "error": ping_error or "Serveur Ollama non joignable."}

    sections_out: list[dict] = []
    resolved_codes: list[str] = []
    total_sections = len(conflict.sections)
    with track_generation(on_progress=stream_callback, stream=stream_callback is not None) as tracker:
        try:
            for idx, section in enumerate(conflict.sections, 1):
                tracker.set_phase("prompt", detail=f"Section {idx}/{total_sections} de {file_path}")
                resolution = suggest_conflict_resolution(section)
                resolved_codes.append(resolution.resolved_code)
                sections_out.append({
                    "section_index": section.section_index,
                    "start_line": section.start_line,
                    "end_line": section.end_line,
                    "base": section.base or "",
                    "ours": section.ours,
                    "theirs": section.theirs,
                    "resolved_code": resolution.resolved_code,
                    "explanation": resolution.explanation,
                })
            resolved_full_content = wrapper.build_resolved_file_content(file_path, conflict.sections, resolved_codes)
        except (OllamaCallError, ConflictResolutionError, ValueError) as e:
            logger.warning(f"Résolution de conflit échouée pour '{file_path}' : {e}")
            return {"success": False, "error": str(e), "metrics": _wall_metrics(tracker, start_wall)}
        except Exception as e:
            logger.error(f"Erreur inattendue résolution de conflit : {e}")
            return {"success": False, "error": f"Erreur inattendue : {e}", "metrics": _wall_metrics(tracker, start_wall)}

    return {
        "success": True,
        "file_path": file_path,
        "sections": sections_out,
        "resolved_full_content": resolved_full_content,
        "metrics": _wall_metrics(tracker, start_wall),
    }


def _wall_metrics(tracker: Any, start_wall: float) -> dict:
    """Métriques du tracker, avec une durée au moins égale au temps réel écoulé."""
    metrics = tracker.to_metrics()
    metrics.duration_ms = max(metrics.duration_ms, int((time.perf_counter() - start_wall) * 1000))
    return metrics.to_dict()


def action_apply_conflict(repo_path: str = ".", file_path: str = "", content_file: str = "") -> dict:
    """Écrit la résolution validée par l'utilisateur et marque le conflit résolu.

    Le contenu est lu depuis un fichier (`--resolved-content-file`) et non
    passé en argument : un fichier source entier dépasserait vite la limite
    de longueur d'une ligne de commande (~32 000 caractères sous Windows).

    Format attendu côté Go :
    {"success": bool, "message": str}
    """
    if not file_path.strip():
        return {"success": False, "error": "Le paramètre --file (fichier en conflit) est requis."}
    if not content_file.strip():
        return {"success": False, "error": "Le paramètre --resolved-content-file est requis."}

    try:
        resolved_content = Path(content_file).read_bytes().decode("utf-8")
    except Exception as e:
        return {"success": False, "error": f"Impossible de lire le contenu résolu ('{content_file}') : {e}"}

    try:
        wrapper = GitWrapper(repo_path)
        wrapper.apply_conflict_resolution(file_path, resolved_content)
    except Exception as e:
        logger.error(f"action_apply_conflict error: {e}")
        return {"success": False, "error": str(e)}

    return {
        "success": True,
        "message": f"Résolution appliquée : '{file_path}' est marqué comme résolu (git add).",
    }


def action_take_side(repo_path: str = ".", file_path: str = "", side: str = "") -> dict:
    """Résout un conflit en gardant entièrement une version du fichier.

    `side` : "ours" (version de la branche courante) ou "theirs" (version
    entrante). Seule résolution possible pour un conflit binaire ou de
    suppression. À n'appeler qu'après confirmation de l'utilisateur.

    Format attendu côté Go :
    {"success": bool, "message": str, "result": "kept" | "deleted"}
    """
    if not file_path.strip():
        return {"success": False, "error": "Le paramètre --file (fichier en conflit) est requis."}
    try:
        wrapper = GitWrapper(repo_path)
        result = wrapper.resolve_with_side(file_path, side)
    except Exception as e:
        logger.error(f"action_take_side error: {e}")
        return {"success": False, "error": str(e)}

    version = "votre version" if side == "ours" else "la version entrante"
    detail = "fichier supprimé" if result == "deleted" else f"{version} conservée"
    return {
        "success": True,
        "result": result,
        "message": f"'{file_path}' résolu ({detail}) et marqué comme résolu (git add).",
    }


def action_abort_operation(repo_path: str = ".") -> dict:
    """Annule le merge / rebase / cherry-pick / revert en cours (`git <op> --abort`).

    Revient à l'état d'avant l'opération. À n'appeler qu'après confirmation.

    Format attendu côté Go :
    {"success": bool, "message": str, "operation": str}
    """
    try:
        wrapper = GitWrapper(repo_path)
        operation = wrapper.abort_operation()
    except Exception as e:
        logger.error(f"action_abort_operation error: {e}")
        return {"success": False, "error": str(e)}
    return {
        "success": True,
        "operation": operation,
        "message": f"{operation} annulé : le dépôt est revenu à l'état d'avant l'opération.",
    }


def action_branches(repo_path: str = ".") -> dict:
    """Liste les branches pouvant être intégrées dans la branche courante.

    Format attendu côté Go :
    {"success": bool, "current": str, "local": [str], "remote": [str]}
    """
    try:
        return {"success": True, **GitWrapper(repo_path).list_branches()}
    except Exception as e:
        logger.error(f"action_branches error: {e}")
        return {"success": False, "error": str(e)}


def action_analyze_integration(repo_path: str = ".", target: str = "") -> dict:
    """Analyse l'intégration de `target` dans la branche courante, sans rien modifier.

    Format attendu côté Go :
    {"success": bool, "current_branch": str, "target": str, "ahead": int, "behind": int,
     "can_fast_forward": bool, "current_published": bool, "uses_merge_commits": bool,
     "blockers": [str], "recommended": "merge" | "rebase" | "none", "reason": str}
    """
    if not target.strip():
        return {"success": False, "error": "Le paramètre --target (branche à intégrer) est requis."}
    try:
        return {"success": True, **GitWrapper(repo_path).analyze_integration(target)}
    except Exception as e:
        logger.error(f"action_analyze_integration error: {e}")
        return {"success": False, "error": str(e)}


def action_integrate(repo_path: str = ".", target: str = "", strategy: str = "") -> dict:
    """Intègre `target` dans la branche courante par merge ou rebase.

    À n'appeler qu'après confirmation de l'utilisateur. En cas de conflit,
    l'opération reste en cours pour l'écran de résolution des conflits.

    Format attendu côté Go :
    {"success": bool, "strategy": str, "status": "up_to_date" | "done" | "conflicts",
     "sha": str, "conflict_count": int, "message": str}
    """
    if not target.strip():
        return {"success": False, "error": "Le paramètre --target (branche à intégrer) est requis."}
    try:
        result = GitWrapper(repo_path).integrate_branch(target, strategy)
    except Exception as e:
        logger.error(f"action_integrate error: {e}")
        return {"success": False, "error": str(e)}
    return {"success": True, "strategy": strategy, **result, "message": _integration_message(result, strategy, target)}


def action_continue_rebase(repo_path: str = ".") -> dict:
    """Poursuit le rebase en cours une fois les conflits de l'étape courante résolus.

    Format attendu côté Go : identique à `integrate` (strategy = "rebase").
    """
    try:
        result = GitWrapper(repo_path).continue_rebase()
    except Exception as e:
        logger.error(f"action_continue_rebase error: {e}")
        return {"success": False, "error": str(e)}
    return {"success": True, "strategy": "rebase", **result, "message": _integration_message(result, "rebase", "")}


def _integration_message(result: dict, strategy: str, target: str) -> str:
    """Message lisible pour le résultat d'un merge / rebase."""
    status = result.get("status")
    if status == "up_to_date":
        return f"Rien à intégrer : la branche contient déjà '{target}'."
    if status == "conflicts":
        return (f"{result.get('conflict_count', 0)} fichier(s) en conflit : le {strategy} est en pause "
                "en attendant leur résolution.")
    if result.get("fast_forward"):
        return f"'{target}' intégrée par avance rapide ({result.get('sha', '')})."
    return f"{strategy.capitalize()} terminé ({result.get('sha', '')})."


def action_save_config(base_url: str = "", model: str = "", timeout: str = "", language: str = "") -> dict:
    """Action de notification de la sauvegarde de configuration.

    Format attendu côté Go :
    {"success": bool, "message": str}
    """
    return {
        "success": True,
        "message": "Configuration notifiée avec succès au backend Python.",
    }


def action_list_review_targets(repo_path: str = ".") -> dict:
    """Liste les Pull Requests ouvertes (si gh dispo) et les branches du dépôt.

    Format attendu côté Go :
    {"success": bool, "gh_available": bool, "gh_warning": str, "prs": [...],
     "local_branches": [str], "remote_branches": [str], "current_branch": str,
     "recommended_base": str}
    """
    try:
        return list_review_targets(repo_path)
    except Exception as e:
        logger.error(f"action_list_review_targets error: {e}")
        return {
            "success": False,
            "error": str(e),
            "gh_available": False,
            "prs": [],
            "local_branches": [],
            "remote_branches": [],
            "current_branch": "",
            "recommended_base": "",
        }


def action_review_pr(
    repo_path: str = ".",
    *,
    base_ref: str = "",
    head_ref: str = "",
    pr_number: int = 0,
    run_checks: bool = False,
    check_cmd: str = "",
    use_worktree: bool = True,
    stream_callback: Callable[[dict[str, Any]], None] | None = None,
) -> dict:
    """Analyse une branche ou Pull Request et génère une review structurée via le LLM."""
    start_wall = time.perf_counter()

    reachable, ping_error = check_ollama_reachable(validate_model=True)
    if not reachable:
        logger.warning(f"Serveur Ollama non joignable ou modèle absent : {ping_error}")
        return {
            "success": False,
            "error": ping_error or "Serveur Ollama non joignable.",
        }

    with track_generation(on_progress=stream_callback, stream=stream_callback is not None) as tracker:
        detail = f"PR #{pr_number}" if pr_number > 0 else f"{base_ref}...{head_ref}"
        tracker.set_phase("prompt", detail=f"Analyse de {detail}...")
        try:
            result = review_pr(
                repo_path,
                base_ref=base_ref,
                head_ref=head_ref,
                pr_number=pr_number,
                run_checks=run_checks,
                check_cmd=check_cmd,
                use_worktree=use_worktree,
            )
        except Exception as e:
            logger.warning(f"Échec de la review PR : {e}")
            metrics = tracker.to_metrics()
            metrics.duration_ms = max(metrics.duration_ms, int((time.perf_counter() - start_wall) * 1000))
            return {
                "success": False,
                "error": str(e),
                "base_ref": base_ref,
                "head_ref": head_ref,
                "pr_number": pr_number,
                "metrics": metrics.to_dict(),
            }

    metrics = tracker.to_metrics()
    metrics.duration_ms = max(metrics.duration_ms, int((time.perf_counter() - start_wall) * 1000))
    result["metrics"] = metrics.to_dict()
    return result


def action_publish_pr_review(
    repo_path: str = ".",
    *,
    pr_number: int = 0,
    verdict: str = "",
    body_file: str = "",
    message: str = "",
) -> dict:
    """Publie une review validée sur GitHub via `gh pr review` (action explicite uniquement)."""
    body = message
    if body_file.strip():
        try:
            body = Path(body_file).read_text(encoding="utf-8")
        except Exception as e:
            return {"success": False, "error": f"Impossible de lire le fichier de review '{body_file}' : {e}"}

    try:
        return publish_pr_review(
            repo_path,
            pr_number=pr_number,
            verdict=verdict,
            body=body,
        )
    except Exception as e:
        logger.error(f"action_publish_pr_review error: {e}")
        return {"success": False, "error": str(e)}


def action_ping_ollama() -> dict:
    """Teste la connexion avec le serveur Ollama.

    Délègue l'intégralité du diagnostic (vérification, mesure de latence et
    récupération des modèles installés) à la fonction de ping unifiée.

    Format attendu côté Go :
    {"success": bool, "reachable": bool, "latency_ms": int, "installed_models": [str]}
    """
    return check_ollama_reachable(timeout=3.0, fetch_models=True).to_dict()


def action_list_pr_branches(repo_path: str = ".") -> dict:
    """Liste les branches candidates pour une Pull Request et l'état de `gh`."""
    try:
        wrapper = GitWrapper(repo_path)
        current_branch = wrapper.get_current_branch()
        base_branches = wrapper.list_base_branches()
        default_base = base_branches[0] if base_branches else ""
        is_pushed = wrapper.is_branch_pushed(current_branch)
        gh_available, gh_authenticated, gh_error = check_gh_status(repo_path)
        return {
            "success": True,
            "current_branch": current_branch,
            "is_pushed": is_pushed,
            "default_base": default_base,
            "base_branches": base_branches,
            "gh_available": gh_available,
            "gh_authenticated": gh_authenticated,
            "gh_error": gh_error,
        }
    except Exception as e:
        logger.error(f"action_list_pr_branches error: {e}")
        return {
            "success": False,
            "error": str(e),
            "current_branch": "",
            "is_pushed": False,
            "default_base": "",
            "base_branches": [],
            "gh_available": False,
            "gh_authenticated": False,
        }


def action_generate_pr(
    repo_path: str = ".",
    base_branch: str = "",
    feedback: str = "",
    *,
    stream_callback: Callable[[dict[str, Any]], None] | None = None,
) -> dict:
    """Génère le titre et la description d'une Pull Request via le LLM."""
    try:
        wrapper = GitWrapper(repo_path)
        head_branch = wrapper.get_current_branch()
        target_base = base_branch.strip()
        if not target_base:
            candidates = wrapper.list_base_branches()
            if not candidates:
                return {
                    "success": False,
                    "error": "Aucune branche cible disponible pour créer une Pull Request.",
                }
            target_base = candidates[0]

        if head_branch == target_base:
            return {
                "success": False,
                "error": f"La branche courante ('{head_branch}') est identique à la branche cible ('{target_base}').",
            }

        commits = wrapper.get_commits_between(target_base, "HEAD")
        if not commits:
            return {
                "success": False,
                "error": f"Aucun commit d'écart entre '{target_base}' et '{head_branch}'.",
            }

        diff_summary = wrapper.get_diff_summary_between(target_base, "HEAD")

        with track_generation(on_progress=stream_callback, stream=stream_callback is not None) as tracker:
            proposal = generate_pr_description(
                commits=commits,
                diff_summary=diff_summary,
                head_branch=head_branch,
                base_branch=target_base,
                feedback=feedback,
            )
            metrics = tracker.to_metrics()

        return {
            "success": True,
            "title": proposal.title,
            "body": proposal.body,
            "base_branch": target_base,
            "head_branch": head_branch,
            "commit_count": len(commits),
            "metrics": metrics.to_dict(),
        }
    except (OllamaCallError, PRGenerationError, ValueError) as e:
        logger.error(f"action_generate_pr error: {e}")
        return {"success": False, "error": str(e)}
    except Exception as e:
        logger.error(f"action_generate_pr unexpected error: {e}")
        return {"success": False, "error": str(e)}


def action_create_pr(
    repo_path: str = ".",
    base_branch: str = "",
    title: str = "",
    body: str = "",
    body_file: str = "",
    draft: bool = False,
    reviewers: str = "",
    labels: str = "",
) -> dict:
    """Crée une Pull Request sur GitHub via `gh pr create`."""
    resolved_body = body
    if body_file.strip():
        try:
            resolved_body = Path(body_file).read_text(encoding="utf-8")
        except OSError as e:
            return {"success": False, "error": f"Impossible de lire le corps de la PR : {e}"}

    reviewer_list = [r.strip() for r in reviewers.split(",") if r.strip()] if reviewers else []
    label_list = [l.strip() for l in labels.split(",") if l.strip()] if labels else []

    try:
        return create_pull_request(
            repo_path=repo_path,
            base_branch=base_branch,
            title=title,
            body=resolved_body,
            draft=draft,
            reviewers=reviewer_list,
            labels=label_list,
        )
    except Exception as e:
        logger.error(f"action_create_pr error: {e}")
        return {"success": False, "error": str(e)}


def action_check_env() -> dict:
    """Vérifie l'intégrité de l'environnement Python et du module applicatif.

    Format attendu côté Go :
    {"success": bool, "version": str, "executable": str, "status": str}
    """
    return {
        "success": True,
        "version": sys.version.split()[0],
        "executable": sys.executable,
        "status": "ready",
    }


def main() -> None:
    # Sous Windows, stdout redirigé vers un pipe est encodé en cp1252 : le client
    # Go, qui lit de l'UTF-8, afficherait alors "�" à la place des accents.
    sys.stdout.reconfigure(encoding="utf-8")

    # Issue #83 : un SIGINT/SIGTERM reçu pendant une génération coupe la
    # requête Ollama en cours au lieu de tuer brutalement le sous-processus.
    install_signal_handlers()

    parser = argparse.ArgumentParser(description="Service Core CLI pour Gitelligence")
    parser.add_argument("--action", required=True, help="Action à exécuter")
    parser.add_argument("--repo", default=".", help="Chemin vers le dépôt Git cible")
    parser.add_argument("--feedback", default="", help="Consigne utilisateur pour réviser le commit")
    parser.add_argument("--message", default="", help="Message de commit à appliquer")
    parser.add_argument("--from", dest="from_tag", default="", help="Tag ou révision de départ")
    parser.add_argument("--to", dest="to_tag", default="", help="Tag ou révision d'arrivée")
    parser.add_argument("--base-url", default="", help="URL du serveur Ollama")
    parser.add_argument("--model", default="", help="Nom du modèle Ollama")
    parser.add_argument("--timeout", default="", help="Timeout en secondes")
    parser.add_argument("--language", default="", help="Langue de l'application")
    parser.add_argument("--limit", type=int, default=0, help="Nombre maximal de commits à extraire (0 pour tous)")
    parser.add_argument(
        "--stream",
        action="store_true",
        help="Émet les événements de progression NDJSON (tokens/durée) sur stdout avant l'objet résultat",
    )
    parser.add_argument("--file", default="", help="Chemin (relatif au dépôt) du fichier en conflit")
    parser.add_argument("--resolved-content-file", default="", help="Fichier contenant la résolution validée à écrire")
    parser.add_argument("--side", default="", help="Version à garder pour un conflit : ours ou theirs")
    parser.add_argument("--target", default="", help="Branche à intégrer dans la branche courante")
    parser.add_argument("--strategy", default="", help="Stratégie d'intégration : merge ou rebase")
    # Sprint report args
    parser.add_argument("--sprint-number", type=int, default=0, help="Numéro du sprint (0 = auto)")
    parser.add_argument("--since", default="", help="Date de début (ex: 7 days ago, 2024-01-01)")
    parser.add_argument("--until", default="", help="Date de fin (ex: now, 2024-01-14)")
    # PR review & PR creation args (--base et --body-file sont partagés)
    parser.add_argument(
        "--base",
        dest="base_ref",
        default="",
        help="Branche ou révision de base pour la review ou la Pull Request",
    )
    parser.add_argument("--head", dest="head_ref", default="", help="Branche ou révision cible pour la review")
    parser.add_argument("--pr-number", type=int, default=0, help="Numéro de la Pull Request GitHub")
    parser.add_argument("--run-checks", action="store_true", help="Exécute une commande de vérification avant la review")
    parser.add_argument("--check-cmd", default="", help="Commande de vérification (tests/lint) à exécuter")
    parser.add_argument(
        "--use-worktree",
        action=argparse.BooleanOptionalAction,
        default=True,
        help="Isole les vérifications dans une worktree temporaire (activé par défaut)",
    )
    parser.add_argument("--verdict", default="", help="Verdict de la review : approve, request-changes ou comment")
    parser.add_argument(
        "--body-file",
        default="",
        help="Fichier Markdown contenant le corps de la review ou de la Pull Request",
    )
    parser.add_argument("--title", default="", help="Titre de la Pull Request")
    parser.add_argument("--body", default="", help="Corps Markdown de la Pull Request")
    parser.add_argument("--draft", action="store_true", help="Créer la Pull Request en mode brouillon (draft)")
    parser.add_argument("--reviewers", default="", help="Reviewers séparés par des virgules")
    parser.add_argument("--labels", default="", help="Labels séparés par des virgules")

    args = parser.parse_args()

    def _emit_stream_event(event: dict[str, Any]) -> None:
        print(json.dumps(event, ensure_ascii=False), flush=True)

    stream_cb = _emit_stream_event if args.stream else None
    if args.stream and hasattr(sys.stdout, "reconfigure"):
        sys.stdout.reconfigure(line_buffering=True)

    handlers = {
        "status": lambda: action_status(args.repo),
        "diff": lambda: action_diff(args.repo),
        "stage-all": lambda: action_stage_all(args.repo),
        "generate-commit": lambda: action_generate_commit(args.repo, feedback=args.feedback, stream_callback=stream_cb),
        "apply-commit": lambda: action_apply_commit(args.repo, message=args.message),
        "push": lambda: action_push(args.repo),
        "commits": lambda: action_commits(args.repo, limit=args.limit),
        "release-notes": lambda: action_release_notes(
            args.repo, from_tag=args.from_tag, to_tag=args.to_tag, stream_callback=stream_cb
        ),
        "list-conflicts": lambda: action_list_conflicts(args.repo),
        "resolve-conflict": lambda: action_resolve_conflict(args.repo, file_path=args.file, stream_callback=stream_cb),
        "apply-conflict": lambda: action_apply_conflict(
            args.repo, file_path=args.file, content_file=args.resolved_content_file
        ),
        "take-side": lambda: action_take_side(args.repo, file_path=args.file, side=args.side),
        "abort-operation": lambda: action_abort_operation(args.repo),
        "sprint-report": lambda: action_sprint_report(
            args.repo,
            sprint_number=args.sprint_number,
            since=args.since,
            until=args.until,
            stream_callback=stream_cb,
        ),
        "branches": lambda: action_branches(args.repo),
        "analyze-integration": lambda: action_analyze_integration(args.repo, target=args.target),
        "integrate": lambda: action_integrate(args.repo, target=args.target, strategy=args.strategy),
        "continue-rebase": lambda: action_continue_rebase(args.repo),
        "list-review-targets": lambda: action_list_review_targets(args.repo),
        "review-pr": lambda: action_review_pr(
            args.repo,
            base_ref=args.base_ref,
            head_ref=args.head_ref,
            pr_number=args.pr_number,
            run_checks=args.run_checks,
            check_cmd=args.check_cmd,
            use_worktree=args.use_worktree,
            stream_callback=stream_cb,
        ),
        "publish-pr-review": lambda: action_publish_pr_review(
            args.repo,
            pr_number=args.pr_number,
            verdict=args.verdict,
            body_file=args.body_file,
            message=args.message,
        ),
        "list-pr-branches": lambda: action_list_pr_branches(args.repo),
        "generate-pr": lambda: action_generate_pr(
            args.repo, base_branch=args.base_ref, feedback=args.feedback, stream_callback=stream_cb
        ),
        "create-pr": lambda: action_create_pr(
            args.repo,
            base_branch=args.base_ref,
            title=args.title,
            body=args.body,
            body_file=args.body_file,
            draft=args.draft,
            reviewers=args.reviewers,
            labels=args.labels,
        ),
        "save-config": lambda: action_save_config(args.base_url, args.model, args.timeout),
        "ping-ollama": action_ping_ollama,
        "check-env": action_check_env,
    }

    handler = handlers.get(args.action)
    if handler is None:
        # Toujours sortir avec le code 0 : le Go (python_client.go) ignore
        # entierement stdout si le process sort en code != 0, donc ce
        # message d'erreur n'atteindrait jamais l'utilisateur.
        result = {"success": False, "error": f"action inconnue: {args.action}"}
        payload = {"event": "result", "data": result} if args.stream else result
        print(json.dumps(payload, ensure_ascii=False), flush=True)
        return

    try:
        result = handler()
    except (CancelledByUserError, KeyboardInterrupt) as e:
        result = {"success": False, "cancelled": True, "error": str(e) or "génération annulée par l'utilisateur"}
    except Exception as e:
        logger.exception(f"Erreur non rattrapée dans le handler {args.action}: {e}")
        result = {"success": False, "error": str(e)}

    if is_interrupted() and not result.get("cancelled"):
        result["cancelled"] = True
        result["success"] = False
        result.setdefault("error", "génération annulée par l'utilisateur")

    payload = {"event": "result", "data": result} if args.stream else result
    print(json.dumps(payload, ensure_ascii=False), flush=True)


if __name__ == "__main__":
    main()

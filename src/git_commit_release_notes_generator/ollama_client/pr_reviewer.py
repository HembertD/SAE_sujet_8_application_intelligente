"""Génération de review de branche ou de Pull Request via LLM (module C).

Contrat : reçoit les métadonnées de la revue (base, head, commits, diff et
résultat éventuel des vérifications locales) et retourne un dictionnaire validé
contenant `summary`, `positives`, `blocking_issues`, `suggestions`, `verdict`
et `markdown`.

Même rigueur que `generate_commit_message()` et `generate_release_notes()` :
sortie JSON contrainte côté serveur, validation métier stricte, et retry unique
sur JSON malformé ou schéma invalide.
"""
from __future__ import annotations

import json
import logging
from pathlib import Path
from typing import Any

from git_commit_release_notes_generator.ollama_client import llm
from git_commit_release_notes_generator.ollama_client.exceptions import (
    MalformedResponseError,
    PRReviewError,
)

logger = logging.getLogger(__name__)

_PROMPT_PATH = Path(__file__).parent / "prompts" / "pr_review_system.txt"

VALID_VERDICTS = ("approve", "request-changes", "comment")

_JSON_SCHEMA = {
    "type": "object",
    "properties": {
        "summary": {"type": "string"},
        "positives": {"type": "array", "items": {"type": "string"}},
        "blocking_issues": {"type": "array", "items": {"type": "string"}},
        "suggestions": {"type": "array", "items": {"type": "string"}},
        "verdict": {"type": "string", "enum": list(VALID_VERDICTS)},
        "markdown": {"type": "string"},
    },
    "required": [
        "summary",
        "positives",
        "blocking_issues",
        "suggestions",
        "verdict",
        "markdown",
    ],
    "additionalProperties": False,
}


def generate_pr_review(
    *,
    base_ref: str,
    head_ref: str,
    commits: list[str],
    diff_text: str,
    pr_title: str = "",
    pr_number: int = 0,
    check_summary: dict[str, Any] | None = None,
) -> dict[str, Any]:
    """Génère un rapport de review structuré pour une branche ou Pull Request.

    Un seul retry est tenté si la réponse est non-JSON ou invalide. En cas de
    second échec, lève `PRReviewError`.
    """
    if not diff_text.strip() and not commits:
        raise ValueError("generate_pr_review() nécessite au moins un commit ou un diff non vide.")

    system_prompt = _PROMPT_PATH.read_text(encoding="utf-8")
    user_prompt = _build_review_prompt(
        base_ref=base_ref,
        head_ref=head_ref,
        commits=commits,
        diff_text=diff_text,
        pr_title=pr_title,
        pr_number=pr_number,
        check_summary=check_summary,
    )
    messages: list[dict[str, str]] = [
        {"role": "system", "content": system_prompt},
        {"role": "user", "content": user_prompt},
    ]

    last_error: str | None = None
    for attempt in range(2):
        if attempt == 1:
            messages.append(
                {
                    "role": "user",
                    "content": (
                        f"Ta réponse précédente est invalide : {last_error}. "
                        "Corrige-la et renvoie uniquement un JSON conforme au schéma."
                    ),
                }
            )

        try:
            raw = llm.call_chat_json(messages, _JSON_SCHEMA)
        except MalformedResponseError as e:
            last_error = f"réponse non-JSON malgré le format contraint ({e.content!r})"
            logger.warning("Review PR invalide (%s), tentative de retry.", last_error)
            messages.append({"role": "assistant", "content": e.content})
            continue

        error = _validate(raw)
        if error is None:
            return _normalize(raw, base_ref=base_ref, head_ref=head_ref, pr_number=pr_number)

        last_error = error
        logger.warning("Review PR invalide (%s), tentative de retry.", error)
        messages.append({"role": "assistant", "content": json.dumps(raw, ensure_ascii=False)})

    raise PRReviewError(f"Échec de la génération de la review après retry : {last_error}")


def _build_review_prompt(
    *,
    base_ref: str,
    head_ref: str,
    commits: list[str],
    diff_text: str,
    pr_title: str = "",
    pr_number: int = 0,
    check_summary: dict[str, Any] | None = None,
) -> str:
    """Construit le prompt utilisateur contenant le contexte complet de la review."""
    sections: list[str] = []

    header = f"Comparaison demandée : `{base_ref}...{head_ref}`"
    if pr_number > 0:
        header += f" (Pull Request #{pr_number}"
        if pr_title:
            header += f" : {pr_title}"
        header += ")"
    sections.append(header)

    if commits:
        commits_block = "\n".join(f"- {c}" for c in commits)
        sections.append(f"## Commits ({len(commits)})\n{commits_block}")

    if check_summary is not None:
        cmd = check_summary.get("command", "")
        exit_code = check_summary.get("exit_code")
        passed = check_summary.get("passed", False)
        status_label = "SUCCÈS" if passed else f"ÉCHEC (code {exit_code})"
        output = str(check_summary.get("output", "")).strip()
        check_block = f"## Vérifications locales (`{cmd}`)\nStatut : {status_label}"
        if output:
            check_block += f"\n```\n{output}\n```"
        sections.append(check_block)

    sections.append(f"## Diff\n```diff\n{diff_text.strip()}\n```")
    return "\n\n".join(sections)


def _validate(raw: dict[str, Any]) -> str | None:
    """Retourne None si `raw` respecte le contrat de review, sinon un message d'erreur."""
    if not isinstance(raw, dict):
        return "réponse non-objet"

    summary = raw.get("summary")
    if not isinstance(summary, str) or not summary.strip():
        return "summary manquant ou vide"

    verdict = raw.get("verdict")
    if not isinstance(verdict, str) or verdict.strip() not in VALID_VERDICTS:
        return f"verdict invalide ({verdict!r}), attendu : {', '.join(VALID_VERDICTS)}"

    for field in ("positives", "blocking_issues", "suggestions"):
        val = raw.get(field)
        if not isinstance(val, list) or not all(isinstance(item, str) for item in val):
            return f"champ {field} doit être une liste de chaînes"

    markdown = raw.get("markdown")
    if not isinstance(markdown, str) or not markdown.strip():
        return "markdown manquant ou vide"

    return None


def _normalize(
    raw: dict[str, Any],
    *,
    base_ref: str,
    head_ref: str,
    pr_number: int = 0,
) -> dict[str, Any]:
    """Nettoie les champs validés et garantit un dictionnaire homogène."""
    summary = raw["summary"].strip()
    positives = [item.strip() for item in raw["positives"] if item.strip()]
    blocking_issues = [item.strip() for item in raw["blocking_issues"] if item.strip()]
    suggestions = [item.strip() for item in raw["suggestions"] if item.strip()]
    verdict = raw["verdict"].strip()
    markdown = raw["markdown"].strip()

    if not markdown:
        markdown = format_review_markdown(
            summary=summary,
            positives=positives,
            blocking_issues=blocking_issues,
            suggestions=suggestions,
            verdict=verdict,
            base_ref=base_ref,
            head_ref=head_ref,
            pr_number=pr_number,
        )

    return {
        "summary": summary,
        "positives": positives,
        "blocking_issues": blocking_issues,
        "suggestions": suggestions,
        "verdict": verdict,
        "markdown": markdown,
    }


def format_review_markdown(
    *,
    summary: str,
    positives: list[str],
    blocking_issues: list[str],
    suggestions: list[str],
    verdict: str,
    base_ref: str = "",
    head_ref: str = "",
    pr_number: int = 0,
) -> str:
    """Formate une review structurée en document Markdown lisible."""
    title = f"# Review PR #{pr_number}" if pr_number > 0 else "# Review de branche"
    if base_ref and head_ref:
        title += f" (`{base_ref}...{head_ref}`)"

    verdict_labels = {
        "approve": "Approuvé (`approve`)",
        "request-changes": "Modifications demandées (`request-changes`)",
        "comment": "Commentaire (`comment`)",
    }

    lines = [
        title,
        "",
        f"**Verdict :** {verdict_labels.get(verdict, verdict)}",
        "",
        "## Résumé",
        summary,
        "",
        "## Points positifs",
    ]
    if positives:
        lines.extend(f"- {item}" for item in positives)
    else:
        lines.append("- Aucun point positif spécifique relevé.")

    lines.extend(["", "## Points bloquants"])
    if blocking_issues:
        lines.extend(f"- {item}" for item in blocking_issues)
    else:
        lines.append("- Aucun point bloquant identifié.")

    lines.extend(["", "## Suggestions"])
    if suggestions:
        lines.extend(f"- {item}" for item in suggestions)
    else:
        lines.append("- Aucune suggestion complémentaire.")

    return "\n".join(lines)

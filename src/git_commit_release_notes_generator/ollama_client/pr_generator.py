"""Génération du titre et de la description d'une Pull Request via LLM (module C).

Contrat : liste de commits + résumé de diff entre `<base>...<head>` -> `PRProposal`
(titre + corps Markdown structuré en français). Sortie JSON contrainte côté
serveur avec retry unique sur JSON malformé ou champ vide.
"""
from __future__ import annotations

from dataclasses import dataclass, field
import json
import logging
from pathlib import Path
from typing import Any

from git_commit_release_notes_generator.models import GenerationMetrics
from git_commit_release_notes_generator.ollama_client import llm
from git_commit_release_notes_generator.ollama_client.exceptions import (
    MalformedResponseError,
    PRGenerationError,
)

logger = logging.getLogger(__name__)

_PROMPT_PATH = Path(__file__).parent / "prompts" / "pr_description_system.txt"

_JSON_SCHEMA = {
    "type": "object",
    "properties": {
        "title": {"type": "string"},
        "body": {"type": "string"},
    },
    "required": ["title", "body"],
    "additionalProperties": False,
}


@dataclass
class PRProposal:
    """Proposition de titre et de description Markdown pour une Pull Request."""

    title: str
    body: str
    metrics: GenerationMetrics | None = field(default=None, repr=False, compare=False)


def generate_pr_description(
    commits: list[Any],
    diff_summary: str,
    head_branch: str,
    base_branch: str,
    feedback: str = "",
) -> PRProposal:
    """Génère le titre et la description Markdown d'une Pull Request.

    Un seul retry est tenté si la réponse est non-JSON ou incomplète.
    """
    if not commits:
        raise ValueError("generate_pr_description() nécessite au moins un commit d'écart.")

    system_prompt = _PROMPT_PATH.read_text(encoding="utf-8")
    messages: list[dict[str, Any]] = [
        {"role": "system", "content": system_prompt},
        {
            "role": "user",
            "content": _build_pr_prompt(commits, diff_summary, head_branch, base_branch),
        },
    ]
    if feedback.strip():
        messages.append(
            {
                "role": "user",
                "content": f"Consigne additionnelle de révision : {feedback.strip()}",
            }
        )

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
            logger.warning("Description PR invalide (%s), tentative de retry.", last_error)
            messages.append({"role": "assistant", "content": e.content})
            continue

        error = _validate(raw)
        if error is None:
            return PRProposal(
                title=raw["title"].strip(),
                body=raw["body"].strip(),
            )

        last_error = error
        logger.warning("Description PR invalide (%s), tentative de retry.", error)
        messages.append({"role": "assistant", "content": json.dumps(raw, ensure_ascii=False)})

    raise PRGenerationError(f"Échec de la génération de la Pull Request après retry : {last_error}")


def _build_pr_prompt(
    commits: list[Any],
    diff_summary: str,
    head_branch: str,
    base_branch: str,
) -> str:
    commits_lines = "\n".join(
        f"- [{c.sha}] {c.message.splitlines()[0]}" for c in commits if getattr(c, "message", "")
    )
    parts = [
        f"Pull Request : `{head_branch}` -> `{base_branch}`.",
        f"Commits inclus ({len(commits)}) :\n{commits_lines}",
    ]
    if diff_summary.strip():
        parts.append(f"Résumé du diff :\n{diff_summary.strip()}")
    return "\n\n".join(parts)


def _validate(raw: dict[str, Any]) -> str | None:
    """Retourne None si `raw` est valide, sinon un message d'erreur explicite."""
    title = raw.get("title")
    body = raw.get("body")
    if not isinstance(title, str) or not title.strip():
        return "titre (title) manquant ou vide"
    if not isinstance(body, str) or not body.strip():
        return "corps (body) manquant ou vide"
    return None

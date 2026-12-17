"""Génération de compte-rendu de sprint via Ollama (module C).

Contrat : une liste de commits (objets CommitInfo avec .sha, .message, .author, .date, .stat)
+ numéro de sprint + plage de dates -> un Markdown structuré en français.

Même rigueur que generate_commit_message() : sortie JSON contrainte côté serveur,
retry unique sur JSON malformé ou contenu vide.
"""
from __future__ import annotations

import json
import logging
from pathlib import Path
from typing import Any

from git_commit_release_notes_generator.ollama_client.exceptions import (
    MalformedResponseError,
    SprintReportError,
)
from git_commit_release_notes_generator.ollama_client import llm

logger = logging.getLogger(__name__)

_PROMPT_PATH = Path(__file__).parent / "prompts" / "sprint_report_system.txt"

_JSON_SCHEMA = {
    "type": "object",
    "properties": {
        "markdown": {"type": "string"},
    },
    "required": ["markdown"],
    "additionalProperties": False,
}


def generate_sprint_report(
    commits: list[Any],
    sprint_number: int,
    since: str,
    until: str,
) -> str:
    """Génère le Markdown du compte-rendu de sprint pour une liste de commits.

    Un seul retry est tenté si la réponse est non-JSON ou vide.
    Si le second essai échoue aussi, lève SprintReportError.
    """
    if not commits:
        raise ValueError("generate_sprint_report() nécessite au moins un commit.")

    system_prompt = _PROMPT_PATH.read_text(encoding="utf-8")
    messages: list[dict] = [
        {"role": "system", "content": system_prompt},
        {"role": "user", "content": _build_commits_prompt(commits, sprint_number, since, until)},
    ]

    last_error: str | None = None
    for attempt in range(2):
        if attempt == 1:
            messages.append({
                "role": "user",
                "content": (
                    f"Ta réponse précédente est invalide : {last_error}. "
                    "Corrige-la et renvoie uniquement un JSON conforme au schéma."
                ),
            })

        try:
            raw = llm.call_chat_json(messages, _JSON_SCHEMA)
        except MalformedResponseError as e:
            last_error = f"réponse non-JSON malgré le format contraint ({e.content!r})"
            logger.warning("Sprint report invalide (%s), tentative de retry.", last_error)
            messages.append({"role": "assistant", "content": e.content})
            continue

        error = _validate(raw)
        if error is None:
            return raw["markdown"].strip()

        last_error = error
        logger.warning("Sprint report invalide (%s), tentative de retry.", error)
        messages.append({"role": "assistant", "content": json.dumps(raw, ensure_ascii=False)})

    raise SprintReportError(f"Échec de la génération du compte-rendu de sprint après retry : {last_error}")


def _build_commits_prompt(commits: list[Any], sprint_number: int, since: str, until: str) -> str:
    lines = [f"Sprint #{sprint_number} ({since} -> {until})", "", "Commits de la période :"]
    for c in commits:
        stat = getattr(c, "stat", "").strip()
        stat_summary = ""
        if stat:
            # Extrait toutes les lignes de stat (ex: " file.py | 10 ++++------")
            for line in stat.splitlines():
                if "|" in line and ("+" in line or "-" in line):
                    stat_summary += f"  {line.strip()}\n"
        if stat_summary:
            lines.append(f"- [{c.sha}] {c.message} ({c.author}, {c.date})\n{stat_summary}")
        else:
            lines.append(f"- [{c.sha}] {c.message} ({c.author}, {c.date})")
    return "\n".join(lines)


def _validate(raw: dict) -> str | None:
    """Retourne None si `raw` est valide, sinon un message d'erreur explicite."""
    markdown = raw.get("markdown")
    if not isinstance(markdown, str) or not markdown.strip():
        return "markdown manquant ou vide"
    return None

"""Module de simulation (Mock) de l'IA Ollama.

Permet de simuler les appels et réponses de l'IA hors-ligne afin de
travailler sur le reste de l'application sans serveur Ollama.
"""
from __future__ import annotations

from typing import Any

from git_commit_release_notes_generator.models import (
    CommitMessage,
    ConflictResolution,
    ConflictSection,
    DiffFile,
)


def mock_generate_commit_message(
    diff_files: list[DiffFile],
    feedback: str = "",
) -> CommitMessage:
    """Génère un message de commit mocké simple et prévisible."""
    if not diff_files:
        raise ValueError("generate_commit_message() nécessite au moins un DiffFile.")

    body = "Commit généré en mode mock pour permettre le travail hors-ligne."
    if feedback and feedback.strip():
        body += f"\nConsigne utilisateur : {feedback.strip()}"

    return CommitMessage(
        type="feat",
        scope="mock",
        subject="commit mocker pour test hors ligne",
        body=body,
    )


def mock_call_chat(messages: list[dict]) -> dict:
    """Simule la charge utile JSON d'un appel chat Ollama (/api/chat)."""
    return {
        "type": "feat",
        "scope": "mock",
        "subject": "commit mocker pour test hors ligne",
        "body": "Réponse brute simulée par le mock IA.",
    }


def mock_release_notes(commits: list[Any] | None = None, from_tag: str = "", to_tag: str = "") -> str:
    """Génère une réponse mockée statique pour les release notes."""
    from_tag = from_tag or "v0.1.0"
    to_tag = to_tag or "HEAD"
    return (
        f"# Release Notes ({from_tag} ➔ {to_tag})\n\n"
        "Release notes mockées pour test hors ligne."
    )


def mock_conflict_resolution(conflict: ConflictSection) -> ConflictResolution:
    """Simule une proposition de résolution de conflit, sans appel réseau."""
    return ConflictResolution(
        resolved_code=conflict.ours,
        explanation=(
            "Résolution mockée pour test hors ligne : la version \"ours\" a été "
            "conservée par défaut, sans analyse réelle du conflit."
        ),
    )


def mock_describe_image(file_path: str, has_old: bool) -> str:
    """Simule une description d'image par un modèle de vision, sans appel réseau."""
    if has_old:
        return f"[mock] Changement visuel détecté dans {file_path} (comparaison avant/après simulée)."
    return f"[mock] Nouvelle image {file_path} : contenu simulé pour test hors ligne."


def mock_ping() -> dict:
    """Simule un test de connectivité réussi avec le serveur Ollama."""
    return {
        "success": True,
        "reachable": True,
        "latency_ms": 10,
        "installed_models": [
            "gemma4:26b",
            "gemma4:12b",
            "mistral:latest",
            "codellama:7b",
            "mock-ia:latest",
        ],
        "mock": True,
    }


def mock_token_metrics(prompt_text: str, output_text: str) -> dict[str, Any]:
    """Construit des métriques Ollama simulées réalistes à partir des longueurs d'entrée/sortie."""
    prompt_tokens = max(40, len(prompt_text) // 4)
    output_tokens = max(20, len(output_text) // 4)
    thinking_tokens = 18
    eval_tokens = output_tokens + thinking_tokens
    return {
        "model": "mock-ia",
        "prompt_eval_count": prompt_tokens,
        "eval_count": eval_tokens,
        "thinking_tokens": thinking_tokens,
        "output_tokens": output_tokens,
        "total_duration": 850_000_000,
        "load_duration": 80_000_000,
        "prompt_eval_duration": 180_000_000,
        "eval_duration": 590_000_000,
    }

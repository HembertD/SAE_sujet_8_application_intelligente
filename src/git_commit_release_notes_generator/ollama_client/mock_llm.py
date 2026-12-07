"""Module de simulation (Mock) du serveur HTTP Ollama.

Simule les réponses HTTP du serveur Ollama (`/api/version`, `/api/tags`,
`/api/chat`) au niveau du transport (`urllib.request.urlopen`), afin que toute
la chaîne applicative (construction des prompts, sérialisation JSON,
`call_chat_json()`, décodage JSON et validation métier) soit réellement
exécutée en mode `MOCK_AI=true` sans nécessiter de serveur Ollama actif.
"""
from __future__ import annotations

import io
import json
import re
import urllib.error
import urllib.parse
import urllib.request
from typing import Any

from git_commit_release_notes_generator import config

_DEFAULT_MOCK_MODELS = (
    "gemma4:26b",
    "gemma4:12b",
    "mistral:latest",
    "codellama:7b",
    "mock-ia:latest",
)


class _MockHTTPResponse:
    """Réponse HTTP simulée compatible avec le gestionnaire de contexte `urlopen`."""

    def __init__(self, payload: dict[str, Any], status: int = 200) -> None:
        self._body = json.dumps(payload, ensure_ascii=False).encode("utf-8")
        self.status = status

    def read(self) -> bytes:
        """Retourne le corps brut JSON encodé en UTF-8."""
        return self._body

    def __enter__(self) -> _MockHTTPResponse:
        return self

    def __exit__(self, *exc: object) -> bool:
        return False


def _extract_commit_feedback(messages: list[dict[str, Any]]) -> str:
    """Extrait la consigne additionnelle éventuelle depuis les messages utilisateur."""
    prefix = "Consigne additionnelle de révision :"
    for msg in messages:
        if msg.get("role") == "user":
            content = str(msg.get("content", ""))
            if content.startswith(prefix):
                return content[len(prefix):].strip()
    return ""


def _extract_release_tags(messages: list[dict[str, Any]]) -> tuple[str, str]:
    """Extrait les tags source et cible depuis le prompt utilisateur des release notes."""
    for msg in messages:
        if msg.get("role") == "user":
            content = str(msg.get("content", ""))
            match = re.search(r"^Version\s+(.+?)\s*->\s*(.+?)\.\s*$", content, re.MULTILINE)
            if match:
                return match.group(1).strip(), match.group(2).strip()
    return "v0.1.0", "HEAD"


def _extract_conflict_ours(messages: list[dict[str, Any]]) -> str:
    """Extrait la section 'ours' depuis le prompt utilisateur de résolution de conflit."""
    start_marker = 'Version "ours" (notre branche) :\n'
    end_marker = '\n\nVersion "theirs" (branche entrante) :\n'
    for msg in messages:
        if msg.get("role") == "user":
            content = str(msg.get("content", ""))
            start_idx = content.find(start_marker)
            if start_idx != -1:
                after_start = content[start_idx + len(start_marker):]
                end_idx = after_start.find(end_marker)
                if end_idx != -1:
                    return after_start[:end_idx]
                return after_start
    return ""


def _extract_vision_info(messages: list[dict[str, Any]]) -> tuple[str, bool]:
    """Extrait le chemin de fichier et la présence d'une comparaison avant/après."""
    for msg in messages:
        if msg.get("role") == "user" and "images" in msg:
            content = str(msg.get("content", ""))
            match = re.match(r"^Fichier\s*:\s*(.+?)\.\s", content)
            file_path = match.group(1).strip() if match else "image.png"
            images = msg.get("images") or []
            has_old = isinstance(images, list) and len(images) >= 2
            return file_path, has_old
    return "image.png", False


def _build_chat_content(messages: list[dict[str, Any]], json_schema: dict[str, Any]) -> dict[str, Any]:
    """Construit la charge utile JSON métier attendue selon le schéma `format`."""
    schema_props = json_schema.get("properties") or {}

    if "type" in schema_props and "subject" in schema_props:
        feedback = _extract_commit_feedback(messages)
        body = "Commit généré en mode mock pour permettre le travail hors-ligne."
        if feedback:
            body += f"\nConsigne utilisateur : {feedback}"
        return {
            "type": "feat",
            "scope": "mock",
            "subject": "commit mocker pour test hors ligne",
            "body": body,
        }

    if "markdown" in schema_props:
        from_tag, to_tag = _extract_release_tags(messages)
        return {
            "markdown": (
                f"# Release Notes ({from_tag} ➔ {to_tag})\n\n"
                "Release notes mockées pour test hors ligne."
            )
        }

    if "resolved_code" in schema_props and "explanation" in schema_props:
        ours = _extract_conflict_ours(messages)
        return {
            "resolved_code": ours or "# résolution mockée",
            "explanation": (
                'Résolution mockée pour test hors ligne : la version "ours" a été '
                "conservée par défaut, sans analyse réelle du conflit."
            ),
        }

    if "description" in schema_props:
        file_path, has_old = _extract_vision_info(messages)
        if has_old:
            desc = f"[mock] Changement visuel détecté dans {file_path} (comparaison avant/après simulée)."
        else:
            desc = f"[mock] Nouvelle image {file_path} : contenu simulé pour test hors ligne."
        return {"description": desc}

    return {}


def _build_tags_payload() -> dict[str, Any]:
    """Construit la réponse JSON de `/api/tags` incluant le modèle configuré."""
    candidates = [config.OLLAMA_MODEL, *_DEFAULT_MOCK_MODELS]
    unique_models = list(dict.fromkeys(m for m in candidates if m))
    return {"models": [{"name": name} for name in unique_models]}


def mock_ollama_urlopen(
    request: urllib.request.Request | str,
    timeout: float = 0,
) -> _MockHTTPResponse:
    """Simule `urllib.request.urlopen` pour les endpoints du serveur Ollama.

    Supporte :
    - `GET /api/version` : retourne la version simulée du serveur.
    - `GET /api/tags` : retourne la liste des modèles installés simulés.
    - `POST /api/chat` : inspecte la requête JSON (`messages`, `format`) et
      retourne une réponse Ollama complète (`done`, `done_reason`,
      `message.content` sérialisé en JSON).
    """
    _ = timeout
    if isinstance(request, urllib.request.Request):
        url = request.full_url
        method = request.get_method().upper()
        raw_data = request.data
    else:
        url = str(request)
        method = "GET"
        raw_data = None

    path = urllib.parse.urlparse(url).path.rstrip("/")

    if path == "/api/version" and method == "GET":
        return _MockHTTPResponse({"version": "0.6.0-mock"})

    if path == "/api/tags" and method == "GET":
        return _MockHTTPResponse(_build_tags_payload())

    if path == "/api/chat" and method == "POST":
        try:
            body_text = raw_data.decode("utf-8") if isinstance(raw_data, (bytes, bytearray)) else "{}"
            payload = json.loads(body_text)
        except (UnicodeDecodeError, json.JSONDecodeError) as e:
            raise urllib.error.HTTPError(
                url,
                400,
                "Bad Request",
                None,  # type: ignore[arg-type]
                io.BytesIO(json.dumps({"error": f"JSON invalide : {e}"}).encode("utf-8")),
            ) from e

        messages = payload.get("messages") or []
        json_schema = payload.get("format") or {}
        inner_content = _build_chat_content(messages, json_schema)
        response_payload = {
            "model": payload.get("model") or config.OLLAMA_MODEL,
            "message": {
                "role": "assistant",
                "content": json.dumps(inner_content, ensure_ascii=False),
            },
            "done": True,
            "done_reason": "stop",
        }
        return _MockHTTPResponse(response_payload)

    raise urllib.error.HTTPError(
        url,
        404,
        "Not Found",
        None,  # type: ignore[arg-type]
        io.BytesIO(b'{"error":"endpoint not found"}'),
    )

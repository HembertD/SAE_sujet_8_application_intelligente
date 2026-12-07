"""Module de simulation (Mock) du serveur HTTP Ollama.

Simule les réponses HTTP du serveur Ollama (`/api/version`, `/api/tags`,
`/api/chat`) au niveau du transport (`urllib.request.urlopen`), afin que toute
la chaîne applicative (construction des prompts, sérialisation JSON,
`call_chat_json()`, décodage JSON et validation métier) soit réellement
exécutée en mode `MOCK_AI=true` sans nécessiter de serveur Ollama actif.

Variables d'environnement lues dynamiquement à chaque appel :
- `MOCK_AI_TRACE_FILE` : chemin d'un fichier `.jsonl` où tracer chaque requête HTTP.
- `MOCK_AI_SCENARIO` : scénario de simulation (`normal`, `unreachable`,
  `model_missing`, `http_500`, `malformed_once`, `malformed_always`,
  `invalid_schema_once`, `incomplete_done`).
- `MOCK_AI_CONTEXTUAL_RESPONSES` : si vrai (`true`), contextualise les réponses
  de commit et de release notes à partir du contenu du prompt reçu.
"""
from __future__ import annotations

import io
import json
import logging
import os
import re
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path
from typing import Any

from git_commit_release_notes_generator import config

logger = logging.getLogger(__name__)

_DEFAULT_MOCK_MODELS = (
    "gemma4:26b",
    "gemma4:12b",
    "mistral:latest",
    "codellama:7b",
    "mock-ia:latest",
)

_MAX_SUBJECT_LENGTH = 72

_VALID_SCENARIOS = {
    "normal",
    "unreachable",
    "model_missing",
    "http_500",
    "malformed_once",
    "malformed_always",
    "invalid_schema_once",
    "incomplete_done",
}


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


def _extract_diff_files(messages: list[dict[str, Any]]) -> list[str]:
    """Extrait la liste des chemins de fichiers mentionnés dans le résumé de diff."""
    files: list[str] = []
    for msg in messages:
        if msg.get("role") == "user":
            content = str(msg.get("content", ""))
            for match in re.findall(r"^Fichier:\s*(.+?)\s+\(", content, re.MULTILINE):
                path = match.strip()
                if path and path not in files:
                    files.append(path)
    return files


def _extract_release_tags(messages: list[dict[str, Any]]) -> tuple[str, str]:
    """Extrait les tags source et cible depuis le prompt utilisateur des release notes."""
    for msg in messages:
        if msg.get("role") == "user":
            content = str(msg.get("content", ""))
            match = re.search(r"^Version\s+(.+?)\s*->\s*(.+?)\.\s*$", content, re.MULTILINE)
            if match:
                return match.group(1).strip(), match.group(2).strip()
    return "v0.1.0", "HEAD"


def _extract_release_commits(messages: list[dict[str, Any]]) -> list[tuple[str, str]]:
    """Extrait les couples `(sha, titre)` listés dans le prompt des release notes."""
    commits: list[tuple[str, str]] = []
    for msg in messages:
        if msg.get("role") == "user":
            content = str(msg.get("content", ""))
            for sha, title in re.findall(r"^- \[([^\]]+)\]\s*(.+)$", content, re.MULTILINE):
                commits.append((sha.strip(), title.strip()))
    return commits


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


def _build_contextual_subject(files: list[str]) -> str:
    """Construit un sujet Conventional Commits <= 72 caractères sans point final."""
    names = [Path(p).name for p in files[:2]]
    summary = ", ".join(names)
    if len(files) > 2:
        summary += f" (+{len(files) - 2})"
    subject = f"mise à jour de {summary}"
    if len(subject) > _MAX_SUBJECT_LENGTH:
        subject = subject[:_MAX_SUBJECT_LENGTH]
    subject = subject.rstrip(" .")
    return subject or "commit mocker pour test hors ligne"


def _build_chat_content(
    messages: list[dict[str, Any]],
    json_schema: dict[str, Any],
    contextual: bool = False,
) -> dict[str, Any]:
    """Construit la charge utile JSON métier attendue selon le schéma `format`."""
    schema_props = json_schema.get("properties") or {}

    if "type" in schema_props and "subject" in schema_props:
        feedback = _extract_commit_feedback(messages)
        files = _extract_diff_files(messages) if contextual else []
        if contextual and files:
            subject = _build_contextual_subject(files)
            body = (
                f"Fichiers concernés : {', '.join(files)}.\n"
                "Commit généré en mode mock pour permettre le travail hors-ligne."
            )
        else:
            subject = "commit mocker pour test hors ligne"
            body = "Commit généré en mode mock pour permettre le travail hors-ligne."
        if feedback:
            body += f"\nConsigne utilisateur : {feedback}"
        return {
            "type": "feat",
            "scope": "mock",
            "subject": subject,
            "body": body,
        }

    if "markdown" in schema_props:
        from_tag, to_tag = _extract_release_tags(messages)
        commits = _extract_release_commits(messages) if contextual else []
        if contextual and commits:
            changes = "\n".join(f"- [{sha}] {title}" for sha, title in commits)
            markdown = f"# Release Notes ({from_tag} ➔ {to_tag})\n\n## Changements\n{changes}"
        else:
            markdown = (
                f"# Release Notes ({from_tag} ➔ {to_tag})\n\n"
                "Release notes mockées pour test hors ligne."
            )
        return {"markdown": markdown}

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


def _build_invalid_schema_content(json_schema: dict[str, Any]) -> dict[str, Any]:
    """Construit un JSON syntaxiquement valide mais invalide métier pour tester `_validate()`."""
    schema_props = json_schema.get("properties") or {}
    if "type" in schema_props and "subject" in schema_props:
        return {"type": "invalid", "subject": ""}
    if "markdown" in schema_props:
        return {"markdown": "   "}
    if "description" in schema_props:
        return {"description": ""}
    if "resolved_code" in schema_props and "explanation" in schema_props:
        return {"resolved_code": "<<<<<<<\n=======\n>>>>>>>", "explanation": "invalide"}
    return {}


def _build_tags_payload() -> dict[str, Any]:
    """Construit la réponse JSON de `/api/tags` incluant le modèle configuré."""
    candidates = [config.OLLAMA_MODEL, *_DEFAULT_MOCK_MODELS]
    unique_models = list(dict.fromkeys(m for m in candidates if m))
    return {"models": [{"name": name} for name in unique_models]}


def _has_assistant_message(messages: list[dict[str, Any]]) -> bool:
    """Indique si la conversation contient déjà une réponse assistant (cas de retry)."""
    return any(isinstance(m, dict) and m.get("role") == "assistant" for m in messages)


def _build_chat_trace_fields(payload: dict[str, Any]) -> dict[str, Any]:
    """Extrait les métadonnées d'inspection d'une requête `POST /api/chat`."""
    messages = payload.get("messages") or []
    if not isinstance(messages, list):
        messages = []
    options = payload.get("options")
    num_ctx = options.get("num_ctx") if isinstance(options, dict) else None
    fmt = payload.get("format")
    props = fmt.get("properties") if isinstance(fmt, dict) else None
    schema_keys = sorted(str(k) for k in props.keys()) if isinstance(props, dict) else []

    image_b64_lengths: list[int] = []
    user_contents: list[str] = []
    total_content_chars = 0

    for msg in messages:
        if not isinstance(msg, dict):
            continue
        content = msg.get("content", "")
        content_str = content if isinstance(content, str) else str(content)
        total_content_chars += len(content_str)
        if msg.get("role") == "user":
            user_contents.append(content_str)
        images = msg.get("images")
        if isinstance(images, list):
            for img in images:
                image_b64_lengths.append(len(img) if isinstance(img, str) else len(str(img)))

    return {
        "model": str(payload.get("model") or ""),
        "num_ctx": num_ctx,
        "schema_keys": schema_keys,
        "message_count": len(messages),
        "total_content_chars": total_content_chars,
        "has_images": len(image_b64_lengths) > 0,
        "image_count": len(image_b64_lengths),
        "image_b64_lengths": image_b64_lengths,
        "user_contents": user_contents,
    }


def _write_trace_line(trace_file: str, entry: dict[str, Any]) -> None:
    """Ajoute une ligne JSONL dans `trace_file` en créant les répertoires parents."""
    trace_path = Path(trace_file)
    trace_path.parent.mkdir(parents=True, exist_ok=True)
    with trace_path.open("a", encoding="utf-8") as f:
        f.write(json.dumps(entry, ensure_ascii=False) + "\n")


def _http_error(url: str, code: int, reason: str, detail: str) -> urllib.error.HTTPError:
    """Construit une `urllib.error.HTTPError` avec corps JSON façon Ollama."""
    return urllib.error.HTTPError(
        url,
        code,
        reason,
        None,  # type: ignore[arg-type]
        io.BytesIO(json.dumps({"error": detail}, ensure_ascii=False).encode("utf-8")),
    )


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

    Comportement piloté dynamiquement par `MOCK_AI_SCENARIO`,
    `MOCK_AI_TRACE_FILE` et `MOCK_AI_CONTEXTUAL_RESPONSES`.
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
    scenario = os.environ.get("MOCK_AI_SCENARIO", "normal").strip().lower() or "normal"
    if scenario not in _VALID_SCENARIOS:
        logger.warning("Scénario MOCK_AI_SCENARIO inconnu (%r), repli sur 'normal'.", scenario)
        scenario = "normal"

    trace_file = os.environ.get("MOCK_AI_TRACE_FILE", "").strip()
    contextual = config.parse_bool(os.environ.get("MOCK_AI_CONTEXTUAL_RESPONSES", "false"))

    trace_entry: dict[str, Any] = {
        "endpoint": path,
        "method": method,
        "scenario": scenario,
        "status": 0,
    }

    parsed_payload: dict[str, Any] | None = None
    json_error: Exception | None = None
    if path == "/api/chat" and method == "POST":
        try:
            body_text = raw_data.decode("utf-8") if isinstance(raw_data, (bytes, bytearray)) else "{}"
            loaded = json.loads(body_text)
            if not isinstance(loaded, dict):
                raise ValueError("Le corps JSON doit être un objet.")
            parsed_payload = loaded
            trace_entry.update(_build_chat_trace_fields(parsed_payload))
        except (UnicodeDecodeError, json.JSONDecodeError, ValueError) as e:
            json_error = e

    try:
        if scenario == "unreachable":
            trace_entry["status"] = 0
            raise urllib.error.URLError("Serveur Ollama mocké injoignable")

        if path == "/api/version" and method == "GET":
            trace_entry["status"] = 200
            return _MockHTTPResponse({"version": "0.6.0-mock"})

        if path == "/api/tags" and method == "GET":
            trace_entry["status"] = 200
            if scenario == "model_missing":
                fallback_model = (
                    "modele-absent-test:latest"
                    if config.OLLAMA_MODEL == "autre-modele:latest"
                    else "autre-modele:latest"
                )
                return _MockHTTPResponse({"models": [{"name": fallback_model}]})
            return _MockHTTPResponse(_build_tags_payload())

        if path == "/api/chat" and method == "POST":
            if json_error is not None or parsed_payload is None:
                trace_entry["status"] = 400
                raise _http_error(url, 400, "Bad Request", f"JSON invalide : {json_error}")

            model_name = str(parsed_payload.get("model") or config.OLLAMA_MODEL)

            if scenario == "model_missing":
                trace_entry["status"] = 404
                raise _http_error(url, 404, "Not Found", f"model '{model_name}' not found")

            if scenario == "http_500":
                trace_entry["status"] = 500
                raise _http_error(
                    url,
                    500,
                    "Internal Server Error",
                    "Erreur interne simulée du serveur Ollama",
                )

            messages = parsed_payload.get("messages") or []
            json_schema = parsed_payload.get("format") or {}
            is_retry = _has_assistant_message(messages)

            if scenario == "malformed_always" or (scenario == "malformed_once" and not is_retry):
                trace_entry["status"] = 200
                return _MockHTTPResponse({
                    "model": model_name,
                    "message": {
                        "role": "assistant",
                        "content": "réponse brute non JSON",
                    },
                    "done": True,
                    "done_reason": "stop",
                })

            if scenario == "invalid_schema_once" and not is_retry:
                inner_content = _build_invalid_schema_content(json_schema)
            else:
                inner_content = _build_chat_content(messages, json_schema, contextual=contextual)

            done = scenario != "incomplete_done"
            done_reason = "stop" if done else "length"

            trace_entry["status"] = 200
            return _MockHTTPResponse({
                "model": model_name,
                "message": {
                    "role": "assistant",
                    "content": json.dumps(inner_content, ensure_ascii=False),
                },
                "done": done,
                "done_reason": done_reason,
            })

        trace_entry["status"] = 404
        raise _http_error(url, 404, "Not Found", "endpoint not found")
    finally:
        if trace_file:
            _write_trace_line(trace_file, trace_entry)

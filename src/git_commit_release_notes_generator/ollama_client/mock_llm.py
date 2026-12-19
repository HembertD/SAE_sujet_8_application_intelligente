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
import time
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
    "slow",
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


class _MockStreamHTTPResponse:
    """Réponse HTTP NDJSON simulée pour le mode streaming (`/api/chat` avec `stream=True`)."""

    def __init__(
        self,
        chunks: list[dict[str, Any]],
        delay: float = 0.0,
        status: int = 200,
    ) -> None:
        self._lines = [
            (json.dumps(chunk, ensure_ascii=False) + "\n").encode("utf-8")
            for chunk in chunks
        ]
        self._delay = max(0.0, float(delay))
        self._index = 0
        self.status = status

    def readline(self) -> bytes:
        """Retourne la prochaine ligne NDJSON encodée en UTF-8 (ou `b''` en fin de flux)."""
        if self._index >= len(self._lines):
            return b""
        if self._delay > 0 and self._index < len(self._lines) - 1:
            time.sleep(self._delay)
        line = self._lines[self._index]
        self._index += 1
        return line

    def read(self) -> bytes:
        """Retourne l'ensemble des lignes NDJSON restantes."""
        remaining = b"".join(self._lines[self._index:])
        self._index = len(self._lines)
        return remaining

    def __enter__(self) -> _MockStreamHTTPResponse:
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

    if "verdict" in schema_props and "blocking_issues" in schema_props:
        summary = "Revue mockée générée pour test hors ligne : les changements analysés semblent cohérents."
        positives = [
            "Découpage clair des responsabilités entre les modules.",
            "Respect des conventions de nommage et de typage.",
        ]
        blocking_issues: list[str] = []
        suggestions = [
            "Vérifier la couverture des cas limites dans les tests unitaires.",
        ]
        verdict = "approve"
        markdown = (
            "# Review de branche (Mode Mock)\n\n"
            f"**Verdict :** `{verdict}`\n\n"
            f"## Résumé\n{summary}\n\n"
            "## Points positifs\n"
            + "\n".join(f"- {p}" for p in positives)
            + "\n\n## Points bloquants\n- Aucun point bloquant identifié.\n\n"
            "## Suggestions\n"
            + "\n".join(f"- {s}" for s in suggestions)
        )
        return {
            "summary": summary,
            "positives": positives,
            "blocking_issues": blocking_issues,
            "suggestions": suggestions,
            "verdict": verdict,
            "markdown": markdown,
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

    if "title" in schema_props and "body" in schema_props:
        feedback = _extract_commit_feedback(messages)
        title = "feat(pr): proposition de Pull Request simulée"
        if feedback:
            title = f"feat(pr): {feedback[:55]}"
        body = (
            "## Contexte\n\n"
            "Description de Pull Request générée en mode simulation (`MOCK_AI`).\n\n"
            "## Changements clés\n\n"
            "- Synthèse automatique des commits de la branche courante.\n\n"
            "## Tests et validation\n\n"
            "- Tests unitaires exécutés en mode mock.\n\n"
            "## Références\n\n"
            "- Aucune issue liée détectée."
        )
        return {"title": title, "body": body}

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
    if "verdict" in schema_props and "blocking_issues" in schema_props:
        return {
            "summary": "",
            "positives": [],
            "blocking_issues": [],
            "suggestions": [],
            "verdict": "invalid_verdict",
            "markdown": "",
        }
    if "markdown" in schema_props:
        return {"markdown": "   "}
    if "title" in schema_props and "body" in schema_props:
        return {"title": "", "body": ""}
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


def _build_stream_chunks(
    content_str: str,
    metrics: dict[str, Any],
    done: bool,
    done_reason: str,
) -> list[dict[str, Any]]:
    """Découpe une réponse simulée en chunks NDJSON (réflexion, contenu, bilan final)."""
    model_name = str(metrics["model"])
    chunks: list[dict[str, Any]] = [
        {"model": model_name, "message": {"role": "assistant", "thinking": "..."}, "done": False}
        for _ in range(4)
    ]

    if content_str:
        step = max(1, (len(content_str) + 5) // 6)
        for i in range(0, len(content_str), step):
            chunks.append({
                "model": model_name,
                "message": {"role": "assistant", "content": content_str[i:i + step]},
                "done": False,
            })

    chunks.append({
        "model": model_name,
        "message": {"role": "assistant", "content": ""},
        "done": done,
        "done_reason": done_reason,
        "prompt_eval_count": metrics["prompt_eval_count"],
        "eval_count": metrics["eval_count"],
        "thinking_tokens": metrics["thinking_tokens"],
        "output_tokens": metrics["output_tokens"],
        "total_duration": metrics["total_duration"],
        "load_duration": metrics["load_duration"],
        "prompt_eval_duration": metrics["prompt_eval_duration"],
        "eval_duration": metrics["eval_duration"],
    })
    return chunks


class _MockSSEStreamHTTPResponse:
    """Réponse HTTP SSE simulée pour le streaming OpenAI / Anthropic."""

    def __init__(self, lines: list[str], delay: float = 0.0, status: int = 200) -> None:
        self._lines = [(line + "\n").encode("utf-8") for line in lines]
        self._delay = max(0.0, float(delay))
        self._index = 0
        self.status = status

    def readline(self) -> bytes:
        if self._index >= len(self._lines):
            return b""
        if self._delay > 0 and self._index < len(self._lines) - 1:
            time.sleep(self._delay)
        line = self._lines[self._index]
        self._index += 1
        return line

    def read(self) -> bytes:
        remaining = b"".join(self._lines[self._index:])
        self._index = len(self._lines)
        return remaining

    def __enter__(self) -> _MockSSEStreamHTTPResponse:
        return self

    def __exit__(self, *exc: object) -> bool:
        return False


def _flatten_provider_messages(messages: list[dict[str, Any]]) -> list[dict[str, Any]]:
    """Normalise les messages OpenAI/Anthropic (content liste de blocs) vers le format interne."""
    normalized: list[dict[str, Any]] = []
    for msg in messages:
        if not isinstance(msg, dict):
            continue
        content = msg.get("content", "")
        if isinstance(content, list):
            text_parts = []
            images = []
            for block in content:
                if not isinstance(block, dict):
                    continue
                if block.get("type") == "text":
                    text_parts.append(str(block.get("text", "")))
                elif block.get("type") in ("image", "image_url"):
                    images.append("mock_b64")
            entry: dict[str, Any] = {"role": msg.get("role", "user"), "content": "\n".join(text_parts)}
            if images:
                entry["images"] = images
            normalized.append(entry)
        else:
            normalized.append(msg)
    return normalized


def _mock_openai_chat(
    parsed_payload: dict[str, Any],
    contextual: bool,
    stream_delay: float,
) -> _MockHTTPResponse | _MockSSEStreamHTTPResponse:
    """Construit une réponse OpenAI-compatible Chat Completions simulée (JSON ou SSE)."""
    messages = _flatten_provider_messages(parsed_payload.get("messages") or [])
    resp_fmt = parsed_payload.get("response_format") or {}
    json_schema = (resp_fmt.get("json_schema") or {}).get("schema") or {}
    if not json_schema:
        # Pour les fournisseurs en mode json_object (DeepSeek, Groq, HF),
        # déduire le schéma depuis les messages système.
        combined_sys = "\n".join(str(m.get("content", "")) for m in messages if m.get("role") == "system")
        if '"subject"' in combined_sys:
            json_schema = {"properties": {"type": {}, "subject": {}}}
        elif '"markdown"' in combined_sys:
            json_schema = {"properties": {"markdown": {}}}
        elif '"resolved_code"' in combined_sys:
            json_schema = {"properties": {"resolved_code": {}, "explanation": {}}}
        elif '"description"' in combined_sys:
            json_schema = {"properties": {"description": {}}}
    inner_content = _build_chat_content(messages, json_schema, contextual=contextual)
    content_str = json.dumps(inner_content, ensure_ascii=False)
    model_name = str(parsed_payload.get("model") or config.get_active_model())
    prompt_text = "\n".join(str(m.get("content", "")) for m in messages)
    metrics = mock_token_metrics(prompt_text, content_str)

    if parsed_payload.get("stream"):
        sse_lines = [
            f"data: {json.dumps({'model': model_name, 'choices': [{'delta': {'content': content_str}, 'finish_reason': None}]})}",
            f"data: {json.dumps({'model': model_name, 'choices': [{'delta': {}, 'finish_reason': 'stop'}], 'usage': {'prompt_tokens': metrics['prompt_eval_count'], 'completion_tokens': metrics['eval_count']}})}",
            "data: [DONE]",
        ]
        return _MockSSEStreamHTTPResponse(sse_lines, delay=stream_delay)

    return _MockHTTPResponse({
        "model": model_name,
        "choices": [
            {
                "index": 0,
                "message": {"role": "assistant", "content": content_str},
                "finish_reason": "stop",
            }
        ],
        "usage": {
            "prompt_tokens": metrics["prompt_eval_count"],
            "completion_tokens": metrics["eval_count"],
        },
    })


def _mock_anthropic_messages(
    parsed_payload: dict[str, Any],
    contextual: bool,
    stream_delay: float,
) -> _MockHTTPResponse | _MockSSEStreamHTTPResponse:
    """Construit une réponse Anthropic Messages simulée (JSON ou SSE)."""
    messages = _flatten_provider_messages(parsed_payload.get("messages") or [])
    tools = parsed_payload.get("tools") or []
    json_schema = tools[0].get("input_schema") if tools and isinstance(tools[0], dict) else {}
    inner_content = _build_chat_content(messages, json_schema or {}, contextual=contextual)
    content_str = json.dumps(inner_content, ensure_ascii=False)
    model_name = str(parsed_payload.get("model") or config.ANTHROPIC_MODEL)
    prompt_text = "\n".join(str(m.get("content", "")) for m in messages)
    metrics = mock_token_metrics(prompt_text, content_str)

    if parsed_payload.get("stream"):
        sse_lines = [
            f"data: {json.dumps({'type': 'message_start', 'message': {'model': model_name, 'usage': {'input_tokens': metrics['prompt_eval_count']}}})}",
            f"data: {json.dumps({'type': 'content_block_delta', 'delta': {'type': 'input_json_delta', 'partial_json': content_str}})}",
            f"data: {json.dumps({'type': 'message_delta', 'delta': {'stop_reason': 'tool_use'}, 'usage': {'output_tokens': metrics['eval_count']}})}",
            f"data: {json.dumps({'type': 'message_stop'})}",
        ]
        return _MockSSEStreamHTTPResponse(sse_lines, delay=stream_delay)

    return _MockHTTPResponse({
        "model": model_name,
        "stop_reason": "tool_use",
        "content": [
            {
                "type": "tool_use",
                "id": "toolu_mock_01",
                "name": "structured_output",
                "input": inner_content,
            }
        ],
        "usage": {
            "input_tokens": metrics["prompt_eval_count"],
            "output_tokens": metrics["eval_count"],
        },
    })


def mock_ollama_urlopen(
    request: urllib.request.Request | str,
    timeout: float = 0,
    stream_delay: float = 0.0,
) -> _MockHTTPResponse | _MockStreamHTTPResponse:
    """Simule `urllib.request.urlopen` pour les endpoints du serveur Ollama.

    Supporte :
    - `GET /api/version` : retourne la version simulée du serveur.
    - `GET /api/tags` : retourne la liste des modèles installés simulés.
    - `POST /api/chat` : inspecte la requête JSON (`messages`, `format`, `stream`)
      et retourne une réponse Ollama complète (bloc JSON ou flux NDJSON) incluant
      les métriques de tokens et de durée simulées.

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

            req_model_name = str(parsed_payload.get("model") or config.OLLAMA_MODEL)

            if scenario == "model_missing":
                trace_entry["status"] = 404
                raise _http_error(url, 404, "Not Found", f"model '{req_model_name}' not found")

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
            use_stream = bool(parsed_payload.get("stream"))
            is_retry = _has_assistant_message(messages)

            if scenario == "malformed_always" or (scenario == "malformed_once" and not is_retry):
                content_str = "réponse brute non JSON"
                done = True
                done_reason = "stop"
            else:
                if scenario == "invalid_schema_once" and not is_retry:
                    inner_content = _build_invalid_schema_content(json_schema)
                else:
                    inner_content = _build_chat_content(messages, json_schema, contextual=contextual)
                content_str = json.dumps(inner_content, ensure_ascii=False)
                done = scenario != "incomplete_done"
                done_reason = "stop" if done else "length"

            prompt_text = "\n".join(
                str(m.get("content", "")) for m in messages if isinstance(m, dict)
            )
            metrics = mock_token_metrics(prompt_text, content_str)

            trace_entry["status"] = 200
            if use_stream:
                chunks = _build_stream_chunks(content_str, metrics, done, done_reason)
                # Le scénario slow laisse le temps d'envoyer Ctrl+C pendant la
                # génération (issue #83) sans dépendre d'un vrai serveur Ollama.
                delay = max(stream_delay, 0.3 if scenario == "slow" else 0.0)
                return _MockStreamHTTPResponse(chunks, delay=delay)

            return _MockHTTPResponse({
                "model": metrics["model"],
                "message": {
                    "role": "assistant",
                    "content": content_str,
                },
                "done": done,
                "done_reason": done_reason,
                "prompt_eval_count": metrics["prompt_eval_count"],
                "eval_count": metrics["eval_count"],
                "thinking_tokens": metrics["thinking_tokens"],
                "output_tokens": metrics["output_tokens"],
                "total_duration": metrics["total_duration"],
                "load_duration": metrics["load_duration"],
                "prompt_eval_duration": metrics["prompt_eval_duration"],
                "eval_duration": metrics["eval_duration"],
            })

        if path.endswith("/models") and method == "GET":
            trace_entry["status"] = 200
            active = config.get_active_provider()
            active_model = config.get_active_model(active)
            spec = config.PROVIDER_SPECS.get(active)
            default_model = spec.default_model if spec else active_model
            models = list(dict.fromkeys([m for m in (active_model, default_model) if m]))
            return _MockHTTPResponse({"data": [{"id": m} for m in models]})

        if path.endswith("/chat/completions") and method == "POST":
            body_text = raw_data.decode("utf-8") if isinstance(raw_data, (bytes, bytearray)) else "{}"
            payload_openai = json.loads(body_text)
            trace_entry["status"] = 200
            return _mock_openai_chat(payload_openai, contextual=contextual, stream_delay=stream_delay)

        if path.endswith("/messages") and method == "POST":
            body_text = raw_data.decode("utf-8") if isinstance(raw_data, (bytes, bytearray)) else "{}"
            payload_anthropic = json.loads(body_text)
            trace_entry["status"] = 200
            return _mock_anthropic_messages(payload_anthropic, contextual=contextual, stream_delay=stream_delay)

        trace_entry["status"] = 404
        raise _http_error(url, 404, "Not Found", "endpoint not found")
    finally:
        if trace_file:
            _write_trace_line(trace_file, trace_entry)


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

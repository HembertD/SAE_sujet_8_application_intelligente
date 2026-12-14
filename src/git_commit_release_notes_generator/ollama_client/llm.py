"""Client Ollama pour la génération de messages de commit (module C).

Contrat : DiffFile (entrée) -> CommitMessage (sortie) validé Conventional
Commits. Le modèle renvoie du JSON structuré (contraint côté serveur via le
paramètre `format`), jamais une chaîne déjà formatée : c'est ce module qui
assemble la ligne finale, pour garantir le format par le code plutôt que par
la bonne volonté du LLM.
"""
from __future__ import annotations

from contextlib import contextmanager
import contextvars
from dataclasses import dataclass, field
import json
import logging
import re
import signal
import sys
import threading
import time
import urllib.error
import urllib.request
from pathlib import Path
from typing import Any, Callable, Iterator

from git_commit_release_notes_generator import config
from git_commit_release_notes_generator.config import (
    OLLAMA_BASE_URL,
    OLLAMA_MODEL,
    OLLAMA_NUM_CTX,
    OLLAMA_TIMEOUT_S,
)
from git_commit_release_notes_generator.models import CommitMessage, DiffFile, GenerationMetrics
from git_commit_release_notes_generator.ollama_client.exceptions import (
    CommitMessageValidationError,
    MalformedResponseError,
    OllamaCallError,
)
from git_commit_release_notes_generator.ollama_client.mock_llm import mock_ollama_urlopen

logger = logging.getLogger(__name__)

_PROMPT_PATH = Path(__file__).parent / "prompts" / "commit_message_system.txt"

_ALLOWED_TYPES = {
    "feat", "fix", "chore", "docs", "refactor", "test", "perf", "build", "ci",
}
_MAX_SUBJECT_LENGTH = 72
_PING_TIMEOUT_S = 3.0
_PROGRESS_EMIT_INTERVAL_S = 0.05
_MOCK_STREAM_DELAY_S = 0.05


def _safe_int(value: Any, default: int = 0) -> int:
    if isinstance(value, (int, float)) and not isinstance(value, bool):
        return int(value)
    return default


def _estimate_messages_tokens(messages: list[dict[str, Any]]) -> int:
    """Estime grossièrement le nombre de tokens en entrée (~4 caractères/token)."""
    total_chars = 0
    image_count = 0
    for msg in messages:
        content = msg.get("content")
        if content is not None:
            total_chars += len(str(content))
        images = msg.get("images")
        if isinstance(images, list):
            image_count += len(images)
    return max(1, (total_chars // 4) + (image_count * 256))


@dataclass
class GenerationTracker:
    """Accumule la consommation de tokens et la durée sur une session d'inférence."""

    model: str = ""
    on_progress: Callable[[dict[str, Any]], None] | None = None
    stream: bool = False
    start_time: float = field(default_factory=time.perf_counter)
    first_token_time: float | None = None
    phase: str = "prompt"
    detail: str = ""
    attempt: int = 0
    committed_prompt_tokens: int = 0
    committed_completion_tokens: int = 0
    committed_thinking_tokens: int = 0
    committed_output_tokens: int = 0
    server_duration_ns: int = 0
    load_duration_ns: int = 0
    prompt_eval_duration_ns: int = 0
    eval_duration_ns: int = 0
    active_prompt_est: int = 0
    active_completion_tokens: int = 0
    active_thinking_tokens: int = 0
    active_output_tokens: int = 0
    active_first_token_time: float | None = None
    _last_emit_time: float = 0.0
    _last_emitted_phase: str = ""
    _in_call: bool = False

    def __post_init__(self) -> None:
        if not self.model:
            self.model = OLLAMA_MODEL

    def set_phase(self, phase: str, detail: str = "", force: bool = True) -> None:
        self.phase = phase
        self.detail = detail
        self.emit(force=force)

    def begin_call(self, messages: list[dict[str, Any]]) -> None:
        self._in_call = True
        self.attempt += 1
        self.active_prompt_est = _estimate_messages_tokens(messages)
        self.active_completion_tokens = 0
        self.active_thinking_tokens = 0
        self.active_output_tokens = 0
        self.active_first_token_time = None
        if self.phase != "vision":
            self.phase = "retry" if self.attempt > 1 else "prompt"
        self.emit(force=True)

    def record_stream_chunk(self, thinking_piece: str, content_piece: str) -> None:
        if not thinking_piece and not content_piece:
            return
        now = time.perf_counter()
        if self.active_first_token_time is None:
            self.active_first_token_time = now
        if self.first_token_time is None:
            self.first_token_time = now
        if thinking_piece:
            self.active_thinking_tokens += 1
            self.active_completion_tokens += 1
            if self.phase != "vision":
                self.phase = "thinking"
        if content_piece:
            self.active_output_tokens += 1
            self.active_completion_tokens += 1
            if self.phase != "vision":
                self.phase = "generating"
        self.emit(force=False)

    def finish_call(self, payload: dict[str, Any]) -> None:
        model_name = payload.get("model")
        if isinstance(model_name, str) and model_name.strip():
            self.model = model_name.strip()

        prompt_raw = payload.get("prompt_eval_count")
        eval_raw = payload.get("eval_count")
        prompt_count = max(0, _safe_int(prompt_raw)) if prompt_raw is not None else 0
        if eval_raw is not None and _safe_int(eval_raw) > 0:
            completion_count = _safe_int(eval_raw)
        else:
            completion_count = self.active_completion_tokens

        if "thinking_tokens" in payload or "output_tokens" in payload:
            thinking_count = max(0, _safe_int(payload.get("thinking_tokens")))
            output_count = max(0, _safe_int(payload.get("output_tokens")))
        else:
            thinking_count = min(self.active_thinking_tokens, completion_count)
            output_count = max(0, completion_count - thinking_count)

        self.committed_prompt_tokens += prompt_count
        self.committed_completion_tokens += completion_count
        self.committed_thinking_tokens += thinking_count
        self.committed_output_tokens += output_count
        self.server_duration_ns += max(0, _safe_int(payload.get("total_duration")))
        self.load_duration_ns += max(0, _safe_int(payload.get("load_duration")))
        self.prompt_eval_duration_ns += max(0, _safe_int(payload.get("prompt_eval_duration")))
        self.eval_duration_ns += max(0, _safe_int(payload.get("eval_duration")))

        self.active_prompt_est = 0
        self.active_completion_tokens = 0
        self.active_thinking_tokens = 0
        self.active_output_tokens = 0
        self.active_first_token_time = None
        self._in_call = False
        self.emit(force=True)

    def abort_active_call(self) -> None:
        if not self._in_call:
            return
        if self.active_completion_tokens > 0:
            self.committed_completion_tokens += self.active_completion_tokens
            self.committed_thinking_tokens += self.active_thinking_tokens
            self.committed_output_tokens += self.active_output_tokens
        self.active_prompt_est = 0
        self.active_completion_tokens = 0
        self.active_thinking_tokens = 0
        self.active_output_tokens = 0
        self.active_first_token_time = None
        self._in_call = False

    def _compute_tps(self) -> float:
        now = time.perf_counter()
        if self.active_completion_tokens > 0 and self.active_first_token_time is not None:
            return round(self.active_completion_tokens / max(0.05, now - self.active_first_token_time), 1)
        if self.eval_duration_ns > 0 and self.committed_completion_tokens > 0:
            return round(self.committed_completion_tokens / (self.eval_duration_ns / 1e9), 1)
        if self.first_token_time is not None and self.committed_completion_tokens > 0:
            return round(self.committed_completion_tokens / max(0.05, now - self.first_token_time), 1)
        return 0.0

    def emit(self, force: bool = False) -> None:
        if self.on_progress is None:
            return
        now = time.perf_counter()
        if (
            not force
            and self.phase == self._last_emitted_phase
            and (now - self._last_emit_time) < _PROGRESS_EMIT_INTERVAL_S
        ):
            return

        prompt_tokens = self.committed_prompt_tokens + self.active_prompt_est
        completion_tokens = self.committed_completion_tokens + self.active_completion_tokens
        thinking_tokens = self.committed_thinking_tokens + self.active_thinking_tokens
        output_tokens = self.committed_output_tokens + self.active_output_tokens

        event: dict[str, Any] = {
            "event": "progress",
            "phase": self.phase,
            "detail": self.detail,
            "model": self.model,
            "attempt": self.attempt,
            "prompt_tokens": prompt_tokens,
            "completion_tokens": completion_tokens,
            "total_tokens": prompt_tokens + completion_tokens,
            "thinking_tokens": thinking_tokens,
            "output_tokens": output_tokens,
            "elapsed_ms": int((now - self.start_time) * 1000),
            "tokens_per_second": self._compute_tps(),
            "prompt_estimated": self._in_call and self.active_prompt_est > 0,
        }
        self._last_emit_time = now
        self._last_emitted_phase = self.phase
        self.on_progress(event)

    def to_metrics(self) -> GenerationMetrics:
        elapsed_ms = max(0, int((time.perf_counter() - self.start_time) * 1000))
        total_tokens = self.committed_prompt_tokens + self.committed_completion_tokens
        return GenerationMetrics(
            model=self.model,
            prompt_tokens=self.committed_prompt_tokens,
            completion_tokens=self.committed_completion_tokens,
            total_tokens=total_tokens,
            thinking_tokens=self.committed_thinking_tokens,
            output_tokens=self.committed_output_tokens,
            duration_ms=elapsed_ms,
            server_duration_ms=int(self.server_duration_ns // 1_000_000),
            load_duration_ms=int(self.load_duration_ns // 1_000_000),
            prompt_eval_duration_ms=int(self.prompt_eval_duration_ns // 1_000_000),
            eval_duration_ms=int(self.eval_duration_ns // 1_000_000),
            tokens_per_second=self._compute_tps(),
            attempts=self.attempt,
        )


_ACTIVE_TRACKER: contextvars.ContextVar[GenerationTracker | None] = contextvars.ContextVar(
    "active_generation_tracker", default=None
)


def get_active_tracker() -> GenerationTracker | None:
    """Renvoie le traceur d'inférence actif dans le contexte courant, s'il existe."""
    return _ACTIVE_TRACKER.get()


@contextmanager
def track_generation(
    on_progress: Callable[[dict[str, Any]], None] | None = None,
    stream: bool = False,
    model: str = "",
) -> Iterator[GenerationTracker]:
    """Ouvre une session de suivi de tokens et durée pour les appels Ollama imbriqués."""
    tracker = GenerationTracker(
        model=model or OLLAMA_MODEL,
        on_progress=on_progress,
        stream=stream,
    )
    token = _ACTIVE_TRACKER.set(tracker)
    try:
        yield tracker
    finally:
        _ACTIVE_TRACKER.reset(token)


_JSON_SCHEMA = {
    "type": "object",
    "properties": {
        "type": {"type": "string", "enum": sorted(_ALLOWED_TYPES)},
        "scope": {"type": ["string", "null"]},
        "subject": {"type": "string"},
        "body": {"type": ["string", "null"]},
    },
    "required": ["type", "subject"],
    "additionalProperties": False,
}

# Préfixe d'intention explicite requis avant le mot-clé de type : sans lui,
# un mot comme "test" matcherait n'importe quelle phrase française normale
# ("un ajout de test", "ça casse le test...") sans rapport avec une consigne
# de type de commit.
_TYPE_INTENT_PREFIX = (
    r"(?:c'est|c'était|il faut que ce soit|je veux|je voudrais|"
    r"mets(?: ça)?(?: en)?|type\s*[:=])\s*(?:un\s+|une\s+|du\s+|de\s+)?"
)

_TYPE_KEYWORD_PATTERNS = {
    t: re.compile(_TYPE_INTENT_PREFIX + re.escape(t) + r"\b", re.IGNORECASE) for t in _ALLOWED_TYPES
}


def _extract_forced_type(feedback: str) -> str | None:
    """Détecte si le feedback utilisateur impose explicitement un type.

    Si le feedback contient une formulation d'intention explicite suivie
    d'un seul type Conventional Commits connu (ex: "c'est un fix", "je veux
    un fix", "type: fix"), ce type sera appliqué de façon déterministe sur
    le résultat final, sans dépendre du modèle pour ce champ. Si aucune
    formulation de ce genre n'est trouvée, ou si plusieurs types
    contradictoires le sont, retourne None : le modèle garde la main sur
    le choix du type.
    """
    if not feedback:
        return None
    found = {t for t, pattern in _TYPE_KEYWORD_PATTERNS.items() if pattern.search(feedback)}
    return found.pop() if len(found) == 1 else None


def _apply_forced_type(msg: CommitMessage, forced_type: str | None) -> CommitMessage:
    if forced_type and msg.type != forced_type:
        logger.info(
            "Type imposé par le feedback utilisateur : %s (le modèle avait proposé %s).",
            forced_type, msg.type,
        )
        msg.type = forced_type
    return msg


@dataclass
class PingResult:
    """Résultat de la vérification de joignabilité d'Ollama.

    Permet à la fois l'accès par attributs (.reachable, .latency_ms, .error, .installed_models)
    et le déballage direct en tuple (reachable, error) pour une compatibilité totale.
    """
    reachable: bool
    error: str | None = None
    latency_ms: int = 0
    installed_models: list[str] = field(default_factory=list)

    def __iter__(self):
        return iter((self.reachable, self.error))

    def __getitem__(self, index):
        return (self.reachable, self.error)[index]

    def __eq__(self, other):
        if isinstance(other, tuple) and len(other) == 2:
            return (self.reachable, self.error) == other
        return super().__eq__(other)

    def to_dict(self) -> dict:
        """Formate le résultat en dictionnaire pour le CLI Go."""
        data = {
            "success": True,
            "reachable": self.reachable,
            "latency_ms": self.latency_ms,
            "installed_models": self.installed_models,
        }
        if self.error:
            data["error"] = self.error
        return data


def list_ollama_models(timeout: float = _PING_TIMEOUT_S) -> list[str]:
    """Renvoie les noms des modèles installés sur le serveur Ollama (`GET /api/tags`).

    L'ordre renvoyé par le serveur est conservé et les doublons sont retirés.
    Une liste vide signifie que le serveur répond mais qu'aucun modèle n'est
    installé. Lève `OllamaCallError` si le serveur est injoignable ou si la
    réponse n'est pas exploitable : l'appelant distingue ainsi « aucun modèle »
    de « liste impossible à obtenir ».
    """
    tags_url = f"{OLLAMA_BASE_URL.rstrip('/')}/api/tags"
    request = urllib.request.Request(tags_url, headers={"User-Agent": "SmartCommit/1.0"})
    try:
        with _urlopen(request, timeout=timeout) as response:
            data = json.loads(response.read().decode("utf-8"))
    except (urllib.error.URLError, TimeoutError, OSError) as e:
        raise OllamaCallError(f"Serveur Ollama non joignable à {OLLAMA_BASE_URL} : {e}") from e
    except (UnicodeDecodeError, json.JSONDecodeError) as e:
        raise OllamaCallError(f"Réponse illisible de {tags_url} : {e}") from e

    raw_models = data.get("models") if isinstance(data, dict) else None
    if not isinstance(raw_models, list):
        raise OllamaCallError(f"Réponse inattendue de {tags_url} : champ 'models' absent.")

    # Seuls les noms texte non vides sont retenus : un nom numérique ou null
    # deviendrait un « modèle » que l'utilisateur pourrait choisir sans qu'il existe.
    names = [
        m["name"].strip()
        for m in raw_models
        if isinstance(m, dict) and isinstance(m.get("name"), str) and m["name"].strip()
    ]
    return list(dict.fromkeys(names))


def check_ollama_reachable(
    timeout: float = _PING_TIMEOUT_S, fetch_models: bool = False, validate_model: bool = False
) -> PingResult:
    """Vérifie la joignabilité du serveur Ollama et optionnellement les modèles installés.

    Mesure la latence en millisecondes et retourne un PingResult.
    Peut être déballé comme un tuple `reachable, error = check_ollama_reachable()`
    ou manipulé avec ses attributs (`res.reachable`, `res.latency_ms`, `res.error`, `res.installed_models`).
    Ne lève jamais d'exception.

    `validate_model=True` (implique `fetch_models=True`) vérifie en plus que
    `OLLAMA_MODEL` (configuré via `.env`) figure bien dans la liste des modèles
    installés sur le serveur, et échoue explicitement si ce n'est pas le cas,
    *avant* de tenter une génération (plutôt que de découvrir l'absence du
    modèle après coup, via une erreur HTTP 404 réactive lors de l'appel réel).
    Un serveur joignable mais sans aucun modèle échoue aussi. Seul un échec de
    lecture de `/api/tags` laisse passer : on ne conclut pas à l'absence d'un
    modèle à partir d'une liste qu'on n'a pas pu lire.
    """
    if validate_model:
        fetch_models = True

    start = time.perf_counter()
    try:
        req = urllib.request.Request(
            f"{OLLAMA_BASE_URL.rstrip('/')}/api/version",
            headers={"User-Agent": "SmartCommit/1.0"},
        )
        with _urlopen(req, timeout=timeout) as resp:
            _ = resp.read()
        latency_ms = int((time.perf_counter() - start) * 1000)

        installed_models: list[str] = []
        models_known = False  # True si /api/tags a été lu, même vide
        if fetch_models:
            try:
                installed_models = list_ollama_models(timeout=timeout)
                models_known = True
            except OllamaCallError as e:
                logger.debug(f"Impossible de récupérer les modèles Ollama : {e}")

        if validate_model and models_known and not installed_models:
            return PingResult(
                reachable=False,
                error=(
                    f"Aucun modèle n'est installé sur le serveur Ollama ({OLLAMA_BASE_URL}). "
                    f"Lancez `ollama pull {OLLAMA_MODEL}` puis réessayez."
                ),
                latency_ms=latency_ms,
                installed_models=installed_models,
            )

        if validate_model and models_known and OLLAMA_MODEL not in installed_models:
            return PingResult(
                reachable=False,
                error=(
                    f"Le modèle '{OLLAMA_MODEL}' n'est pas installé sur le serveur Ollama "
                    f"({OLLAMA_BASE_URL}). Modèles disponibles : {', '.join(installed_models) or 'aucun'}. "
                    f"Lancez `ollama pull {OLLAMA_MODEL}` ou vérifiez la variable OLLAMA_MODEL."
                ),
                latency_ms=latency_ms,
                installed_models=installed_models,
            )

        return PingResult(reachable=True, latency_ms=latency_ms, installed_models=installed_models)
    except urllib.error.URLError as e:
        return PingResult(
            reachable=False,
            error=f"Serveur Ollama non joignable à {OLLAMA_BASE_URL} : {e}",
            latency_ms=0,
            installed_models=[],
        )
    except Exception as e:
        return PingResult(
            reachable=False,
            error=f"Serveur Ollama non joignable à {OLLAMA_BASE_URL} : {e}",
            latency_ms=0,
            installed_models=[],
        )


# Alias sémantique
ping_ollama = check_ollama_reachable


def generate_commit_message(diff_files: list[DiffFile], feedback: str = "") -> CommitMessage:
    """Génère un CommitMessage validé à partir d'une liste de DiffFile.

    Un seul retry est tenté en cas d'échec de validation OU de réponse non-JSON
    malgré le format contraint, en réinjectant l'erreur constatée dans la
    conversation. Si le second essai échoue aussi, lève
    CommitMessageValidationError plutôt que de renvoyer un message bancal en
    silence.
    """
    if not diff_files:
        raise ValueError("generate_commit_message() nécessite au moins un DiffFile.")

    forced_type = _extract_forced_type(feedback)
    existing_tracker = get_active_tracker()

    if existing_tracker is None:
        with track_generation(stream=False) as local_tracker:
            return _generate_commit_message_with_tracker(diff_files, feedback, forced_type, local_tracker)
    return _generate_commit_message_with_tracker(diff_files, feedback, forced_type, existing_tracker)


def _generate_commit_message_with_tracker(
    diff_files: list[DiffFile],
    feedback: str,
    forced_type: str | None,
    tracker: GenerationTracker,
) -> CommitMessage:
    diff_summary = _build_diff_summary(diff_files)

    system_prompt = _PROMPT_PATH.read_text(encoding="utf-8")
    messages: list[dict] = [
        {"role": "system", "content": system_prompt},
        {"role": "user", "content": diff_summary},
    ]
    if feedback and feedback.strip():
        messages.append({
            "role": "user",
            "content": f"Consigne additionnelle de révision : {feedback.strip()}",
        })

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
            raw = _call_chat(messages)
        except MalformedResponseError as e:
            last_error = f"réponse non-JSON malgré le format contraint ({e.content!r})"
            logger.warning("Génération invalide (%s), tentative de retry.", last_error)
            messages.append({"role": "assistant", "content": e.content})
            continue

        error = _validate(raw)
        if error is None:
            result = _apply_forced_type(_to_commit_message(raw), forced_type)
            result.metrics = tracker.to_metrics()
            return result

        last_error = error
        logger.warning("Génération invalide (%s), tentative de retry.", error)
        messages.append({"role": "assistant", "content": json.dumps(raw, ensure_ascii=False)})

    raise CommitMessageValidationError(
        f"Échec de validation après retry : {last_error}"
    )


def _build_diff_summary(diff_files: list[DiffFile]) -> str:
    parts = []
    for f in diff_files:
        if f.is_binary:
            parts.append(f"Fichier: {f.path} (statut={f.status}, binaire : contenu non lisible, déduire l'intention du nom et du statut)")
        else:
            parts.append(f"Fichier: {f.path} (statut={f.status}, +{f.added}/-{f.removed})\n{f.patch}")
    return "\n\n".join(parts)


# Réponses HTTP actives, fermées par le gestionnaire de signaux pour couper
# immédiatement une requête Ollama en cours (issue #83).
_active_responses: set[Any] = set()
_active_responses_lock = threading.Lock()
_interrupted = threading.Event()


class CancelledByUserError(Exception):
    """L'utilisateur a interrompu la génération (Ctrl+C, Échap ou q)."""


def is_interrupted() -> bool:
    return _interrupted.is_set()


def request_cancellation() -> None:
    """Demande l'annulation et ferme les réponses HTTP actives."""
    _interrupted.set()
    with _active_responses_lock:
        responses = list(_active_responses)
    for response in responses:
        try:
            response.close()
        except Exception:  # pragma: no cover - fermeture best effort
            logger.debug("Impossible de fermer la réponse Ollama en cours", exc_info=True)


def install_signal_handlers() -> None:
    """Installe SIGINT/SIGTERM pour transformer l'interruption en annulation propre."""
    if not hasattr(signal, "SIGTERM"):
        return

    def _handler(signum: int, _frame: Any) -> None:
        logger.info("Signal %s reçu : annulation de la génération", signum)
        request_cancellation()

    signal.signal(signal.SIGINT, _handler)
    signal.signal(signal.SIGTERM, _handler)


def _urlopen(request: urllib.request.Request, timeout: float):
    """Point de transport HTTP unique vers Ollama (délègue au mock si MOCK_AI=True)."""
    if is_interrupted():
        raise CancelledByUserError("génération annulée par l'utilisateur")
    if config.MOCK_AI:
        return mock_ollama_urlopen(request, timeout=timeout, stream_delay=_MOCK_STREAM_DELAY_S)
    response = urllib.request.urlopen(request, timeout=timeout)
    with _active_responses_lock:
        _active_responses.add(response)
    return response


def _call_chat(messages: list[dict]) -> dict:
    return call_chat_json(messages, _JSON_SCHEMA)


def _iter_response_lines(response: Any) -> Iterator[bytes]:
    """Itère sur les lignes NDJSON d'une réponse HTTP (ou d'un mock minimal à .read())."""
    if hasattr(response, "readline"):
        while True:
            if is_interrupted():
                raise CancelledByUserError("génération annulée par l'utilisateur")
            line = response.readline()
            if not line:
                break
            yield line
    else:
        for line in response.read().splitlines():
            yield line


def _consume_chat_response(
    response: Any, stream: bool, tracker: GenerationTracker | None
) -> tuple[dict[str, Any], str]:
    """Lit une réponse /api/chat (streaming NDJSON ou bloc JSON) et retourne (payload_final, content)."""
    if not stream:
        payload = json.loads(response.read().decode("utf-8"))
        if not payload.get("done") or payload.get("done_reason") != "stop":
            raise OllamaCallError(f"Génération incomplète : done_reason={payload.get('done_reason')!r}")
        content = payload.get("message", {}).get("content")
        if not isinstance(content, str):
            raise OllamaCallError(f"Réponse Ollama sans contenu exploitable : {payload!r}")
        return payload, content

    content_parts: list[str] = []
    final_chunk: dict[str, Any] | None = None

    for raw_line in _iter_response_lines(response):
        text_line = raw_line.decode("utf-8").strip() if isinstance(raw_line, (bytes, bytearray)) else str(raw_line).strip()
        if not text_line:
            continue
        chunk = json.loads(text_line)
        if isinstance(chunk, dict) and chunk.get("error"):
            raise OllamaCallError(f"Erreur retournée par Ollama : {chunk['error']}")

        message = chunk.get("message") or {}
        if isinstance(message, dict):
            thinking_piece = message.get("thinking") or ""
            content_piece = message.get("content") or ""
            if isinstance(content_piece, str) and content_piece:
                content_parts.append(content_piece)
            if not chunk.get("done") and tracker is not None:
                tracker.record_stream_chunk(
                    thinking_piece if isinstance(thinking_piece, str) else "",
                    content_piece if isinstance(content_piece, str) else "",
                )

        if chunk.get("done"):
            final_chunk = chunk
            break

    if final_chunk is None:
        raise OllamaCallError("Génération incomplète : flux Ollama interrompu avant done=true")
    if final_chunk.get("done_reason") != "stop":
        raise OllamaCallError(f"Génération incomplète : done_reason={final_chunk.get('done_reason')!r}")

    content = "".join(content_parts)
    if not content:
        fallback_content = final_chunk.get("message", {}).get("content")
        if isinstance(fallback_content, str):
            content = fallback_content
        else:
            raise OllamaCallError(f"Réponse Ollama sans contenu exploitable : {final_chunk!r}")

    return final_chunk, content


def call_chat_json(messages: list[dict], json_schema: dict) -> dict:
    """Appelle /api/chat avec un `format` JSON contraint et renvoie le contenu parsé.

    Socle d'appel réutilisable par d'autres sous-modules ollama_client (ex:
    résolution de conflits de merge, release notes, vision) qui ont besoin de
    la même robustesse réseau avec un schéma JSON différent. Le mode `MOCK_AI`
    est géré de manière transparente au niveau du transport HTTP (`_urlopen`).
    """
    tracker = get_active_tracker()
    use_stream = bool(tracker is not None and tracker.stream)
    if tracker is not None:
        tracker.begin_call(messages)

    body = {
        "model": OLLAMA_MODEL,
        "messages": messages,
        "stream": use_stream,
        "format": json_schema,
        # Sans ça, Ollama utilise sa fenêtre de contexte par défaut (souvent
        # bien plus petite que la fenêtre native du modèle) et tronque
        # silencieusement le début du diff sur les cas volumineux.
        "options": {"num_ctx": OLLAMA_NUM_CTX},
    }
    request = urllib.request.Request(
        url=f"{OLLAMA_BASE_URL}/api/chat",
        data=json.dumps(body).encode("utf-8"),
        headers={"Content-Type": "application/json"},
        method="POST",
    )

    try:
        with _urlopen(request, timeout=OLLAMA_TIMEOUT_S) as response:
            final_payload, content = _consume_chat_response(response, use_stream, tracker)
    except urllib.error.HTTPError as e:
        if tracker is not None:
            tracker.abort_active_call()
        # HTTPError est une sous-classe d'OSError : ce handler doit passer avant.
        raw_error = ""
        try:
            raw_error = e.read().decode("utf-8", errors="replace")
        except Exception:
            raw_error = ""

        error_detail = raw_error.strip()
        try:
            error_payload = json.loads(raw_error)
            error_detail = str(
                error_payload.get("error")
                or error_payload.get("message")
                or error_detail
            ).strip()
        except (json.JSONDecodeError, AttributeError, TypeError):
            pass

        if e.code == 404 and "model" in error_detail.lower():
            raise OllamaCallError(
                f"Le modèle '{OLLAMA_MODEL}' n'est pas installé sur le serveur Ollama "
                f"({OLLAMA_BASE_URL}). Lancez `ollama pull {OLLAMA_MODEL}` "
                "ou vérifiez la variable OLLAMA_MODEL."
            ) from e

        raise OllamaCallError(
            f"Erreur HTTP {e.code} du serveur Ollama à {OLLAMA_BASE_URL} : "
            f"{error_detail or e.reason}"
        ) from e
    except OSError as e:
        if tracker is not None:
            tracker.abort_active_call()
        # OSError (pas seulement urllib.error.URLError) : un timeout survenant
        # pendant la lecture de la reponse (apres connexion etablie) peut
        # remonter comme un TimeoutError brut, non enveloppe par urllib.
        # URLError est lui-meme une sous-classe d'OSError, donc ce handler
        # couvre les deux cas sous une seule erreur applicative.
        raise OllamaCallError(f"Impossible de joindre Ollama à {OLLAMA_BASE_URL} : {e}") from e
    except json.JSONDecodeError as e:
        if tracker is not None:
            tracker.abort_active_call()
        raise OllamaCallError(f"Réponse non-JSON depuis Ollama : {e}") from e
    except OllamaCallError:
        if tracker is not None:
            tracker.abort_active_call()
        raise

    if tracker is not None:
        tracker.finish_call(final_payload)

    try:
        return json.loads(content)
    except json.JSONDecodeError as e:
        raise MalformedResponseError(
            content, f"Contenu non-JSON malgré le format contraint : {content!r}"
        ) from e


def _validate(raw: dict) -> str | None:
    """Retourne None si `raw` est valide, sinon un message d'erreur explicite."""
    commit_type = raw.get("type")
    if commit_type not in _ALLOWED_TYPES:
        return f"type {commit_type!r} hors de la liste autorisée {sorted(_ALLOWED_TYPES)}"

    subject = raw.get("subject")
    if not isinstance(subject, str) or not subject.strip():
        return "subject manquant ou vide"
    if len(subject) > _MAX_SUBJECT_LENGTH:
        return f"subject trop long ({len(subject)} > {_MAX_SUBJECT_LENGTH} caractères)"
    if subject.rstrip().endswith("."):
        return "subject ne doit pas se terminer par un point"

    return None


def _to_commit_message(raw: dict) -> CommitMessage:
    return CommitMessage(
        type=raw["type"],
        scope=raw.get("scope"),
        subject=raw["subject"],
        body=raw.get("body"),
    )

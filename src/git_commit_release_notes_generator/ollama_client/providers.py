"""Adaptateurs multi-fournisseurs pour la couche LLM (module C).

Deux modes d'utilisation :
- **Par URL** (défaut) : `OllamaProvider` (`/api/chat`, `/api/tags`, `/api/version`).
- **Par clé API** : détection automatique du fournisseur depuis le préfixe de la clé
  (`LLM_API_KEY`) ou sélection explicite (`LLM_PROVIDER`), couvrant :
  - `anthropic` (Claude) : protocole natif Anthropic Messages (`/v1/messages`).
  - `openai` (ChatGPT), `gemini` (Google), `groq`, `openrouter`, `xai` (Grok),
    `deepseek`, `mistral`, `perplexity`, `fireworks`, `huggingface` :
    protocole OpenAI-compatible (`/chat/completions`, `/models`) via
    `OpenAICompatibleProvider`.

Sécurité : aucune clé API n'est jamais journalisée ni incluse dans les messages
d'erreur ou sur `stdout`.
"""
from __future__ import annotations

import copy
import json
import logging
import time
import urllib.error
import urllib.request
from typing import Any

from git_commit_release_notes_generator import config
from git_commit_release_notes_generator.config import PROVIDER_SPECS, ProviderSpec
from git_commit_release_notes_generator.ollama_client.base import LLMProvider
from git_commit_release_notes_generator.ollama_client.exceptions import (
    MalformedResponseError,
    OllamaCallError,
)

logger = logging.getLogger(__name__)

_ANTHROPIC_VERSION = "2023-06-01"
_ANTHROPIC_MAX_TOKENS = 4096
_ANTHROPIC_THINKING_BUDGETS: dict[str, tuple[int, int]] = {
    "low": (1024, 8192),
    "medium": (4096, 12288),
    "high": (10240, 16384),
    "max": (16384, 24576),
}
_USER_AGENT = "Gitelligence/1.0"

# Cache mémoire (provider, model_lower) -> True si le modèle supporte reasoning_effort / think, False sinon.
_REASONING_SUPPORT_CACHE: dict[tuple[str, str], bool] = {}


def clear_reasoning_support_cache() -> None:
    """Vide le cache mémoire de compatibilité reasoning_effort / think."""
    _REASONING_SUPPORT_CACHE.clear()


# Couples (fournisseur, préfixe_modèle_en_minuscule) connus pour rejeter reasoning_effort / think.
_STATIC_UNSUPPORTED_REASONING_PREFIXES: tuple[tuple[str, str], ...] = (
    # Google Gemini
    ("gemini", "gemma-"),
    ("gemini", "gemini-1.5-"),
    ("gemini", "gemini-1.0-"),
    ("gemini", "gemini-2.0-flash-lite"),
    ("gemini", "text-embedding-"),
    # OpenAI
    ("openai", "gpt-4o"),
    ("openai", "gpt-4-turbo"),
    ("openai", "gpt-4.1"),
    ("openai", "gpt-4"),
    ("openai", "gpt-3.5-"),
    # Groq
    ("groq", "llama-3.1-"),
    ("groq", "llama-3.3-"),
    ("groq", "llama3-"),
    ("groq", "gemma2-"),
    ("groq", "mixtral-"),
    # Mistral
    ("mistral", "mistral-small"),
    ("mistral", "mistral-large"),
    ("mistral", "codestral-"),
    # Autres fournisseurs OpenAI-compatibles
    ("deepseek", "deepseek-chat"),
    ("xai", "grok-2"),
)


def _is_reasoning_statically_unsupported(provider_name: str, model: str) -> bool:
    """Règles statiques pour les couples (fournisseur, modèle) connus comme incompatibles."""
    model_lower = model.lower()
    return any(
        provider_name == provider and model_lower.startswith(prefix)
        for provider, prefix in _STATIC_UNSUPPORTED_REASONING_PREFIXES
    )


def _is_reasoning_param_http_400(exc: urllib.error.HTTPError, param_name: str) -> bool:
    """Indique si une erreur HTTP 400 semble liée au paramètre de raisonnement envoyé."""
    if exc.code != 400:
        return False
    detail = _extract_http_error_detail(exc).lower()
    if not detail:
        return False
    return param_name.lower() in detail or (
        param_name == "think" and "thinking" in detail
    )


def _detect_ollama_thinking_support(base_url: str, model: str) -> bool | None:
    """Interroge POST /api/show d'Ollama pour savoir si le modèle expose la capacité `thinking`."""
    from git_commit_release_notes_generator.ollama_client import llm

    url = f"{base_url.rstrip('/')}/api/show"
    req = urllib.request.Request(
        url=url,
        data=json.dumps({"model": model}).encode("utf-8"),
        headers={"Content-Type": "application/json"},
        method="POST",
    )
    try:
        with llm._urlopen(req, timeout=3.0) as resp:
            payload = json.loads(resp.read().decode("utf-8"))
    except Exception:
        return None
    capabilities = payload.get("capabilities") if isinstance(payload, dict) else None
    if isinstance(capabilities, list):
        return "thinking" in [str(c).lower() for c in capabilities]
    return None


def _detect_openrouter_reasoning_support(
    base_url: str, headers: dict[str, str], model: str
) -> bool | None:
    """Interroge GET /models d'OpenRouter pour lire `supported_parameters` du modèle."""
    from git_commit_release_notes_generator.ollama_client import llm

    url = f"{base_url.rstrip('/')}/models"
    req = urllib.request.Request(url=url, headers=headers, method="GET")
    try:
        with llm._urlopen(req, timeout=3.0) as resp:
            payload = json.loads(resp.read().decode("utf-8"))
    except Exception:
        return None
    data = payload.get("data") if isinstance(payload, dict) else None
    if not isinstance(data, list):
        return None
    model_lower = model.lower()
    for item in data:
        if not isinstance(item, dict):
            continue
        item_id = str(item.get("id", "")).lower()
        if item_id == model_lower:
            params = item.get("supported_parameters")
            if isinstance(params, list):
                params_lower = {str(p).lower() for p in params}
                return "reasoning" in params_lower or "reasoning_effort" in params_lower
            return None
    return None


def _should_send_reasoning_param(
    provider_name: str,
    model: str,
    *,
    base_url: str = "",
    headers: dict[str, str] | None = None,
) -> bool:
    """Détermine s'il faut inclure reasoning_effort / think pour ce couple (provider, model).

    Ordre de résolution :
    1. Cache mémoire (détection dynamique précédente ou fallback HTTP 400).
    2. Détection dynamique quand l'API l'expose (Ollama `/api/show`, OpenRouter `/models`).
    3. Règles statiques connues comme incompatibles.
    4. Par défaut, True (avec filet de sécurité HTTP 400 lors de l'appel).
    """
    cache_key = (provider_name, model.lower())
    if cache_key in _REASONING_SUPPORT_CACHE:
        return _REASONING_SUPPORT_CACHE[cache_key]

    detected: bool | None = None
    if provider_name == "ollama" and base_url:
        detected = _detect_ollama_thinking_support(base_url, model)
    elif provider_name == "openrouter" and base_url:
        detected = _detect_openrouter_reasoning_support(base_url, headers or {}, model)

    if detected is not None:
        _REASONING_SUPPORT_CACHE[cache_key] = detected
        return detected

    if _is_reasoning_statically_unsupported(provider_name, model):
        _REASONING_SUPPORT_CACHE[cache_key] = False
        return False
    return True


def _detect_image_media_type(b64_data: str) -> str:
    """Déduit le type MIME d'une image encodée en base64 à partir de ses premiers octets."""
    prefix = (b64_data or "").strip()
    if prefix.startswith("/9j/"):
        return "image/jpeg"
    if prefix.startswith("R0lGO"):
        return "image/gif"
    if prefix.startswith("UklGR"):
        return "image/webp"
    return "image/png"


def _extract_http_error_detail(exc: urllib.error.HTTPError) -> str:
    """Extrait un détail lisible depuis le corps JSON/texte d'une HTTPError sans exposer de secrets."""
    raw_error = ""
    try:
        raw_error = exc.read().decode("utf-8", errors="replace")
    except Exception:
        raw_error = ""

    detail = raw_error.strip()
    try:
        payload = json.loads(raw_error)
        if isinstance(payload, dict):
            err_field = payload.get("error")
            if isinstance(err_field, dict):
                detail = str(err_field.get("message") or err_field.get("type") or detail).strip()
            elif err_field:
                detail = str(err_field).strip()
            elif payload.get("message"):
                detail = str(payload["message"]).strip()
    except (json.JSONDecodeError, AttributeError, TypeError):
        pass
    return detail or str(exc.reason or "")


def _prepare_openai_schema(json_schema: dict[str, Any]) -> dict[str, Any]:
    """Adapte un schéma JSON au mode `strict: true` d'OpenAI Structured Outputs.

    OpenAI (et les endpoints compatibles en mode strict) exige que
    `additionalProperties` soit `False` et que toutes les propriétés déclarées
    figurent dans `required` (les champs optionnels acceptant déjà `null`).
    """
    schema = copy.deepcopy(json_schema)
    if schema.get("type") == "object" and isinstance(schema.get("properties"), dict):
        schema["additionalProperties"] = False
        schema["required"] = list(schema["properties"].keys())
    return schema


def _convert_messages_for_openai(
    messages: list[dict[str, Any]],
    json_schema_hint: dict[str, Any] | None = None,
) -> list[dict[str, Any]]:
    """Convertit les messages internes (y compris `images` base64) vers le format OpenAI."""
    converted: list[dict[str, Any]] = []
    for msg in messages:
        role = msg.get("role", "user")
        content = msg.get("content", "")
        images = msg.get("images")
        if isinstance(images, list) and images:
            parts: list[dict[str, Any]] = []
            if content:
                parts.append({"type": "text", "text": str(content)})
            for img_b64 in images:
                media_type = _detect_image_media_type(str(img_b64))
                parts.append({
                    "type": "image_url",
                    "image_url": {"url": f"data:{media_type};base64,{img_b64}"},
                })
            converted.append({"role": role, "content": parts})
        else:
            converted.append({"role": role, "content": str(content)})

    if json_schema_hint is not None:
        hint = (
            "\n\nRéponds STRICTEMENT avec un objet JSON valide conforme à ce schéma "
            f"(sans texte autour ni balises Markdown) :\n{json.dumps(json_schema_hint, ensure_ascii=False)}"
        )
        if converted and converted[0].get("role") == "system" and isinstance(converted[0].get("content"), str):
            converted[0] = {"role": "system", "content": converted[0]["content"] + hint}
        else:
            converted.insert(0, {"role": "system", "content": hint.strip()})

    return converted


def _convert_messages_for_anthropic(
    messages: list[dict[str, Any]],
) -> tuple[str, list[dict[str, Any]]]:
    """Sépare le prompt système et convertit les messages vers le format Anthropic.

    L'API Anthropic place le prompt système dans un champ `system` séparé et
    demande l'alternance `user` / `assistant` : les messages consécutifs du
    même rôle (ex: diff + consigne additionnelle) sont donc fusionnés.
    """
    system_parts: list[str] = []
    converted: list[dict[str, Any]] = []

    for msg in messages:
        role = str(msg.get("role", "user"))
        content = msg.get("content", "")
        images = msg.get("images")

        if role == "system":
            if content:
                system_parts.append(str(content))
            continue

        blocks: list[dict[str, Any]] = []
        if isinstance(images, list) and images:
            for img_b64 in images:
                media_type = _detect_image_media_type(str(img_b64))
                blocks.append({
                    "type": "image",
                    "source": {
                        "type": "base64",
                        "media_type": media_type,
                        "data": str(img_b64),
                    },
                })
        if content:
            blocks.append({"type": "text", "text": str(content)})

        if not blocks:
            continue

        if converted and converted[-1]["role"] == role:
            prev_content = converted[-1]["content"]
            if isinstance(prev_content, str):
                prev_blocks: list[dict[str, Any]] = [{"type": "text", "text": prev_content}]
            else:
                prev_blocks = list(prev_content)
            prev_blocks.extend(blocks)
            converted[-1]["content"] = prev_blocks
        else:
            if len(blocks) == 1 and blocks[0]["type"] == "text":
                converted.append({"role": role, "content": blocks[0]["text"]})
            else:
                converted.append({"role": role, "content": blocks})

    return "\n\n".join(system_parts), converted


class OllamaProvider(LLMProvider):
    """Adaptateur pour le serveur Ollama (mode par URL : local, Docker ou IUT)."""

    name = "ollama"

    def get_model(self) -> str:
        from git_commit_release_notes_generator.ollama_client import llm

        return llm.OLLAMA_MODEL

    def list_models(self, timeout: float = 3.0) -> list[str]:
        from git_commit_release_notes_generator.ollama_client import llm

        base_url = llm.OLLAMA_BASE_URL
        tags_url = f"{base_url.rstrip('/')}/api/tags"
        request = urllib.request.Request(tags_url, headers={"User-Agent": "SmartCommit/1.0"})
        try:
            with llm._urlopen(request, timeout=timeout) as response:
                data = json.loads(response.read().decode("utf-8"))
        except (urllib.error.URLError, TimeoutError, OSError) as e:
            raise OllamaCallError(f"Serveur Ollama non joignable à {base_url} : {e}") from e
        except (UnicodeDecodeError, json.JSONDecodeError) as e:
            raise OllamaCallError(f"Réponse illisible de {tags_url} : {e}") from e

        raw_models = data.get("models") if isinstance(data, dict) else None
        if not isinstance(raw_models, list):
            raise OllamaCallError(f"Réponse inattendue de {tags_url} : champ 'models' absent.")

        names = [
            m["name"].strip()
            for m in raw_models
            if isinstance(m, dict) and isinstance(m.get("name"), str) and m["name"].strip()
        ]
        return list(dict.fromkeys(names))

    def check_reachable(
        self,
        timeout: float = 3.0,
        fetch_models: bool = False,
        validate_model: bool = False,
    ) -> Any:
        from git_commit_release_notes_generator.ollama_client import llm

        if validate_model:
            fetch_models = True

        base_url = llm.OLLAMA_BASE_URL
        model = llm.OLLAMA_MODEL
        start = time.perf_counter()
        try:
            req = urllib.request.Request(
                f"{base_url.rstrip('/')}/api/version",
                headers={"User-Agent": "SmartCommit/1.0"},
            )
            with llm._urlopen(req, timeout=timeout) as resp:
                _ = resp.read()
            latency_ms = int((time.perf_counter() - start) * 1000)

            installed_models: list[str] = []
            models_known = False
            if fetch_models:
                try:
                    installed_models = self.list_models(timeout=timeout)
                    models_known = True
                except OllamaCallError as e:
                    logger.debug(f"Impossible de récupérer les modèles Ollama : {e}")

            if validate_model and models_known and not installed_models:
                return llm.PingResult(
                    reachable=False,
                    error=(
                        f"Aucun modèle n'est installé sur le serveur Ollama ({base_url}). "
                        f"Lancez `ollama pull {model}` puis réessayez."
                    ),
                    latency_ms=latency_ms,
                    installed_models=installed_models,
                    provider=self.name,
                )

            if validate_model and models_known and model not in installed_models:
                return llm.PingResult(
                    reachable=False,
                    error=(
                        f"Le modèle '{model}' n'est pas installé sur le serveur Ollama "
                        f"({base_url}). Modèles disponibles : {', '.join(installed_models) or 'aucun'}. "
                        f"Lancez `ollama pull {model}` ou vérifiez la variable OLLAMA_MODEL."
                    ),
                    latency_ms=latency_ms,
                    installed_models=installed_models,
                    provider=self.name,
                )

            return llm.PingResult(
                reachable=True,
                latency_ms=latency_ms,
                installed_models=installed_models,
                provider=self.name,
            )
        except urllib.error.URLError as e:
            return llm.PingResult(
                reachable=False,
                error=f"Serveur Ollama non joignable à {base_url} : {e}",
                latency_ms=0,
                installed_models=[],
                provider=self.name,
            )
        except Exception as e:
            return llm.PingResult(
                reachable=False,
                error=f"Serveur Ollama non joignable à {base_url} : {e}",
                latency_ms=0,
                installed_models=[],
                provider=self.name,
            )

    def call_chat_json(
        self,
        messages: list[dict[str, Any]],
        json_schema: dict[str, Any],
        tracker: Any | None = None,
    ) -> dict[str, Any]:
        from git_commit_release_notes_generator.ollama_client import llm

        use_stream = bool(tracker is not None and tracker.stream)
        if tracker is not None:
            tracker.begin_call(messages)

        base_url = llm.OLLAMA_BASE_URL
        model = llm.OLLAMA_MODEL
        body: dict[str, Any] = {
            "model": model,
            "messages": messages,
            "stream": use_stream,
            "format": json_schema,
            "options": {"num_ctx": llm.OLLAMA_NUM_CTX},
        }
        effort = config.get_reasoning_effort()
        if effort != "auto" and _should_send_reasoning_param(
            self.name, model, base_url=base_url
        ):
            if effort == "off":
                body["think"] = False
            elif effort in ("low", "medium", "high", "max"):
                body["think"] = effort

        def _send_ollama(payload: dict[str, Any]) -> tuple[dict[str, Any], str]:
            req = urllib.request.Request(
                url=f"{base_url}/api/chat",
                data=json.dumps(payload).encode("utf-8"),
                headers={"Content-Type": "application/json"},
                method="POST",
            )
            with llm._urlopen(req, timeout=llm.OLLAMA_TIMEOUT_S) as response:
                return llm._consume_chat_response(response, use_stream, tracker)

        try:
            try:
                final_payload, content = _send_ollama(body)
            except urllib.error.HTTPError as e:
                if "think" in body and _is_reasoning_param_http_400(e, "think"):
                    logger.warning(
                        "Le modèle Ollama '%s' a rejeté le paramètre 'think' (HTTP 400) ; "
                        "nouvelle tentative sans ce paramètre.",
                        model,
                    )
                    _REASONING_SUPPORT_CACHE[(self.name, model.lower())] = False
                    body.pop("think", None)
                    final_payload, content = _send_ollama(body)
                else:
                    raise
        except urllib.error.HTTPError as e:
            if tracker is not None:
                tracker.abort_active_call()
            error_detail = _extract_http_error_detail(e)
            if e.code == 404 and "model" in error_detail.lower():
                raise OllamaCallError(
                    f"Le modèle '{model}' n'est pas installé sur le serveur Ollama "
                    f"({base_url}). Lancez `ollama pull {model}` "
                    "ou vérifiez la variable OLLAMA_MODEL."
                ) from e
            raise OllamaCallError(
                f"Erreur HTTP {e.code} du serveur Ollama à {base_url} : "
                f"{error_detail or e.reason}"
            ) from e
        except OSError as e:
            if tracker is not None:
                tracker.abort_active_call()
            raise OllamaCallError(f"Impossible de joindre Ollama à {base_url} : {e}") from e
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


class OpenAICompatibleProvider(LLMProvider):
    """Adaptateur générique pour tous les fournisseurs exposant une API OpenAI-compatible.

    Couvre OpenAI (ChatGPT), Google Gemini, Groq, OpenRouter, xAI (Grok),
    DeepSeek, Mistral AI, Perplexity, Fireworks AI et Hugging Face.
    """

    def __init__(self, provider_id: str = "openai") -> None:
        spec = PROVIDER_SPECS.get(provider_id)
        if spec is None or spec.protocol != "openai":
            raise OllamaCallError(f"Fournisseur OpenAI-compatible inconnu : '{provider_id}'.")
        self._spec: ProviderSpec = spec
        self.name = spec.name

    @property
    def display_name(self) -> str:
        return self._spec.display_name

    def get_model(self) -> str:
        return config.get_active_model(self.name)

    def _get_base_url(self) -> str:
        return (config.get_provider_base_url(self.name) or self._spec.default_base_url).rstrip("/")

    def _require_api_key(self) -> str:
        api_key = config.get_provider_api_key(self.name)
        if not api_key and not config.MOCK_AI:
            env_hint = (
                f"LLM_API_KEY (ou {self._spec.api_key_env})"
                if self._spec.api_key_env
                else "LLM_API_KEY"
            )
            raise OllamaCallError(
                f"Clé API {self.display_name} manquante. Définissez {env_hint} "
                "dans votre fichier .env ou dans votre environnement système."
            )
        return api_key or f"mock-{self.name}-key"

    def _headers(self, api_key: str) -> dict[str, str]:
        headers = {
            "Authorization": f"Bearer {api_key}",
            "Content-Type": "application/json",
            "User-Agent": _USER_AGENT,
        }
        if self.name == "openrouter":
            headers["X-Title"] = "Gitelligence"
        return headers

    def _format_http_error(self, exc: urllib.error.HTTPError, model: str) -> OllamaCallError:
        detail = _extract_http_error_detail(exc)
        label = self.display_name
        key_hint = self._spec.api_key_env or "LLM_API_KEY"
        model_hint = self._spec.model_env or "LLM_MODEL"
        if exc.code == 401:
            return OllamaCallError(
                f"Clé API {label} invalide ou expirée (HTTP 401). Vérifiez LLM_API_KEY / {key_hint}."
            )
        if exc.code == 403:
            return OllamaCallError(
                f"Accès refusé par l'API {label} (HTTP 403) : {detail or 'droits insuffisants'}."
            )
        if exc.code == 404:
            return OllamaCallError(
                f"Le modèle {label} '{model}' est inconnu ou inaccessible (HTTP 404). "
                f"Vérifiez LLM_MODEL / {model_hint}."
            )
        if exc.code == 429:
            return OllamaCallError(
                f"Quota {label} dépassé ou limite de requêtes atteinte (HTTP 429) : {detail or 'réessayez plus tard'}."
            )
        if exc.code == 408:
            return OllamaCallError(f"Délai d'attente dépassé côté {label} (HTTP 408) : {detail}")
        return OllamaCallError(
            f"Erreur HTTP {exc.code} de l'API {label} : {detail or exc.reason}"
        )

    def list_models(self, timeout: float = 3.0) -> list[str]:
        from git_commit_release_notes_generator.ollama_client import llm

        api_key = self._require_api_key()
        url = f"{self._get_base_url()}/models"
        request = urllib.request.Request(url, headers=self._headers(api_key), method="GET")
        try:
            with llm._urlopen(request, timeout=timeout) as response:
                data = json.loads(response.read().decode("utf-8"))
        except urllib.error.HTTPError as e:
            raise self._format_http_error(e, self.get_model()) from e
        except (urllib.error.URLError, TimeoutError, OSError) as e:
            raise OllamaCallError(
                f"API {self.display_name} non joignable à {self._get_base_url()} : {e}"
            ) from e
        except (UnicodeDecodeError, json.JSONDecodeError) as e:
            raise OllamaCallError(f"Réponse illisible de {url} : {e}") from e

        raw_models = data.get("data") if isinstance(data, dict) else None
        if not isinstance(raw_models, list):
            raise OllamaCallError(f"Réponse inattendue de {url} : champ 'data' absent.")

        all_ids = [
            m["id"].strip()
            for m in raw_models
            if isinstance(m, dict) and isinstance(m.get("id"), str) and m["id"].strip()
        ]
        prefixes = self._spec.chat_model_prefixes
        if prefixes:
            chat_ids = [mid for mid in all_ids if mid.lower().startswith(prefixes)]
            selected = chat_ids if chat_ids else all_ids
        else:
            selected = all_ids
        return list(dict.fromkeys(sorted(selected)))

    def check_reachable(
        self,
        timeout: float = 3.0,
        fetch_models: bool = False,
        validate_model: bool = False,
    ) -> Any:
        from git_commit_release_notes_generator.ollama_client import llm

        model = self.get_model()
        start = time.perf_counter()
        try:
            models = self.list_models(timeout=timeout)
            latency_ms = int((time.perf_counter() - start) * 1000)
            installed_models = models if (fetch_models or validate_model) else []

            if validate_model and models and model not in models:
                # Certains endpoints (ex: Google Gemini) préfixent parfois les IDs par "models/"
                normalized = {m.removeprefix("models/") for m in models}
                if model.removeprefix("models/") not in normalized:
                    return llm.PingResult(
                        reachable=False,
                        error=(
                            f"Le modèle {self.display_name} '{model}' n'est pas disponible sur ce compte. "
                            f"Modèles détectés : {', '.join(models[:10])}. "
                            "Vérifiez la variable LLM_MODEL."
                        ),
                        latency_ms=latency_ms,
                        installed_models=installed_models,
                        provider=self.name,
                    )

            return llm.PingResult(
                reachable=True,
                latency_ms=latency_ms,
                installed_models=installed_models,
                provider=self.name,
            )
        except OllamaCallError as e:
            return llm.PingResult(
                reachable=False,
                error=str(e),
                latency_ms=0,
                installed_models=[],
                provider=self.name,
            )
        except Exception as e:
            return llm.PingResult(
                reachable=False,
                error=f"API {self.display_name} non joignable : {e}",
                latency_ms=0,
                installed_models=[],
                provider=self.name,
            )

    def _consume_response(
        self, response: Any, stream: bool, tracker: Any | None, fallback_model: str
    ) -> tuple[dict[str, Any], str]:
        from git_commit_release_notes_generator.ollama_client import llm

        label = self.display_name
        if not stream:
            payload = json.loads(response.read().decode("utf-8"))
            choices = payload.get("choices")
            if not isinstance(choices, list) or not choices:
                raise OllamaCallError(f"Réponse {label} sans choix exploitable : {payload!r}")
            first = choices[0]
            finish_reason = first.get("finish_reason")
            if finish_reason not in ("stop", None):
                raise OllamaCallError(f"Génération {label} incomplète : finish_reason={finish_reason!r}")
            message = first.get("message") or {}
            content = message.get("content")
            if not isinstance(content, str):
                raise OllamaCallError(f"Réponse {label} sans contenu texte : {payload!r}")
            usage = payload.get("usage") or {}
            metrics_payload = {
                "model": payload.get("model") or fallback_model,
                "prompt_eval_count": usage.get("prompt_tokens", 0),
                "eval_count": usage.get("completion_tokens", 0),
            }
            return metrics_payload, content

        content_parts: list[str] = []
        finish_reason: str | None = None
        model_name = fallback_model
        prompt_tokens = 0
        completion_tokens = 0

        for raw_line in llm._iter_response_lines(response):
            line = raw_line.decode("utf-8").strip() if isinstance(raw_line, (bytes, bytearray)) else str(raw_line).strip()
            if not line or not line.startswith("data:"):
                continue
            data_str = line[5:].strip()
            if data_str == "[DONE]":
                break
            chunk = json.loads(data_str)
            if isinstance(chunk, dict) and chunk.get("error"):
                err = chunk["error"]
                detail = err.get("message") if isinstance(err, dict) else str(err)
                raise OllamaCallError(f"Erreur retournée par {label} : {detail}")
            if isinstance(chunk.get("model"), str) and chunk["model"]:
                model_name = chunk["model"]
            usage = chunk.get("usage")
            if isinstance(usage, dict):
                prompt_tokens = usage.get("prompt_tokens", prompt_tokens)
                completion_tokens = usage.get("completion_tokens", completion_tokens)
            choices = chunk.get("choices") or []
            if choices and isinstance(choices[0], dict):
                delta = choices[0].get("delta") or {}
                reasoning_piece = delta.get("reasoning_content") or delta.get("reasoning") or ""
                if isinstance(reasoning_piece, str) and reasoning_piece and tracker is not None:
                    tracker.record_stream_chunk(reasoning_piece, "")
                piece = delta.get("content") or ""
                if isinstance(piece, str) and piece:
                    content_parts.append(piece)
                    if tracker is not None:
                        tracker.record_stream_chunk("", piece)
                if choices[0].get("finish_reason") is not None:
                    finish_reason = choices[0].get("finish_reason")

        if finish_reason not in ("stop", None):
            raise OllamaCallError(f"Génération {label} incomplète : finish_reason={finish_reason!r}")
        content = "".join(content_parts)
        if not content:
            raise OllamaCallError(f"Réponse {label} en streaming sans contenu exploitable.")
        metrics_payload = {
            "model": model_name,
            "prompt_eval_count": prompt_tokens,
            "eval_count": completion_tokens,
        }
        return metrics_payload, content

    def call_chat_json(
        self,
        messages: list[dict[str, Any]],
        json_schema: dict[str, Any],
        tracker: Any | None = None,
    ) -> dict[str, Any]:
        from git_commit_release_notes_generator.ollama_client import llm

        api_key = self._require_api_key()
        model = self.get_model()
        use_stream = bool(tracker is not None and tracker.stream)
        if tracker is not None:
            tracker.begin_call(messages)

        prepared_schema = _prepare_openai_schema(json_schema)
        if self._spec.supports_strict_json_schema:
            converted_messages = _convert_messages_for_openai(messages)
            response_format: dict[str, Any] = {
                "type": "json_schema",
                "json_schema": {
                    "name": "structured_response",
                    "strict": True,
                    "schema": prepared_schema,
                },
            }
        else:
            converted_messages = _convert_messages_for_openai(messages, json_schema_hint=prepared_schema)
            response_format = {"type": "json_object"}

        body: dict[str, Any] = {
            "model": model,
            "messages": converted_messages,
            "stream": use_stream,
            "response_format": response_format,
        }
        effort = config.get_reasoning_effort()
        headers = self._headers(api_key)
        base_url = self._get_base_url()
        if effort != "auto" and _should_send_reasoning_param(
            self.name, model, base_url=base_url, headers=headers
        ):
            if effort == "off":
                body["reasoning_effort"] = "none"
            elif effort in ("low", "medium", "high"):
                body["reasoning_effort"] = effort
            elif effort == "max":
                body["reasoning_effort"] = "high"
        if use_stream:
            body["stream_options"] = {"include_usage": True}

        url = f"{base_url}/chat/completions"

        def _send_openai(payload: dict[str, Any]) -> tuple[dict[str, Any], str]:
            req = urllib.request.Request(
                url=url,
                data=json.dumps(payload).encode("utf-8"),
                headers=headers,
                method="POST",
            )
            with llm._urlopen(req, timeout=llm.OLLAMA_TIMEOUT_S) as response:
                return self._consume_response(response, use_stream, tracker, model)

        try:
            try:
                metrics_payload, content = _send_openai(body)
            except urllib.error.HTTPError as e:
                if "reasoning_effort" in body and _is_reasoning_param_http_400(
                    e, "reasoning_effort"
                ):
                    logger.warning(
                        "Le modèle %s '%s' a rejeté 'reasoning_effort' (HTTP 400) ; "
                        "nouvelle tentative sans ce paramètre.",
                        self.display_name,
                        model,
                    )
                    _REASONING_SUPPORT_CACHE[(self.name, model.lower())] = False
                    body.pop("reasoning_effort", None)
                    metrics_payload, content = _send_openai(body)
                else:
                    raise
        except urllib.error.HTTPError as e:
            if tracker is not None:
                tracker.abort_active_call()
            raise self._format_http_error(e, model) from e
        except TimeoutError as e:
            if tracker is not None:
                tracker.abort_active_call()
            raise OllamaCallError(f"Délai d'attente dépassé lors de l'appel à {self.display_name} : {e}") from e
        except OSError as e:
            if tracker is not None:
                tracker.abort_active_call()
            raise OllamaCallError(
                f"Impossible de joindre l'API {self.display_name} à {self._get_base_url()} : {e}"
            ) from e
        except json.JSONDecodeError as e:
            if tracker is not None:
                tracker.abort_active_call()
            raise OllamaCallError(f"Réponse non-JSON depuis {self.display_name} : {e}") from e
        except OllamaCallError:
            if tracker is not None:
                tracker.abort_active_call()
            raise

        if tracker is not None:
            tracker.finish_call(metrics_payload)

        try:
            return json.loads(content)
        except json.JSONDecodeError as e:
            raise MalformedResponseError(
                content, f"Contenu {self.display_name} non-JSON malgré response_format : {content!r}"
            ) from e


class OpenAIProvider(OpenAICompatibleProvider):
    """Adaptateur dédié à OpenAI (ChatGPT), sous-classe de `OpenAICompatibleProvider`."""

    def __init__(self) -> None:
        super().__init__("openai")


class AnthropicProvider(LLMProvider):
    """Adaptateur pour l'API Anthropic (Claude)."""

    name = "anthropic"

    def get_model(self) -> str:
        return config.get_active_model("anthropic")

    def _get_base_url(self) -> str:
        return (config.get_provider_base_url("anthropic") or config.DEFAULT_ANTHROPIC_BASE_URL).rstrip("/")

    def _require_api_key(self) -> str:
        api_key = config.get_provider_api_key("anthropic")
        if not api_key and not config.MOCK_AI:
            raise OllamaCallError(
                "Clé API Anthropic manquante. Définissez LLM_API_KEY (ou ANTHROPIC_API_KEY) "
                "dans votre fichier .env ou dans votre environnement système."
            )
        return api_key or "mock-anthropic-key"

    def _headers(self, api_key: str) -> dict[str, str]:
        return {
            "x-api-key": api_key,
            "anthropic-version": _ANTHROPIC_VERSION,
            "Content-Type": "application/json",
            "User-Agent": _USER_AGENT,
        }

    def _format_http_error(self, exc: urllib.error.HTTPError, model: str) -> OllamaCallError:
        detail = _extract_http_error_detail(exc)
        if exc.code == 401:
            return OllamaCallError(
                "Clé API Anthropic invalide ou expirée (HTTP 401). Vérifiez LLM_API_KEY / ANTHROPIC_API_KEY."
            )
        if exc.code == 403:
            return OllamaCallError(
                f"Accès refusé par l'API Anthropic (HTTP 403) : {detail or 'droits insuffisants'}."
            )
        if exc.code == 404:
            return OllamaCallError(
                f"Le modèle Anthropic '{model}' est inconnu ou inaccessible (HTTP 404). "
                "Vérifiez LLM_MODEL / ANTHROPIC_MODEL."
            )
        if exc.code == 429:
            return OllamaCallError(
                f"Quota Anthropic dépassé ou limite de requêtes atteinte (HTTP 429) : {detail or 'réessayez plus tard'}."
            )
        if exc.code == 529:
            return OllamaCallError(
                f"Serveurs Anthropic temporairement surchargés (HTTP 529) : {detail or 'réessayez plus tard'}."
            )
        return OllamaCallError(
            f"Erreur HTTP {exc.code} de l'API Anthropic : {detail or exc.reason}"
        )

    def list_models(self, timeout: float = 3.0) -> list[str]:
        from git_commit_release_notes_generator.ollama_client import llm

        api_key = self._require_api_key()
        url = f"{self._get_base_url()}/v1/models"
        request = urllib.request.Request(url, headers=self._headers(api_key), method="GET")
        try:
            with llm._urlopen(request, timeout=timeout) as response:
                data = json.loads(response.read().decode("utf-8"))
        except urllib.error.HTTPError as e:
            raise self._format_http_error(e, self.get_model()) from e
        except (urllib.error.URLError, TimeoutError, OSError) as e:
            raise OllamaCallError(f"API Anthropic non joignable à {self._get_base_url()} : {e}") from e
        except (UnicodeDecodeError, json.JSONDecodeError) as e:
            raise OllamaCallError(f"Réponse illisible de {url} : {e}") from e

        raw_models = data.get("data") if isinstance(data, dict) else None
        if not isinstance(raw_models, list):
            raise OllamaCallError(f"Réponse inattendue de {url} : champ 'data' absent.")

        names = [
            m["id"].strip()
            for m in raw_models
            if isinstance(m, dict) and isinstance(m.get("id"), str) and m["id"].strip()
        ]
        return list(dict.fromkeys(names))

    def check_reachable(
        self,
        timeout: float = 3.0,
        fetch_models: bool = False,
        validate_model: bool = False,
    ) -> Any:
        from git_commit_release_notes_generator.ollama_client import llm

        model = self.get_model()
        start = time.perf_counter()
        try:
            models = self.list_models(timeout=timeout)
            latency_ms = int((time.perf_counter() - start) * 1000)
            installed_models = models if (fetch_models or validate_model) else []

            if validate_model and models and model not in models:
                return llm.PingResult(
                    reachable=False,
                    error=(
                        f"Le modèle Anthropic '{model}' n'est pas disponible sur ce compte. "
                        f"Modèles détectés : {', '.join(models[:10])}. "
                        "Vérifiez la variable LLM_MODEL / ANTHROPIC_MODEL."
                    ),
                    latency_ms=latency_ms,
                    installed_models=installed_models,
                    provider=self.name,
                )

            return llm.PingResult(
                reachable=True,
                latency_ms=latency_ms,
                installed_models=installed_models,
                provider=self.name,
            )
        except OllamaCallError as e:
            return llm.PingResult(
                reachable=False,
                error=str(e),
                latency_ms=0,
                installed_models=[],
                provider=self.name,
            )
        except Exception as e:
            return llm.PingResult(
                reachable=False,
                error=f"API Anthropic non joignable : {e}",
                latency_ms=0,
                installed_models=[],
                provider=self.name,
            )

    def _consume_response(
        self, response: Any, stream: bool, tracker: Any | None, fallback_model: str
    ) -> tuple[dict[str, Any], dict[str, Any] | str]:
        from git_commit_release_notes_generator.ollama_client import llm

        if not stream:
            payload = json.loads(response.read().decode("utf-8"))
            stop_reason = payload.get("stop_reason")
            if stop_reason not in ("tool_use", "end_turn", None):
                raise OllamaCallError(f"Génération Anthropic incomplète : stop_reason={stop_reason!r}")

            content_blocks = payload.get("content")
            if not isinstance(content_blocks, list) or not content_blocks:
                raise OllamaCallError(f"Réponse Anthropic sans contenu exploitable : {payload!r}")

            usage = payload.get("usage") or {}
            metrics_payload = {
                "model": payload.get("model") or fallback_model,
                "prompt_eval_count": usage.get("input_tokens", 0),
                "eval_count": usage.get("output_tokens", 0),
            }

            for block in content_blocks:
                if (
                    isinstance(block, dict)
                    and block.get("type") == "tool_use"
                    and isinstance(block.get("input"), dict)
                ):
                    return metrics_payload, block["input"]

            text_parts = [
                block.get("text", "")
                for block in content_blocks
                if isinstance(block, dict) and block.get("type") == "text"
            ]
            combined_text = "".join(text_parts).strip()
            if not combined_text:
                raise OllamaCallError(f"Réponse Anthropic sans bloc JSON ni texte : {payload!r}")
            return metrics_payload, combined_text

        json_parts: list[str] = []
        text_parts: list[str] = []
        stop_reason: str | None = None
        model_name = fallback_model
        input_tokens = 0
        output_tokens = 0

        for raw_line in llm._iter_response_lines(response):
            line = raw_line.decode("utf-8").strip() if isinstance(raw_line, (bytes, bytearray)) else str(raw_line).strip()
            if not line or not line.startswith("data:"):
                continue
            data_str = line[5:].strip()
            if not data_str or data_str == "[DONE]":
                continue
            event = json.loads(data_str)
            event_type = event.get("type")
            if event_type == "error":
                err = event.get("error") or {}
                detail = err.get("message") if isinstance(err, dict) else str(err)
                raise OllamaCallError(f"Erreur retournée par Anthropic : {detail}")
            if event_type == "message_start":
                msg = event.get("message") or {}
                if isinstance(msg.get("model"), str) and msg["model"]:
                    model_name = msg["model"]
                usage = msg.get("usage") or {}
                input_tokens = usage.get("input_tokens", input_tokens)
            elif event_type == "content_block_delta":
                delta = event.get("delta") or {}
                delta_type = delta.get("type")
                if delta_type == "thinking_delta":
                    piece = delta.get("thinking") or ""
                    if piece and tracker is not None:
                        tracker.record_stream_chunk(piece, "")
                elif delta_type == "input_json_delta":
                    piece = delta.get("partial_json") or ""
                    if piece:
                        json_parts.append(piece)
                        if tracker is not None:
                            tracker.record_stream_chunk("", piece)
                elif delta_type == "text_delta":
                    piece = delta.get("text") or ""
                    if piece:
                        text_parts.append(piece)
                        if tracker is not None:
                            tracker.record_stream_chunk("", piece)
            elif event_type == "message_delta":
                delta = event.get("delta") or {}
                if delta.get("stop_reason") is not None:
                    stop_reason = delta.get("stop_reason")
                usage = event.get("usage") or {}
                output_tokens = usage.get("output_tokens", output_tokens)

        if stop_reason not in ("tool_use", "end_turn", None):
            raise OllamaCallError(f"Génération Anthropic incomplète : stop_reason={stop_reason!r}")

        raw_content = "".join(json_parts) if json_parts else "".join(text_parts)
        if not raw_content:
            raise OllamaCallError("Réponse Anthropic en streaming sans contenu exploitable.")

        metrics_payload = {
            "model": model_name,
            "prompt_eval_count": input_tokens,
            "eval_count": output_tokens,
        }
        return metrics_payload, raw_content

    def call_chat_json(
        self,
        messages: list[dict[str, Any]],
        json_schema: dict[str, Any],
        tracker: Any | None = None,
    ) -> dict[str, Any]:
        from git_commit_release_notes_generator.ollama_client import llm

        api_key = self._require_api_key()
        model = self.get_model()
        use_stream = bool(tracker is not None and tracker.stream)
        if tracker is not None:
            tracker.begin_call(messages)

        system_prompt, anthropic_messages = _convert_messages_for_anthropic(messages)
        effort = config.get_reasoning_effort()
        max_tokens = _ANTHROPIC_MAX_TOKENS
        tool_choice: dict[str, Any] = {"type": "tool", "name": "structured_output"}
        thinking_cfg: dict[str, Any] | None = None

        if effort in _ANTHROPIC_THINKING_BUDGETS:
            budget, max_tokens = _ANTHROPIC_THINKING_BUDGETS[effort]
            thinking_cfg = {"type": "enabled", "budget_tokens": budget}
            # L'API Anthropic interdit tool_choice={"type":"tool"} lorsque
            # Extended Thinking est activé : on passe en mode auto et on
            # rappelle l'obligation d'appeler structured_output.
            tool_choice = {"type": "auto"}
            tool_reminder = (
                "Tu DOIS appeler l'outil `structured_output` pour renvoyer ta réponse finale."
            )
            system_prompt = f"{system_prompt}\n\n{tool_reminder}" if system_prompt else tool_reminder

        body: dict[str, Any] = {
            "model": model,
            "max_tokens": max_tokens,
            "messages": anthropic_messages,
            "stream": use_stream,
            "tools": [
                {
                    "name": "structured_output",
                    "description": "Renvoie la réponse structurée conforme au schéma JSON demandé.",
                    "input_schema": json_schema,
                }
            ],
            "tool_choice": tool_choice,
        }
        if thinking_cfg is not None:
            body["thinking"] = thinking_cfg
        if system_prompt:
            body["system"] = system_prompt

        url = f"{self._get_base_url()}/v1/messages"
        request = urllib.request.Request(
            url=url,
            data=json.dumps(body).encode("utf-8"),
            headers=self._headers(api_key),
            method="POST",
        )

        try:
            with llm._urlopen(request, timeout=llm.OLLAMA_TIMEOUT_S) as response:
                metrics_payload, content = self._consume_response(response, use_stream, tracker, model)
        except urllib.error.HTTPError as e:
            if tracker is not None:
                tracker.abort_active_call()
            raise self._format_http_error(e, model) from e
        except TimeoutError as e:
            if tracker is not None:
                tracker.abort_active_call()
            raise OllamaCallError(f"Délai d'attente dépassé lors de l'appel à Anthropic : {e}") from e
        except OSError as e:
            if tracker is not None:
                tracker.abort_active_call()
            raise OllamaCallError(f"Impossible de joindre l'API Anthropic à {self._get_base_url()} : {e}") from e
        except json.JSONDecodeError as e:
            if tracker is not None:
                tracker.abort_active_call()
            raise OllamaCallError(f"Réponse non-JSON depuis Anthropic : {e}") from e
        except OllamaCallError:
            if tracker is not None:
                tracker.abort_active_call()
            raise

        if tracker is not None:
            tracker.finish_call(metrics_payload)

        if isinstance(content, dict):
            return content

        try:
            parsed = json.loads(content)
        except json.JSONDecodeError as e:
            raise MalformedResponseError(
                content, f"Contenu Anthropic non-JSON malgré tool_choice : {content!r}"
            ) from e
        if not isinstance(parsed, dict):
            raise MalformedResponseError(
                content, f"Contenu Anthropic JSON inattendu (objet requis) : {content!r}"
            )
        return parsed


def get_provider(provider_name: str | None = None) -> LLMProvider:
    """Instancie l'adaptateur correspondant au fournisseur LLM demandé (ou détecté)."""
    name = (provider_name or config.get_active_provider()).strip().lower()
    spec = PROVIDER_SPECS.get(name)
    if spec is None:
        supported = ", ".join(config.SUPPORTED_LLM_PROVIDERS)
        raise OllamaCallError(
            f"Fournisseur LLM inconnu : '{name}'. Fournisseurs pris en charge : {supported}."
        )
    if spec.protocol == "ollama":
        return OllamaProvider()
    if spec.protocol == "anthropic":
        return AnthropicProvider()
    if name == "openai":
        return OpenAIProvider()
    return OpenAICompatibleProvider(name)

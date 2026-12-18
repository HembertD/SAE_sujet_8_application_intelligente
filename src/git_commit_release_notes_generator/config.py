"""Configuration du module C (client LLM multi-fournisseurs), lue depuis le fichier .env.

Prend en charge deux modes d'utilisation :
- **Par URL** (défaut) : serveur Ollama (`OLLAMA_BASE_URL`, `OLLAMA_MODEL`).
- **Par clé API** : il suffit de renseigner `LLM_API_KEY` pour détecter
  automatiquement le fournisseur parmi les plus courants (OpenAI, Anthropic,
  Google Gemini, Groq, OpenRouter, xAI, DeepSeek, Perplexity, Fireworks,
  Hugging Face), ou de préciser `LLM_PROVIDER` (ex. `mistral`) pour les clés
  sans préfixe standard.

Les variables historiques par fournisseur (`OPENAI_API_KEY`, `ANTHROPIC_API_KEY`,
etc.) restent entièrement prises en charge pour la rétrocompatibilité.
"""
from __future__ import annotations

import os
import re
from dataclasses import dataclass
from pathlib import Path

DEFAULT_OLLAMA_BASE_URL = "http://10.22.28.190:11434"
DEFAULT_OLLAMA_MODEL = "gemma4:26b"
DEFAULT_OLLAMA_TIMEOUT_S = 300.0
DEFAULT_OLLAMA_NUM_CTX = 32768
DEFAULT_APP_LANGUAGE = "fr"


@dataclass(frozen=True)
class ProviderSpec:
    """Métadonnées statiques d'un fournisseur LLM pris en charge."""

    name: str
    display_name: str
    default_base_url: str
    default_model: str
    protocol: str = "openai"  # "ollama", "openai", "anthropic"
    api_key_env: str = ""
    model_env: str = ""
    base_url_env: str = ""
    supports_strict_json_schema: bool = True
    chat_model_prefixes: tuple[str, ...] = ()


DEFAULT_LLM_PROVIDER = "ollama"
DEFAULT_OLLAMA_BASE_URL = "http://10.22.28.190:11434"
DEFAULT_OLLAMA_MODEL = "gemma4:26b"
DEFAULT_OPENAI_BASE_URL = "https://api.openai.com/v1"
DEFAULT_OPENAI_MODEL = "gpt-4o-mini"
DEFAULT_ANTHROPIC_BASE_URL = "https://api.anthropic.com"
DEFAULT_ANTHROPIC_MODEL = "claude-sonnet-4-20250514"

PROVIDER_SPECS: dict[str, ProviderSpec] = {
    "ollama": ProviderSpec(
        name="ollama",
        display_name="Ollama",
        default_base_url=DEFAULT_OLLAMA_BASE_URL,
        default_model=DEFAULT_OLLAMA_MODEL,
        protocol="ollama",
        model_env="OLLAMA_MODEL",
        base_url_env="OLLAMA_BASE_URL",
    ),
    "openai": ProviderSpec(
        name="openai",
        display_name="OpenAI (ChatGPT)",
        default_base_url=DEFAULT_OPENAI_BASE_URL,
        default_model=DEFAULT_OPENAI_MODEL,
        protocol="openai",
        api_key_env="OPENAI_API_KEY",
        model_env="OPENAI_MODEL",
        base_url_env="OPENAI_BASE_URL",
        supports_strict_json_schema=True,
        chat_model_prefixes=("gpt-", "o1", "o3", "o4", "chatgpt-"),
    ),
    "anthropic": ProviderSpec(
        name="anthropic",
        display_name="Anthropic (Claude)",
        default_base_url=DEFAULT_ANTHROPIC_BASE_URL,
        default_model=DEFAULT_ANTHROPIC_MODEL,
        protocol="anthropic",
        api_key_env="ANTHROPIC_API_KEY",
        model_env="ANTHROPIC_MODEL",
        base_url_env="ANTHROPIC_BASE_URL",
        supports_strict_json_schema=True,
    ),
    "gemini": ProviderSpec(
        name="gemini",
        display_name="Google Gemini",
        default_base_url="https://generativelanguage.googleapis.com/v1beta/openai",
        default_model="gemini-2.5-flash",
        protocol="openai",
        api_key_env="GEMINI_API_KEY",
        model_env="GEMINI_MODEL",
        base_url_env="GEMINI_BASE_URL",
        supports_strict_json_schema=True,
    ),
    "groq": ProviderSpec(
        name="groq",
        display_name="Groq",
        default_base_url="https://api.groq.com/openai/v1",
        default_model="llama-3.3-70b-versatile",
        protocol="openai",
        api_key_env="GROQ_API_KEY",
        model_env="GROQ_MODEL",
        base_url_env="GROQ_BASE_URL",
        supports_strict_json_schema=False,
    ),
    "openrouter": ProviderSpec(
        name="openrouter",
        display_name="OpenRouter",
        default_base_url="https://openrouter.ai/api/v1",
        default_model="openai/gpt-4o-mini",
        protocol="openai",
        api_key_env="OPENROUTER_API_KEY",
        model_env="OPENROUTER_MODEL",
        base_url_env="OPENROUTER_BASE_URL",
        supports_strict_json_schema=True,
    ),
    "xai": ProviderSpec(
        name="xai",
        display_name="xAI (Grok)",
        default_base_url="https://api.x.ai/v1",
        default_model="grok-2-latest",
        protocol="openai",
        api_key_env="XAI_API_KEY",
        model_env="XAI_MODEL",
        base_url_env="XAI_BASE_URL",
        supports_strict_json_schema=True,
    ),
    "deepseek": ProviderSpec(
        name="deepseek",
        display_name="DeepSeek",
        default_base_url="https://api.deepseek.com/v1",
        default_model="deepseek-chat",
        protocol="openai",
        api_key_env="DEEPSEEK_API_KEY",
        model_env="DEEPSEEK_MODEL",
        base_url_env="DEEPSEEK_BASE_URL",
        supports_strict_json_schema=False,
    ),
    "mistral": ProviderSpec(
        name="mistral",
        display_name="Mistral AI",
        default_base_url="https://api.mistral.ai/v1",
        default_model="mistral-small-latest",
        protocol="openai",
        api_key_env="MISTRAL_API_KEY",
        model_env="MISTRAL_MODEL",
        base_url_env="MISTRAL_BASE_URL",
        supports_strict_json_schema=True,
    ),
    "perplexity": ProviderSpec(
        name="perplexity",
        display_name="Perplexity",
        default_base_url="https://api.perplexity.ai",
        default_model="sonar",
        protocol="openai",
        api_key_env="PERPLEXITY_API_KEY",
        model_env="PERPLEXITY_MODEL",
        base_url_env="PERPLEXITY_BASE_URL",
        supports_strict_json_schema=True,
    ),
    "fireworks": ProviderSpec(
        name="fireworks",
        display_name="Fireworks AI",
        default_base_url="https://api.fireworks.ai/inference/v1",
        default_model="accounts/fireworks/models/llama-v3p3-70b-instruct",
        protocol="openai",
        api_key_env="FIREWORKS_API_KEY",
        model_env="FIREWORKS_MODEL",
        base_url_env="FIREWORKS_BASE_URL",
        supports_strict_json_schema=True,
    ),
    "huggingface": ProviderSpec(
        name="huggingface",
        display_name="Hugging Face",
        default_base_url="https://router.huggingface.co/v1",
        default_model="meta-llama/Llama-3.3-70B-Instruct",
        protocol="openai",
        api_key_env="HF_TOKEN",
        model_env="HF_MODEL",
        base_url_env="HF_BASE_URL",
        supports_strict_json_schema=False,
    ),
}

SUPPORTED_LLM_PROVIDERS: tuple[str, ...] = tuple(PROVIDER_SPECS.keys())

SUPPORTED_REASONING_EFFORTS: tuple[str, ...] = ("auto", "off", "low", "medium", "high", "max")
DEFAULT_REASONING_EFFORT = "auto"

_EFFORT_ALIASES: dict[str, str] = {
    "": "auto",
    "auto": "auto",
    "default": "auto",
    "off": "off",
    "none": "off",
    "false": "off",
    "0": "off",
    "non": "off",
    "low": "low",
    "min": "low",
    "minimal": "low",
    "faible": "low",
    "medium": "medium",
    "med": "medium",
    "moyen": "medium",
    "on": "medium",
    "true": "medium",
    "1": "medium",
    "high": "high",
    "eleve": "high",
    "élevé": "high",
    "max": "max",
    "ultra": "max",
    "xhigh": "max",
    "maximal": "max",
}


def normalize_reasoning_effort(val: str | None) -> str:
    """Normalise le niveau d'effort de raisonnement / thinking vers auto|off|low|medium|high|max."""
    cleaned = (val or "").strip().lower()
    return _EFFORT_ALIASES.get(cleaned, DEFAULT_REASONING_EFFORT)

_DEEPSEEK_KEY_RE = re.compile(r"^sk-[0-9a-fA-F]{32}$")


def detect_provider_from_api_key(api_key: str | None) -> str:
    """Détecte automatiquement le fournisseur LLM à partir du préfixe de la clé API.

    Retourne l'identifiant du fournisseur (`anthropic`, `openrouter`, `gemini`,
    `groq`, `xai`, `perplexity`, `fireworks`, `huggingface`, `deepseek`,
    `openai`) ou une chaîne vide `""` si le format n'est pas identifiable par
    préfixe (ex: Mistral AI, clé de proxy tiers).
    """
    key = (api_key or "").strip()
    if not key:
        return ""
    if key.startswith("sk-ant-"):
        return "anthropic"
    if key.startswith("sk-or-"):
        return "openrouter"
    if key.startswith(("AIza", "AQ.")):
        return "gemini"
    if key.startswith("gsk_"):
        return "groq"
    if key.startswith("xai-"):
        return "xai"
    if key.startswith("pplx-"):
        return "perplexity"
    if key.startswith("fw_"):
        return "fireworks"
    if key.startswith("hf_"):
        return "huggingface"
    if key.startswith(("sk-proj-", "sk-svcacct-", "sk-admin-")):
        return "openai"
    if _DEEPSEEK_KEY_RE.match(key):
        return "deepseek"
    if key.startswith("sk-"):
        return "openai"
    return ""


def parse_bool(val: str | bool | None) -> bool:
    """Convertit une chaîne ou booléen en bool (ex: 'true', 'TRUE', '1', 'yes', 'oui')."""
    if isinstance(val, bool):
        return val
    if not val:
        return False
    return str(val).strip().lower() in ("true", "1", "yes", "oui")


def mask_api_key(key: str | None) -> str:
    """Masque une clé API pour tout affichage utilisateur (jamais en clair)."""
    cleaned = (key or "").strip()
    if not cleaned:
        return "(non configurée)"
    if len(cleaned) <= 8:
        return "••••"
    return f"{cleaned[:4]}••••{cleaned[-4:]}"


def _parse_float(val: str | float | int | None, default: float) -> float:
    """Convertit une valeur en float avec repli sûr sur `default` si invalide."""
    try:
        return float(val)  # type: ignore[arg-type]
    except (TypeError, ValueError):
        return default


def _parse_int(val: str | int | None, default: int) -> int:
    """Convertit une valeur en int avec repli sûr sur `default` si invalide."""
    try:
        return int(val)  # type: ignore[arg-type]
    except (TypeError, ValueError):
        return default


_ENV_OVERRIDE_KEYS: tuple[str, ...] = (
    "LLM_PROVIDER",
    "LLM_API_KEY",
    "LLM_MODEL",
    "LLM_BASE_URL",
    "LLM_REASONING_EFFORT",
    "OLLAMA_BASE_URL",
    "OLLAMA_MODEL",
    "OLLAMA_TIMEOUT_S",
    "OLLAMA_NUM_CTX",
    "OPENAI_API_KEY",
    "OPENAI_BASE_URL",
    "OPENAI_MODEL",
    "ANTHROPIC_API_KEY",
    "ANTHROPIC_BASE_URL",
    "ANTHROPIC_MODEL",
    "GEMINI_API_KEY",
    "GEMINI_BASE_URL",
    "GEMINI_MODEL",
    "GROQ_API_KEY",
    "GROQ_BASE_URL",
    "GROQ_MODEL",
    "OPENROUTER_API_KEY",
    "OPENROUTER_BASE_URL",
    "OPENROUTER_MODEL",
    "XAI_API_KEY",
    "XAI_BASE_URL",
    "XAI_MODEL",
    "DEEPSEEK_API_KEY",
    "DEEPSEEK_BASE_URL",
    "DEEPSEEK_MODEL",
    "MISTRAL_API_KEY",
    "MISTRAL_BASE_URL",
    "MISTRAL_MODEL",
    "PERPLEXITY_API_KEY",
    "PERPLEXITY_BASE_URL",
    "PERPLEXITY_MODEL",
    "FIREWORKS_API_KEY",
    "FIREWORKS_BASE_URL",
    "FIREWORKS_MODEL",
    "HF_TOKEN",
    "HF_BASE_URL",
    "HF_MODEL",
    "USE_DOCKER_LLM",
    "APP_LANGUAGE",
    "MOCK_INTERFACE",
    "MOCK_AI",
)


def load_env() -> dict[str, str]:
    """Charge les paramètres de configuration depuis le fichier .env de l'application."""
    base_dir = Path(__file__).resolve().parent  # src/git_commit_release_notes_generator
    app_root = base_dir.parent.parent  # racine du dépôt de l'application
    repo_env_resolved = (app_root / ".env").resolve()
    ignore_repo_env = parse_bool(os.environ.get("GITELLIGENCE_IGNORE_REPO_ENV"))

    # 1. Si un chemin racine applicatif est explicitement fourni (CLI --app-dir,
    #    tests isolés), on consulte UNIQUEMENT son .env : jamais de repli
    #    silencieux sur le .env de la racine du dépôt si ce fichier n'existe pas.
    custom_root = os.environ.get("GITELLIGENCE_APP_ROOT") or os.environ.get("SMART_COMMIT_APP_ROOT")
    if custom_root:
        candidates = [Path(custom_root) / ".env"]
    else:
        # 2. Emplacement standard : strictement à la racine du dépôt du projet
        candidates = [app_root / ".env"]

    env_data: dict[str, str] = {}
    seen = set()
    for candidate in candidates:
        cand_resolved = candidate.resolve()
        if cand_resolved in seen:
            continue
        seen.add(cand_resolved)
        if ignore_repo_env and cand_resolved == repo_env_resolved:
            continue

        if cand_resolved.is_file():
            try:
                with open(cand_resolved, "r", encoding="utf-8") as f:
                    for line in f:
                        line = line.strip()
                        if not line or line.startswith("#") or "=" not in line:
                            continue
                        k, v = line.split("=", 1)
                        k = k.strip()
                        v = v.strip().strip("'\"")
                        if k:
                            env_data[k] = v
                break
            except Exception:
                pass

    # Surcharge optionnelle par l'environnement système direct (si défini explicitement)
    for k in _ENV_OVERRIDE_KEYS:
        if k in os.environ and os.environ[k]:
            env_data[k] = os.environ[k]

    return env_data


ENV = load_env()

if "LLM_API_KEY" not in ENV:
    ENV["LLM_API_KEY"] = ""
if "LLM_MODEL" not in ENV:
    ENV["LLM_MODEL"] = ""
if "LLM_BASE_URL" not in ENV:
    ENV["LLM_BASE_URL"] = ""
ENV["LLM_REASONING_EFFORT"] = normalize_reasoning_effort(ENV.get("LLM_REASONING_EFFORT"))

raw_provider = ENV.get("LLM_PROVIDER", "").strip().lower()
if not raw_provider or raw_provider == "auto":
    detected = detect_provider_from_api_key(ENV["LLM_API_KEY"])
    ENV["LLM_PROVIDER"] = detected or DEFAULT_LLM_PROVIDER
else:
    ENV["LLM_PROVIDER"] = raw_provider

if "OLLAMA_BASE_URL" not in ENV:
    ENV["OLLAMA_BASE_URL"] = DEFAULT_OLLAMA_BASE_URL
if "OLLAMA_MODEL" not in ENV:
    ENV["OLLAMA_MODEL"] = DEFAULT_OLLAMA_MODEL
if "USE_DOCKER_LLM" not in ENV:
    ENV["USE_DOCKER_LLM"] = "false"
# En mode Docker, le serveur Ollama est exposé localement par le conteneur.
# Cette bascule est aussi appliquée ici pour que le backend Python fonctionne
# correctement lorsqu'il est lancé seul (tests, scripts, exécution directe).
USE_DOCKER_LLM = parse_bool(ENV["USE_DOCKER_LLM"])
if USE_DOCKER_LLM:
    ENV["OLLAMA_BASE_URL"] = "http://localhost:11435"
if "OLLAMA_TIMEOUT_S" not in ENV:
    ENV["OLLAMA_TIMEOUT_S"] = "300"
if "OLLAMA_NUM_CTX" not in ENV:
    # Ollama utilise par défaut une fenêtre de contexte réduite (souvent 2048-4096
    # tokens selon le Modelfile) même si le modèle en supporte 262K. Sans ce
    # paramètre explicite, un diff un peu volumineux peut dépasser la limite
    # silencieusement (le contexte le plus ancien est tronqué par le serveur).
    ENV["OLLAMA_NUM_CTX"] = "32768"
if "OPENAI_API_KEY" not in ENV:
    ENV["OPENAI_API_KEY"] = ""
if not ENV.get("OPENAI_BASE_URL", "").strip():
    ENV["OPENAI_BASE_URL"] = DEFAULT_OPENAI_BASE_URL
if not ENV.get("OPENAI_MODEL", "").strip():
    ENV["OPENAI_MODEL"] = DEFAULT_OPENAI_MODEL
if "ANTHROPIC_API_KEY" not in ENV:
    ENV["ANTHROPIC_API_KEY"] = ""
if not ENV.get("ANTHROPIC_BASE_URL", "").strip():
    ENV["ANTHROPIC_BASE_URL"] = DEFAULT_ANTHROPIC_BASE_URL
if not ENV.get("ANTHROPIC_MODEL", "").strip():
    ENV["ANTHROPIC_MODEL"] = DEFAULT_ANTHROPIC_MODEL
if "APP_LANGUAGE" not in ENV:
    ENV["APP_LANGUAGE"] = "fr"
if "MOCK_AI" not in ENV:
    ENV["MOCK_AI"] = "false"

LLM_PROVIDER = ENV["LLM_PROVIDER"]
LLM_API_KEY = ENV["LLM_API_KEY"]
LLM_MODEL = ENV["LLM_MODEL"]
LLM_BASE_URL = ENV["LLM_BASE_URL"]
LLM_REASONING_EFFORT = ENV["LLM_REASONING_EFFORT"]
OLLAMA_BASE_URL = ENV["OLLAMA_BASE_URL"]
OLLAMA_MODEL = ENV["OLLAMA_MODEL"]
OLLAMA_TIMEOUT_S = _parse_float(ENV["OLLAMA_TIMEOUT_S"], DEFAULT_OLLAMA_TIMEOUT_S)
OLLAMA_NUM_CTX = _parse_int(ENV["OLLAMA_NUM_CTX"], DEFAULT_OLLAMA_NUM_CTX)
OPENAI_API_KEY = ENV["OPENAI_API_KEY"]
OPENAI_BASE_URL = ENV["OPENAI_BASE_URL"]
OPENAI_MODEL = ENV["OPENAI_MODEL"]
ANTHROPIC_API_KEY = ENV["ANTHROPIC_API_KEY"]
ANTHROPIC_BASE_URL = ENV["ANTHROPIC_BASE_URL"]
ANTHROPIC_MODEL = ENV["ANTHROPIC_MODEL"]
APP_LANGUAGE = ENV["APP_LANGUAGE"]
MOCK_AI = parse_bool(ENV.get("MOCK_AI", "false"))


def get_reasoning_effort() -> str:
    """Retourne le niveau d'effort / thinking normalisé (`auto`, `off`, `low`, `medium`, `high`, `max`)."""
    return normalize_reasoning_effort(LLM_REASONING_EFFORT)


def get_active_provider() -> str:
    """Retourne le nom normalisé du fournisseur LLM actif (détecté via LLM_API_KEY ou ollama par défaut)."""
    provider = (LLM_PROVIDER or "").strip().lower()
    if not provider or provider == "auto":
        detected = detect_provider_from_api_key(LLM_API_KEY)
        return detected or DEFAULT_LLM_PROVIDER
    return provider


def get_provider_api_key(provider: str | None = None) -> str:
    """Retourne la clé API configurée pour un fournisseur (LLM_API_KEY ou variable dédiée)."""
    target = (provider or get_active_provider()).strip().lower()
    if target == "openai" and (OPENAI_API_KEY or "").strip():
        return OPENAI_API_KEY.strip()
    if target == "anthropic" and (ANTHROPIC_API_KEY or "").strip():
        return ANTHROPIC_API_KEY.strip()
    spec = PROVIDER_SPECS.get(target)
    if spec and spec.api_key_env:
        dedicated = (ENV.get(spec.api_key_env) or os.environ.get(spec.api_key_env) or "").strip()
        if dedicated:
            return dedicated
    return (LLM_API_KEY or "").strip()


def get_provider_base_url(provider: str | None = None) -> str:
    """Retourne l'URL de base effective d'un fournisseur."""
    target = (provider or get_active_provider()).strip().lower()
    if target == "ollama":
        return OLLAMA_BASE_URL
    if (LLM_BASE_URL or "").strip():
        return LLM_BASE_URL.strip()
    if target == "openai" and (OPENAI_BASE_URL or "").strip():
        return OPENAI_BASE_URL.strip()
    if target == "anthropic" and (ANTHROPIC_BASE_URL or "").strip():
        return ANTHROPIC_BASE_URL.strip()
    spec = PROVIDER_SPECS.get(target)
    if spec:
        if spec.base_url_env:
            dedicated = (ENV.get(spec.base_url_env) or os.environ.get(spec.base_url_env) or "").strip()
            if dedicated:
                return dedicated
        return spec.default_base_url
    return ""


def get_active_model(provider: str | None = None) -> str:
    """Retourne le nom du modèle configuré pour le fournisseur demandé (ou actif)."""
    target = (provider or get_active_provider()).strip().lower()
    if target == "ollama":
        return OLLAMA_MODEL
    if (LLM_MODEL or "").strip():
        return LLM_MODEL.strip()
    if target == "openai":
        return OPENAI_MODEL
    if target == "anthropic":
        return ANTHROPIC_MODEL
    spec = PROVIDER_SPECS.get(target)
    if spec:
        if spec.model_env:
            dedicated = (ENV.get(spec.model_env) or os.environ.get(spec.model_env) or "").strip()
            if dedicated:
                return dedicated
        return spec.default_model
    return OLLAMA_MODEL

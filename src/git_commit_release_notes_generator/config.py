"""Configuration du module C (client Ollama), lue directement depuis le fichier .env."""
import os
from pathlib import Path

DEFAULT_OLLAMA_BASE_URL = "http://10.22.28.190:11434"
DEFAULT_OLLAMA_MODEL = "gemma4:26b"
DEFAULT_OLLAMA_TIMEOUT_S = 300.0
DEFAULT_OLLAMA_NUM_CTX = 32768
DEFAULT_APP_LANGUAGE = "fr"


def parse_bool(val: str | bool | None) -> bool:
    """Convertit une chaîne ou booléen en bool (ex: 'true', 'TRUE', '1', 'yes', 'oui')."""
    if isinstance(val, bool):
        return val
    if not val:
        return False
    return str(val).strip().lower() in ("true", "1", "yes", "oui")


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
    for k in (
        "OLLAMA_BASE_URL",
        "OLLAMA_MODEL",
        "OLLAMA_TIMEOUT_S",
        "OLLAMA_NUM_CTX",
        "USE_DOCKER_LLM",
        "APP_LANGUAGE",
        "MOCK_INTERFACE",
        "MOCK_AI",
    ):
        if k in os.environ and os.environ[k]:
            env_data[k] = os.environ[k]

    return env_data


ENV = load_env()

if "OLLAMA_BASE_URL" not in ENV:
    ENV["OLLAMA_BASE_URL"] = "http://10.22.28.190:11434"
if "OLLAMA_MODEL" not in ENV:
    ENV["OLLAMA_MODEL"] = "gemma4:26b"
if "USE_DOCKER_LLM" not in ENV:
    ENV["USE_DOCKER_LLM"] = "false"
# En mode Docker, le serveur Ollama est exposé localement par le conteneur.
# Cette bascule est aussi appliquée ici pour que le backend Python fonctionne
# correctement lorsqu'il est lancé seul (tests, scripts, exécution directe).
USE_DOCKER_LLM = parse_bool(ENV["USE_DOCKER_LLM"])
if USE_DOCKER_LLM:
    ENV["OLLAMA_BASE_URL"] = "http://localhost:11434"
if "OLLAMA_TIMEOUT_S" not in ENV:
    ENV["OLLAMA_TIMEOUT_S"] = "300"
if "OLLAMA_NUM_CTX" not in ENV:
    # Ollama utilise par défaut une fenêtre de contexte réduite (souvent 2048-4096
    # tokens selon le Modelfile) même si le modèle en supporte 262K. Sans ce
    # paramètre explicite, un diff un peu volumineux peut dépasser la limite
    # silencieusement (le contexte le plus ancien est tronqué par le serveur).
    ENV["OLLAMA_NUM_CTX"] = "32768"
if "APP_LANGUAGE" not in ENV:
    ENV["APP_LANGUAGE"] = "fr"
if "MOCK_AI" not in ENV:
    ENV["MOCK_AI"] = "false"

OLLAMA_BASE_URL = ENV["OLLAMA_BASE_URL"]
OLLAMA_MODEL = ENV["OLLAMA_MODEL"]
OLLAMA_TIMEOUT_S = _parse_float(ENV["OLLAMA_TIMEOUT_S"], DEFAULT_OLLAMA_TIMEOUT_S)
OLLAMA_NUM_CTX = _parse_int(ENV["OLLAMA_NUM_CTX"], DEFAULT_OLLAMA_NUM_CTX)
APP_LANGUAGE = ENV["APP_LANGUAGE"]
MOCK_AI = parse_bool(ENV.get("MOCK_AI", "false"))




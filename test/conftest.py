"""Configuration pytest globale pour l'isolation des tests."""
import pytest

from git_commit_release_notes_generator import config
from git_commit_release_notes_generator.ollama_client import llm


_SLOW_PING_TIMEOUT_S = 3.0


@pytest.hookimpl(trylast=True)
def pytest_collection_modifyitems(items: list[pytest.Item]) -> None:
    """Saute les tests `slow` si le serveur Ollama ne répond pas, ou si le
    modèle configuré (`OLLAMA_MODEL`) n'y est pas installé.

    Hors du réseau de l'IUT, chaque test `slow` attendait ~21 s que la
    connexion abandonne, puis échouait : plusieurs minutes perdues pour rien.
    Un modèle absent les faisait tous échouer en 404. Un seul ping court
    suffit à le savoir. `trylast` : on s'exécute après le filtre
    `-m "not slow"` de pytest.ini, donc aucun ping dans un run normal.
    """
    slow_items = [item for item in items if item.get_closest_marker("slow")]
    if not slow_items:
        return

    # Les tests slow visent le vrai serveur (MOCK_AI est forcé à False par la
    # fixture ci-dessous) : le ping ne doit pas être court-circuité par le mock.
    mock_ai = config.MOCK_AI
    config.MOCK_AI = False
    try:
        ping = llm.check_ollama_reachable(timeout=_SLOW_PING_TIMEOUT_S, validate_model=True)
    finally:
        config.MOCK_AI = mock_ai
    if ping.reachable:
        return

    skip = pytest.mark.skip(
        reason=f"serveur Ollama inutilisable ({llm.OLLAMA_BASE_URL}), tests réseau ignorés : {ping.error}"
    )
    for item in slow_items:
        item.add_marker(skip)


@pytest.fixture(autouse=True)
def _isolate_test_environment(request, monkeypatch):
    """Garantit que les tests non-`slow` s'exécutent avec une configuration
    par défaut neutre (Ollama par défaut, MOCK_AI=False et aucune clé API cloud active),
    totalement indépendante du fichier `.env` local du développeur ou des variables
    d'environnement du shell.

    Les tests marqués `@pytest.mark.slow` conservent la configuration réelle du
    serveur Ollama (seul `MOCK_AI` est forcé à False).
    """
    monkeypatch.setattr(config, "MOCK_AI", False)
    monkeypatch.setattr(config, "LLM_PROVIDER", config.DEFAULT_LLM_PROVIDER)
    monkeypatch.setattr(config, "LLM_API_KEY", "")
    monkeypatch.setattr(config, "LLM_MODEL", "")
    monkeypatch.setattr(config, "LLM_BASE_URL", "")
    monkeypatch.setattr(config, "LLM_REASONING_EFFORT", config.DEFAULT_REASONING_EFFORT)
    monkeypatch.setattr(config, "OPENAI_API_KEY", "")
    monkeypatch.setattr(config, "ANTHROPIC_API_KEY", "")
    monkeypatch.delenv("MOCK_AI_TRACE_FILE", raising=False)
    monkeypatch.delenv("MOCK_AI_SCENARIO", raising=False)
    monkeypatch.delenv("MOCK_AI_CONTEXTUAL_RESPONSES", raising=False)

    if request.node.get_closest_marker("slow") is not None:
        return

    monkeypatch.setattr(config, "OLLAMA_BASE_URL", config.DEFAULT_OLLAMA_BASE_URL)
    monkeypatch.setattr(config, "OLLAMA_MODEL", config.DEFAULT_OLLAMA_MODEL)
    monkeypatch.setattr(config, "OLLAMA_TIMEOUT_S", config.DEFAULT_OLLAMA_TIMEOUT_S)
    monkeypatch.setattr(config, "OLLAMA_NUM_CTX", config.DEFAULT_OLLAMA_NUM_CTX)
    monkeypatch.setattr(config, "USE_DOCKER_LLM", False)
    monkeypatch.setattr(config, "APP_LANGUAGE", config.DEFAULT_APP_LANGUAGE)

    # `llm.py` importe ces constantes par valeur à l'import : il faut les
    # synchroniser aussi pour que aucun test unitaire ne voie le `.env` local.
    monkeypatch.setattr(llm, "OLLAMA_BASE_URL", config.DEFAULT_OLLAMA_BASE_URL)
    monkeypatch.setattr(llm, "OLLAMA_MODEL", config.DEFAULT_OLLAMA_MODEL)
    monkeypatch.setattr(llm, "OLLAMA_TIMEOUT_S", config.DEFAULT_OLLAMA_TIMEOUT_S)
    monkeypatch.setattr(llm, "OLLAMA_NUM_CTX", config.DEFAULT_OLLAMA_NUM_CTX)

    for var in (
        "OLLAMA_BASE_URL",
        "OLLAMA_MODEL",
        "OLLAMA_TIMEOUT_S",
        "OLLAMA_NUM_CTX",
        "USE_DOCKER_LLM",
        "APP_LANGUAGE",
        "MOCK_INTERFACE",
        "MOCKAGE_INTERFACE",
        "MOCK_AI",
        "GITELLIGENCE_APP_ROOT",
        "SMART_COMMIT_APP_ROOT",
    ):
        monkeypatch.delenv(var, raising=False)

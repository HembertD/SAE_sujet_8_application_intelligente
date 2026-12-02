"""Configuration pytest globale pour l'isolation des tests."""
import pytest

from git_commit_release_notes_generator import config
from git_commit_release_notes_generator.ollama_client import llm
from git_commit_release_notes_generator.service import core


_SLOW_PING_TIMEOUT_S = 3.0


@pytest.hookimpl(trylast=True)
def pytest_collection_modifyitems(items):
    """Saute les tests `slow` si le serveur Ollama ne répond pas.

    Hors du réseau de l'IUT, chaque test `slow` attendait ~21 s que la
    connexion abandonne, puis échouait : plusieurs minutes perdues pour rien.
    Un seul ping court suffit à le savoir. `trylast` : on s'exécute après le
    filtre `-m "not slow"` de pytest.ini, donc aucun ping dans un run normal.
    """
    slow_items = [item for item in items if item.get_closest_marker("slow")]
    if not slow_items:
        return

    # Les tests slow visent le vrai serveur (MOCK_AI est forcé à False par la
    # fixture ci-dessous) : le ping ne doit pas être court-circuité par le mock.
    mock_ai = config.MOCK_AI
    config.MOCK_AI = False
    try:
        ping = llm.check_ollama_reachable(timeout=_SLOW_PING_TIMEOUT_S)
    finally:
        config.MOCK_AI = mock_ai
    if ping.reachable:
        return

    skip = pytest.mark.skip(
        reason=f"serveur Ollama injoignable ({llm.OLLAMA_BASE_URL}), tests réseau ignorés : {ping.error}"
    )
    for item in slow_items:
        item.add_marker(skip)


@pytest.fixture(autouse=True)
def _isolate_test_environment(monkeypatch):
    """Garantit que les tests unitaires existants s'exécutent avec un environnement
    neutre (MOCK_AI=False), quel que soit le contenu du fichier .env local."""
    monkeypatch.setattr(config, "MOCK_AI", False)

"""Tests du hook de conftest.py qui saute les tests `slow` quand Ollama est inutilisable.

Aucun appel réseau : `llm.check_ollama_reachable` est remplacé par un faux ping.
"""
import importlib.util
from pathlib import Path

from git_commit_release_notes_generator import config
from git_commit_release_notes_generator.ollama_client.llm import PingResult

# test/ n'est pas sur sys.path (pytest.ini : pythonpath = src) : on charge
# conftest.py depuis son chemin. Ses références à config/llm restent les
# modules partagés, donc les monkeypatch ci-dessous s'appliquent bien.
_spec = importlib.util.spec_from_file_location("conftest_sous_test", Path(__file__).with_name("conftest.py"))
conftest = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(conftest)


class _FakeItem:
    """Élément de test minimal : seul le marqueur `slow` et l'ajout de marqueurs comptent."""

    def __init__(self, slow: bool) -> None:
        self._slow = slow
        self.markers = []

    def get_closest_marker(self, name):
        return object() if name == "slow" and self._slow else None

    def add_marker(self, marker) -> None:
        self.markers.append(marker)


def _skip_reasons(item: _FakeItem) -> list[str]:
    return [m.kwargs["reason"] for m in item.markers if m.name == "skip"]


def _fake_ping(result: PingResult, calls: list):
    def ping(**kwargs):
        calls.append({**kwargs, "mock_ai_pendant_le_ping": config.MOCK_AI})
        return result
    return ping


def test_slow_tests_skipped_when_server_unreachable(monkeypatch):
    calls = []
    monkeypatch.setattr(conftest.llm, "check_ollama_reachable",
                        _fake_ping(PingResult(reachable=False, error="connexion refusée"), calls))
    slow, fast = _FakeItem(slow=True), _FakeItem(slow=False)

    conftest.pytest_collection_modifyitems([slow, fast])

    assert len(calls) == 1
    assert "connexion refusée" in _skip_reasons(slow)[0]
    assert fast.markers == []


def test_slow_tests_skipped_when_model_missing(monkeypatch):
    calls = []
    missing = PingResult(reachable=False, error="Le modèle 'gemma4:26b' n'est pas installé sur le serveur Ollama")
    monkeypatch.setattr(conftest.llm, "check_ollama_reachable", _fake_ping(missing, calls))
    slow = _FakeItem(slow=True)

    conftest.pytest_collection_modifyitems([slow])

    assert calls[0]["validate_model"] is True
    assert "n'est pas installé" in _skip_reasons(slow)[0]


def test_slow_tests_run_when_server_usable(monkeypatch):
    calls = []
    monkeypatch.setattr(conftest.llm, "check_ollama_reachable", _fake_ping(PingResult(reachable=True), calls))
    slow = _FakeItem(slow=True)

    conftest.pytest_collection_modifyitems([slow])

    assert len(calls) == 1
    assert slow.markers == []


def test_no_ping_without_slow_tests(monkeypatch):
    calls = []
    monkeypatch.setattr(conftest.llm, "check_ollama_reachable", _fake_ping(PingResult(reachable=False), calls))

    conftest.pytest_collection_modifyitems([_FakeItem(slow=False), _FakeItem(slow=False)])

    assert calls == []


def test_ping_ignores_mock_ai_and_restores_it(monkeypatch):
    """Les tests slow visent le vrai serveur : le mode simulé ne doit pas fausser le ping."""
    calls = []
    monkeypatch.setattr(conftest.llm, "check_ollama_reachable", _fake_ping(PingResult(reachable=True), calls))
    monkeypatch.setattr(config, "MOCK_AI", True)

    conftest.pytest_collection_modifyitems([_FakeItem(slow=True)])

    assert calls[0]["mock_ai_pendant_le_ping"] is False
    assert config.MOCK_AI is True


def test_isolate_fixture_resets_config_and_llm_for_non_slow_tests(monkeypatch):
    """Un test non-slow ne doit jamais hériter des valeurs d'un .env local."""
    assert config.OLLAMA_BASE_URL == config.DEFAULT_OLLAMA_BASE_URL
    assert config.OLLAMA_MODEL == config.DEFAULT_OLLAMA_MODEL
    assert config.OLLAMA_TIMEOUT_S == config.DEFAULT_OLLAMA_TIMEOUT_S
    assert config.OLLAMA_NUM_CTX == config.DEFAULT_OLLAMA_NUM_CTX
    assert config.USE_DOCKER_LLM is False
    assert config.MOCK_AI is False
    assert conftest.llm.OLLAMA_BASE_URL == config.DEFAULT_OLLAMA_BASE_URL
    assert conftest.llm.OLLAMA_MODEL == config.DEFAULT_OLLAMA_MODEL

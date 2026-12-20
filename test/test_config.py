"""Tests de la configuration Python, notamment la bascule Docker / IUT.

Le module `config` lit le fichier `.env` au moment de l'import. Ces tests
rechargent le module avec un `.env` temporaire pour vérifier que
`USE_DOCKER_LLM` ne casse pas la configuration de référence du serveur IUT.
"""
import importlib
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).parent.parent / "src"))

from git_commit_release_notes_generator import config


def _reload_with_env(monkeypatch, tmp_path: Path, env_content: str):
    """Recharge `config` avec un `.env` isolé et sans variables système."""
    (tmp_path / ".env").write_text(env_content, encoding="utf-8")
    monkeypatch.setenv("GITELLIGENCE_APP_ROOT", str(tmp_path))
    for key in (
        "LLM_PROVIDER",
        "LLM_API_KEY",
        "LLM_MODEL",
        "LLM_BASE_URL",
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
        "USE_DOCKER_LLM",
        "APP_LANGUAGE",
        "MOCK_AI",
    ):
        monkeypatch.delenv(key, raising=False)
    return importlib.reload(config)


def _restore_config(monkeypatch):
    monkeypatch.delenv("GITELLIGENCE_APP_ROOT", raising=False)
    importlib.reload(config)


def test_use_docker_llm_forces_localhost(monkeypatch, tmp_path):
    try:
        cfg = _reload_with_env(
            monkeypatch,
            tmp_path,
            "OLLAMA_BASE_URL=http://10.22.28.190:11434\n"
            "OLLAMA_MODEL=gemma4:26b\n"
            "USE_DOCKER_LLM=true\n",
        )
        assert cfg.OLLAMA_BASE_URL == "http://localhost:11435"
        assert cfg.OLLAMA_MODEL == "gemma4:26b"
        assert cfg.USE_DOCKER_LLM is True
    finally:
        _restore_config(monkeypatch)


def test_iut_url_is_preserved_when_docker_is_disabled(monkeypatch, tmp_path):
    try:
        cfg = _reload_with_env(
            monkeypatch,
            tmp_path,
            "OLLAMA_BASE_URL=http://10.22.28.190:11434\n"
            "OLLAMA_MODEL=gemma4:26b\n"
            "USE_DOCKER_LLM=false\n",
        )
        assert cfg.OLLAMA_BASE_URL == "http://10.22.28.190:11434"
        assert cfg.OLLAMA_MODEL == "gemma4:26b"
        assert cfg.USE_DOCKER_LLM is False
    finally:
        _restore_config(monkeypatch)


def test_default_model_remains_iut_reference(monkeypatch, tmp_path):
    try:
        cfg = _reload_with_env(monkeypatch, tmp_path, "USE_DOCKER_LLM=false\n")
        assert cfg.OLLAMA_MODEL == "gemma4:26b"
        assert cfg.OLLAMA_BASE_URL == "http://10.22.28.190:11434"
    finally:
        _restore_config(monkeypatch)


def test_load_env_ignores_comments_empty_keys_and_handles_open_error(monkeypatch, tmp_path):
    try:
        cfg = _reload_with_env(
            monkeypatch,
            tmp_path,
            "# commentaire\n\ninvalide_sans_egal\n=valeur_sans_cle\n"
            "OLLAMA_TIMEOUT_S=45\nOLLAMA_NUM_CTX=16384\nAPP_LANGUAGE=en\nMOCK_AI=true\n",
        )
        assert cfg.OLLAMA_TIMEOUT_S == 45.0
        assert cfg.OLLAMA_NUM_CTX == 16384
        assert cfg.APP_LANGUAGE == "en"
        assert cfg.MOCK_AI is True

        # Déduplication quand GITELLIGENCE_APP_ROOT pointe sur la racine du dépôt
        root_dir = Path(__file__).resolve().parent.parent
        monkeypatch.setenv("GITELLIGENCE_APP_ROOT", str(root_dir))
        monkeypatch.setenv("OLLAMA_MODEL", "custom:7b")
        with monkeypatch.context() as mp:
            mp.setattr(Path, "is_file", lambda _self: False)
            env_data = cfg.load_env()
        assert env_data["OLLAMA_MODEL"] == "custom:7b"

        # Erreur de lecture ignorée proprement
        monkeypatch.setenv("GITELLIGENCE_APP_ROOT", str(tmp_path))

        def _fail_open(*_a, **_k):
            raise OSError("permission denied")

        monkeypatch.setattr("builtins.open", _fail_open)
        assert isinstance(cfg.load_env(), dict)
    finally:
        monkeypatch.delenv("OLLAMA_MODEL", raising=False)
        _restore_config(monkeypatch)


def test_multi_provider_config_defaults_and_overrides(monkeypatch, tmp_path):
    try:
        cfg = _reload_with_env(
            monkeypatch,
            tmp_path,
            "LLM_PROVIDER=OpenAI\n"
            "OPENAI_API_KEY=sk-test-1234567890\n"
            "OPENAI_MODEL=gpt-4o\n"
            "ANTHROPIC_API_KEY=sk-ant-9876543210\n"
            "ANTHROPIC_MODEL=claude-3-5-haiku-20241022\n",
        )
        assert cfg.LLM_PROVIDER == "openai"
        assert cfg.get_active_provider() == "openai"
        assert cfg.get_active_model() == "gpt-4o"
        assert cfg.get_active_model("anthropic") == "claude-3-5-haiku-20241022"
        assert cfg.get_active_model("ollama") == "gemma4:26b"
        assert cfg.OPENAI_BASE_URL == "https://api.openai.com/v1"
        assert cfg.ANTHROPIC_BASE_URL == "https://api.anthropic.com"

        assert cfg.mask_api_key("") == "(non configurée)"
        assert cfg.mask_api_key("short") == "••••"
        masked = cfg.mask_api_key("sk-test-1234567890")
        assert masked == "sk-t••••7890"
        assert "123456" not in masked
    finally:
        _restore_config(monkeypatch)


def test_custom_app_root_without_env_does_not_fallback_to_repo_env(monkeypatch, tmp_path):
    """Un GITELLIGENCE_APP_ROOT explicite sans .env ne doit JAMAIS lire le .env du dépôt."""
    empty_app_root = tmp_path / "isolated_empty_app"
    empty_app_root.mkdir()
    monkeypatch.setenv("GITELLIGENCE_APP_ROOT", str(empty_app_root))
    for key in (
        "OLLAMA_BASE_URL",
        "OLLAMA_MODEL",
        "OLLAMA_TIMEOUT_S",
        "OLLAMA_NUM_CTX",
        "USE_DOCKER_LLM",
        "APP_LANGUAGE",
        "MOCK_INTERFACE",
        "MOCK_AI",
    ):
        monkeypatch.delenv(key, raising=False)

    env_data = config.load_env()
    assert env_data == {}


def test_ignore_repo_env_flag_and_invalid_numeric_values(monkeypatch, tmp_path):
    """GITELLIGENCE_IGNORE_REPO_ENV=1 ignore le .env du dépôt et des valeurs numériques invalides ne font pas planter l'import."""
    try:
        # 1. Avec GITELLIGENCE_IGNORE_REPO_ENV=1, le .env de la racine du dépôt est ignoré
        monkeypatch.setenv("GITELLIGENCE_IGNORE_REPO_ENV", "1")
        monkeypatch.delenv("GITELLIGENCE_APP_ROOT", raising=False)
        monkeypatch.delenv("SMART_COMMIT_APP_ROOT", raising=False)
        for key in ("OLLAMA_BASE_URL", "OLLAMA_MODEL", "OLLAMA_TIMEOUT_S", "OLLAMA_NUM_CTX", "USE_DOCKER_LLM", "MOCK_AI"):
            monkeypatch.delenv(key, raising=False)
        assert config.load_env() == {}

        # 2. Un .env temporaire avec des valeurs numériques corrompues retombe proprement sur les défauts
        cfg = _reload_with_env(
            monkeypatch,
            tmp_path,
            "OLLAMA_TIMEOUT_S=pas_un_nombre\nOLLAMA_NUM_CTX=abc\n",
        )
        assert cfg.OLLAMA_TIMEOUT_S == cfg.DEFAULT_OLLAMA_TIMEOUT_S
        assert cfg.OLLAMA_NUM_CTX == cfg.DEFAULT_OLLAMA_NUM_CTX
    finally:
        monkeypatch.delenv("GITELLIGENCE_IGNORE_REPO_ENV", raising=False)
        _restore_config(monkeypatch)

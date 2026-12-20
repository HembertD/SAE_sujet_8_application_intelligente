"""Utilitaires partagés pour les tests E2E (environnement Python et lecture de traces)."""
from __future__ import annotations

import json
import os
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
SRC_DIR = ROOT / "src"


def build_mock_env(
    *,
    trace_file: Path | None = None,
    scenario: str = "normal",
    contextual: bool = False,
) -> dict[str, str]:
    """Prépare un dictionnaire d'environnement isolé pour exécuter Python/CLI en mode Mock IA."""
    env = os.environ.copy()
    # Purge toute variable applicative héritée du shell du développeur
    for var in (
        "OLLAMA_BASE_URL",
        "OLLAMA_MODEL",
        "OLLAMA_TIMEOUT_S",
        "OLLAMA_NUM_CTX",
        "USE_DOCKER_LLM",
        "APP_LANGUAGE",
        "MOCK_INTERFACE",
        "MOCKAGE_INTERFACE",
        "ENABLE_NOTIFICATIONS",
        "PYTHON_BIN",
        "GITELLIGENCE_APP_ROOT",
        "SMART_COMMIT_APP_ROOT",
    ):
        env.pop(var, None)
    existing_py_path = env.get("PYTHONPATH", "")
    env["PYTHONPATH"] = f"{SRC_DIR}{os.pathsep}{existing_py_path}" if existing_py_path else str(SRC_DIR)
    env["GITELLIGENCE_IGNORE_REPO_ENV"] = "1"
    env["MOCK_AI"] = "true"
    env["MOCK_AI_SCENARIO"] = scenario
    env["MOCK_AI_CONTEXTUAL_RESPONSES"] = "true" if contextual else "false"
    if trace_file is not None:
        env["MOCK_AI_TRACE_FILE"] = str(trace_file)
    else:
        env.pop("MOCK_AI_TRACE_FILE", None)
    return env


def read_trace_lines(trace_file: Path) -> list[dict]:
    """Lit les enregistrements JSONL générés par `MOCK_AI_TRACE_FILE`."""
    if not trace_file.exists():
        return []
    return [
        json.loads(line)
        for line in trace_file.read_text(encoding="utf-8").splitlines()
        if line.strip()
    ]

"""Tests de entrypoint.sh (conteneur Ollama) : modèle sans tag téléchargé une seule fois.

`ollama` est remplacé par un faux exécutable (aucun Docker, aucun téléchargement) :
il note les `pull` reçus et ce qui est "installé" dans un dossier d'état.
"""
import os
import shutil
import subprocess
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[1]
BASH = shutil.which("bash")

pytestmark = pytest.mark.skipif(BASH is None, reason="bash introuvable")

_FAKE_OLLAMA = r"""#!/bin/bash
case "$1" in
    serve) exit 0 ;;
    list)
        printf 'NAME\tID\tSIZE\tMODIFIED\n'
        [ -f "$OLLAMA_STATE/installed" ] && cat "$OLLAMA_STATE/installed"
        exit 0 ;;
    pull)
        echo "$2" >> "$OLLAMA_STATE/pulls"
        name="$2"
        case "${name##*/}" in *:*) ;; *) name="$name:latest" ;; esac
        printf '%s\tabc123\t4 GB\tnow\n' "$name" >> "$OLLAMA_STATE/installed"
        exit 0 ;;
esac
"""


def _bash(script: str, env: dict) -> subprocess.CompletedProcess:
    return subprocess.run([BASH, "-c", script], cwd=ROOT, env={**os.environ, **env},
                          capture_output=True, text=True, timeout=60)


def _fake_ollama_env(tmp_path: Path, installed: str = "") -> dict:
    fake_dir = tmp_path / "bin"
    fake_dir.mkdir()
    (fake_dir / "ollama").write_bytes(_FAKE_OLLAMA.encode())
    (fake_dir / "ollama").chmod(0o755)
    state = tmp_path / "state"
    state.mkdir()
    if installed:
        (state / "installed").write_text(installed)
    return {"FAKE_DIR": str(fake_dir), "OLLAMA_STATE": str(state)}


# Sous Git Bash (Windows), les chemins Windows passés par variable doivent être
# convertis pour PATH ; sous Linux, cygpath n'existe pas et le chemin est déjà bon.
_WITH_FAKE_PATH = 'export PATH="$(cygpath -u "$FAKE_DIR" 2>/dev/null || echo "$FAKE_DIR"):$PATH"; '


def _run_entrypoint(env: dict, model: str) -> subprocess.CompletedProcess:
    return _bash(_WITH_FAKE_PATH + "bash ./entrypoint.sh", {**env, "OLLAMA_MODEL": model})


def _pulls(env: dict) -> list[str]:
    path = Path(env["OLLAMA_STATE"]) / "pulls"
    return path.read_text().split() if path.exists() else []


@pytest.mark.parametrize("model", ["mistral", "gemma4:26b"])
def test_model_pulled_once_across_restarts(tmp_path, model):
    """Issue #80 : sans tag, l'ancien script relançait un `ollama pull` à chaque démarrage."""
    env = _fake_ollama_env(tmp_path)

    first = _run_entrypoint(env, model)
    second = _run_entrypoint(env, model)

    assert first.returncode == 0, first.stderr
    assert second.returncode == 0, second.stderr
    assert _pulls(env) == [model]
    assert "already present" in second.stdout


@pytest.mark.parametrize("name, expected", [
    ("mistral", "mistral:latest"),
    ("gemma4:26b", "gemma4:26b"),
    ("localhost:5000/mistral", "localhost:5000/mistral:latest"),
    ("hf.co/org/model:Q4_K_M", "hf.co/org/model:Q4_K_M"),
])
def test_normalize_model_name(name, expected):
    result = _bash('source ./entrypoint.sh && normalize_model_name "$NAME"', {"NAME": name})
    assert result.stdout.strip() == expected


@pytest.mark.parametrize("wanted, present", [
    ("mistral", True),
    ("mistral:latest", True),
    ("gemma4:26b", True),
    ("gemma4", False),
    ("gemma4.26b", False),
])
def test_model_is_installed_exact_match(tmp_path, wanted, present):
    """`gemma4.26b` ne doit pas correspondre à `gemma4:26b` : comparaison exacte, pas regex."""
    env = _fake_ollama_env(tmp_path, installed="mistral:latest\tx\t4 GB\tnow\ngemma4:26b\ty\t17 GB\tnow\n")
    result = _bash(
        _WITH_FAKE_PATH + 'source ./entrypoint.sh && if model_is_installed "$WANTED"; then echo oui; else echo non; fi',
        {**env, "WANTED": wanted},
    )
    assert result.stdout.strip() == ("oui" if present else "non"), result.stderr


def test_sourcing_does_not_start_ollama(tmp_path):
    env = _fake_ollama_env(tmp_path)
    marker = tmp_path / "serve_appele"
    result = _bash(
        f'ollama() {{ touch "{marker.as_posix()}"; }}; source ./entrypoint.sh; echo fin',
        env,
    )
    assert result.stdout.strip() == "fin"
    assert not marker.exists()

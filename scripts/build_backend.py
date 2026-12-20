"""Compile le backend Python en un exécutable autonome avec PyInstaller.

Le binaire généré (``gitelligence-backend`` ou ``gitelligence-backend.exe``)
est placé dans ``src/bridge/embedded/`` avec ``.env.exemple`` pour être
embarqué directement dans les binaires Go (``-tags release``) via ``go:embed``.
"""

from __future__ import annotations

import shutil
import subprocess
import sys
from pathlib import Path

ROOT_DIR = Path(__file__).resolve().parent.parent
SRC_DIR = ROOT_DIR / "src"
ENTRY_SCRIPT = ROOT_DIR / "scripts" / "pyinstaller_entry.py"
EMBED_DIR = SRC_DIR / "bridge" / "embedded"
DIST_DIR = ROOT_DIR / ".tmp" / "pyinstaller-dist"
BUILD_DIR = ROOT_DIR / ".tmp" / "pyinstaller-build"
SPEC_DIR = ROOT_DIR / ".tmp" / "pyinstaller-spec"

BINARY_NAME = "gitelligence-backend.exe" if sys.platform == "win32" else "gitelligence-backend"


def build() -> Path:
    """Exécute PyInstaller et copie les artefacts dans ``src/bridge/embedded/``."""
    EMBED_DIR.mkdir(parents=True, exist_ok=True)
    DIST_DIR.mkdir(parents=True, exist_ok=True)
    BUILD_DIR.mkdir(parents=True, exist_ok=True)
    SPEC_DIR.mkdir(parents=True, exist_ok=True)

    data_sep = ";" if sys.platform == "win32" else ":"
    prompts_dir = SRC_DIR / "backend_python" / "ollama_client" / "prompts"

    cmd = [
        sys.executable,
        "-m",
        "PyInstaller",
        "--onefile",
        "--clean",
        "--noconfirm",
        "--name",
        "gitelligence-backend",
        "--paths",
        str(SRC_DIR),
        "--distpath",
        str(DIST_DIR),
        "--workpath",
        str(BUILD_DIR),
        "--specpath",
        str(SPEC_DIR),
        "--hidden-import",
        "backend_python.service.core",
        "--hidden-import",
        "backend_python.service.git_wrapper",
        "--hidden-import",
        "backend_python.service.pr_review",
        "--hidden-import",
        "backend_python.service.pr_service",
        "--hidden-import",
        "backend_python.ollama_client",
        "--hidden-import",
        "backend_python.ollama_client.providers",
        "--hidden-import",
        "backend_python.ollama_client.mock_llm",
        "--collect-submodules",
        "backend_python",
        "--add-data",
        f"{prompts_dir}{data_sep}backend_python/ollama_client/prompts",
        "--collect-data",
        "docx",
        "--collect-data",
        "pypdf",
        str(ENTRY_SCRIPT),
    ]

    print(f"Compilation du backend Python ({BINARY_NAME})...")
    subprocess.run(cmd, check=True, cwd=str(ROOT_DIR))

    built_bin = DIST_DIR / BINARY_NAME
    if not built_bin.is_file():
        raise FileNotFoundError(f"Binaire PyInstaller introuvable : {built_bin}")

    target_bin = EMBED_DIR / BINARY_NAME
    shutil.copy2(built_bin, target_bin)
    if sys.platform != "win32":
        target_bin.chmod(0o755)

    env_example = ROOT_DIR / ".env.exemple"
    if env_example.is_file():
        shutil.copy2(env_example, EMBED_DIR / ".env.exemple")

    for name in ("docker-compose.yml", "docker-compose.gpu.yml", "Dockerfile", "entrypoint.sh"):
        src = ROOT_DIR / name
        if src.is_file():
            shutil.copy2(src, EMBED_DIR / name)

    size_mb = target_bin.stat().st_size / (1024 * 1024)
    print(f"Backend embarqué prêt : {target_bin} ({size_mb:.1f} Mo)")
    return target_bin


if __name__ == "__main__":
    build()

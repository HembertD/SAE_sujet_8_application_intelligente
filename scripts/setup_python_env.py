"""Crée un environnement virtuel Python autonome à la racine de l'application.

Outil de dev/installation, pas le module lui-même : celui-ci peut écrire sur
stdout. Résout la carte Trello "environnement Python" : plutôt que de
dépendre d'un interpréteur système deviné (python/python3) ou d'un chemin
d'environnement virtuel personnel codé en dur côté Go, ce script crée un
environnement dédié dans les fichiers de l'application elle-même
(<racine>/.venv), que le pont Go->Python sait retrouver automatiquement.

Usage : python scripts/setup_python_env.py          (Windows, dépendances d'exécution)
        python3 scripts/setup_python_env.py         (Linux / macOS)
        python scripts/setup_python_env.py --dev    (tests et documentation)
"""
from __future__ import annotations

import argparse
import subprocess
import sys
import venv
from pathlib import Path

APP_ROOT = Path(__file__).parent.parent
VENV_DIR = APP_ROOT / ".venv"
REQUIREMENTS = APP_ROOT / "requirements.txt"
DEV_REQUIREMENTS = APP_ROOT / "requirements-dev.txt"


def _venv_python(venv_dir: Path) -> Path:
    if sys.platform == "win32":
        return venv_dir / "Scripts" / "python.exe"
    return venv_dir / "bin" / "python"


def main() -> None:
    parser = argparse.ArgumentParser(
        description=(
            "Crée le .venv du projet. Par défaut, seules les dépendances "
            "d'exécution (requirements.txt) sont installées ; --dev ajoute "
            "les outils de test et de documentation (requirements-dev.txt)."
        )
    )
    parser.add_argument(
        "--dev",
        action="store_true",
        help="installe aussi les dépendances de développement (tests, couverture, documentation)",
    )
    args = parser.parse_args()

    if VENV_DIR.exists():
        print(f"Environnement déjà présent : {VENV_DIR}")
    else:
        print(f"Création de l'environnement virtuel dans {VENV_DIR}...")
        venv.create(VENV_DIR, with_pip=True)

    venv_python = _venv_python(VENV_DIR)
    if not venv_python.exists():
        raise SystemExit(f"Échec : {venv_python} introuvable après création de l'environnement.")

    requirements = [REQUIREMENTS]
    if args.dev:
        requirements.append(DEV_REQUIREMENTS)
    requirement_args: list[str] = []
    for path in requirements:
        requirement_args.extend(["-r", str(path)])

    print("Installation des dépendances : " + ", ".join(path.name for path in requirements) + "...")
    subprocess.run(
        [str(venv_python), "-m", "pip", "install", "--upgrade", "pip"],
        check=True,
    )
    subprocess.run(
        [str(venv_python), "-m", "pip", "install", *requirement_args],
        check=True,
    )

    if args.dev:
        print("Installation du navigateur Chromium pour Playwright...")
        subprocess.run(
            [str(venv_python), "-m", "playwright", "install", "chromium"],
            check=True,
        )

    print(f"\nEnvironnement prêt : {venv_python}")
    print("Le pont Go détecte automatiquement cet environnement (.venv à la racine).")
    print("Pour forcer un autre interpréteur, renseigne PYTHON_BIN dans le .env.")


if __name__ == "__main__":
    main()

"""Point d'entrée unique pour la compilation PyInstaller du backend Python.

Lance directement ``backend_python.service.core.main()`` avec les arguments
de la ligne de commande passés par le pont Go (``src/bridge/``).
"""

import sys
from pathlib import Path

# Assure que ``src/`` est dans sys.path lors d'une exécution directe hors package.
_SRC_DIR = Path(__file__).resolve().parent.parent / "src"
if _SRC_DIR.is_dir() and str(_SRC_DIR) not in sys.path:
    sys.path.insert(0, str(_SRC_DIR))

from backend_python.service.core import main


if __name__ == "__main__":
    main()

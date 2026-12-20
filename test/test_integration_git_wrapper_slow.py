"""Test d'intégration réel : GitWrapper (module Git) -> generate_commit_message (module C).

But : vérifier que le vrai `list[DiffFile]` produit par
`GitWrapper.get_staged_diff()` est consommé tel quel par le module C, sans
conversion manuelle, sur des dépôts Git temporaires générés à la volée.

Nécessite :
- `pip install GitPython`
- réseau vers le serveur Ollama partagé (test marqué "slow")
"""
import sys
import time
from pathlib import Path

import pytest

ROOT = Path(__file__).parent.parent
sys.path.insert(0, str(ROOT / "src"))

from git_commit_release_notes_generator.ollama_client.llm import generate_commit_message
from git_commit_release_notes_generator.service.git_wrapper import GitWrapper
from test.e2e.repo_factory import init_git_repo

SCENARIOS: dict[str, tuple[str, str]] = {
    "feat": ("src/auth.py", "def login(user: str) -> bool:\n    return bool(user)\n"),
    "fix": ("src/calc.py", "def divide(a: float, b: float) -> float:\n    return 0.0 if b == 0 else a / b\n"),
    "docs": ("docs/guide.md", "# Guide\n\nAjout de la documentation d'installation.\n"),
    "refactor": ("src/utils.py", "def normalize_name(value: str) -> str:\n    return value.strip().lower()\n"),
    "test": ("tests/test_calc.py", "def test_add():\n    assert 1 + 1 == 2\n"),
    "chore": (".gitignore", "*.pyc\n__pycache__/\n.venv/\n"),
    "perf": ("src/cache.py", "from functools import lru_cache\n\n@lru_cache(maxsize=128)\ndef compute(x: int) -> int:\n    return x * x\n"),
    "build": ("requirements.txt", "GitPython>=3.1.0\nPyYAML>=6.0.3\n"),
}


@pytest.mark.slow
@pytest.mark.parametrize("commit_type", SCENARIOS.keys())
def test_real_diff_files_are_usable_by_llm_module(tmp_path: Path, commit_type: str) -> None:
    repo_path = tmp_path / f"repo_{commit_type}"
    repo = init_git_repo(repo_path)

    rel_path, content = SCENARIOS[commit_type]
    target = repo_path / rel_path
    target.parent.mkdir(parents=True, exist_ok=True)
    target.write_text(content, encoding="utf-8")
    repo.git.add("-A")

    wrapper = GitWrapper(repo_path)
    diff_files = wrapper.get_staged_diff()

    assert diff_files, f"Aucun DiffFile produit pour {commit_type}"

    start = time.perf_counter()
    result = generate_commit_message(diff_files)
    elapsed = time.perf_counter() - start

    print(f"\n[{commit_type}] obtenu={result.type}({result.scope}) en {elapsed:.1f}s")
    print(f"  subject: {result.subject}")

    assert result.type
    assert result.subject

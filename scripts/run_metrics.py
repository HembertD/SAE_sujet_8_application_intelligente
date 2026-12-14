"""Mesure la conformité, la qualité et la latence des quatre prompts du module C.

Outil de dev, pas le module lui-même : celui-ci peut écrire sur stdout.
Nécessite un accès réseau au fournisseur LLM configuré dans le .env.

Pour chaque génération, trois niveaux sont mesurés :
- conformité : le code a accepté la réponse (JSON valide + règles de format),
  éventuellement après le retry unique ;
- retry : la première réponse a été refusée puis corrigée ;
- qualité : les contrôles de `test/fixtures/prompt_scenarios.py` ne relèvent
  aucun problème (langue, type attendu, section vide, commit oublié...).

Usage :
    python scripts/run_metrics.py                        # commit, golden diffs (historique)
    python scripts/run_metrics.py --prompt all --runs 3  # les 4 prompts, 3 essais par scénario
    python scripts/run_metrics.py --prompt release --json resultats.json
"""
from __future__ import annotations

import argparse
import json
import logging
import sys
import time
from collections import Counter
from dataclasses import dataclass, field
from pathlib import Path
from typing import Callable

sys.path.insert(0, str(Path(__file__).parent.parent / "src"))
sys.path.insert(0, str(Path(__file__).parent.parent))

from git_commit_release_notes_generator.ollama_client.conflict_resolver import suggest_conflict_resolution
from git_commit_release_notes_generator.ollama_client.exceptions import (
    CommitMessageValidationError,
    ConflictResolutionError,
    ImageDescriptionError,
    OllamaCallError,
    ReleaseNotesError,
)
from git_commit_release_notes_generator.ollama_client.llm import generate_commit_message
from git_commit_release_notes_generator.ollama_client.release_notes import generate_release_notes
from git_commit_release_notes_generator.ollama_client.vision import describe_image_change
from test.fixtures.golden_diffs import GOLDEN_DIFFS
from test.fixtures.prompt_scenarios import (
    COMMIT_SCENARIOS,
    CONFLICT_SCENARIOS,
    RELEASE_SCENARIOS,
    VISION_SCENARIOS,
    check_commit_message,
    check_conflict_resolution,
    check_image_description,
    check_release_notes,
)

_GENERATION_ERRORS = (
    CommitMessageValidationError,
    ConflictResolutionError,
    ImageDescriptionError,
    ReleaseNotesError,
    OllamaCallError,
)


class _RetryCounter(logging.Handler):
    """Compte les warnings de retry ("... invalide ...") émis par les modules LLM, sans toucher à leur API."""

    def __init__(self) -> None:
        super().__init__()
        self.count = 0

    def emit(self, record: logging.LogRecord) -> None:
        if "invalide" in record.getMessage():
            self.count += 1


@dataclass
class Case:
    """Un scénario à générer : `run` appelle le module et renvoie (sortie lisible, problèmes qualité)."""

    prompt: str
    name: str
    run: Callable[[], tuple[str, list[str]]]


@dataclass
class Result:
    prompt: str
    name: str
    ok: bool
    retry: bool
    elapsed: float
    issues: list[str] = field(default_factory=list)
    output: str = ""
    error: str = ""


def _commit_cases(golden_only: bool) -> list[Case]:
    scenarios = [(g.name, g.expected_type, g.files) for g in GOLDEN_DIFFS]
    if not golden_only:
        scenarios += [(s.name, s.expected_type, s.files) for s in COMMIT_SCENARIOS]

    def make(expected: str, files):
        def run():
            msg = generate_commit_message(files)
            scope = f"({msg.scope})" if msg.scope else ""
            return f"{msg.type}{scope}: {msg.subject}", check_commit_message(msg, expected)
        return run

    return [Case("commit", name, make(expected, files)) for name, expected, files in scenarios]


def _release_cases() -> list[Case]:
    def make(s):
        def run():
            md = generate_release_notes(s.commits, s.from_tag, s.to_tag)
            return md, check_release_notes(md, s)
        return run

    return [Case("release", s.name, make(s)) for s in RELEASE_SCENARIOS]


def _conflict_cases() -> list[Case]:
    def make(s):
        def run():
            res = suggest_conflict_resolution(s.section)
            return res.resolved_code, check_conflict_resolution(res.resolved_code, res.explanation, s)
        return run

    return [Case("conflict", s.name, make(s)) for s in CONFLICT_SCENARIOS]


def _vision_cases() -> list[Case]:
    def make(s):
        def run():
            desc = describe_image_change(s.file_path, s.status, s.new_image, s.old_image)
            return desc, check_image_description(desc, s)
        return run

    return [Case("vision", s.name, make(s)) for s in VISION_SCENARIOS]


def build_cases(prompt: str) -> list[Case]:
    if prompt == "commit":
        return _commit_cases(golden_only=False)
    builders = {
        "release": _release_cases,
        "conflict": _conflict_cases,
        "vision": _vision_cases,
    }
    if prompt == "all":
        return _commit_cases(golden_only=False) + _release_cases() + _conflict_cases() + _vision_cases()
    return builders[prompt]()


def _save_json(path: Path | None, results: list[Result]) -> None:
    if path is not None:
        path.write_text(json.dumps([r.__dict__ for r in results], ensure_ascii=False, indent=2), encoding="utf-8")


def run_cases(cases: list[Case], runs: int, json_path: Path | None = None) -> list[Result]:
    """Lance chaque scénario `runs` fois. Le JSON est réécrit après chaque génération :
    une mesure interrompue (serveur partagé surchargé, Ctrl+C) garde ce qui a été mesuré."""
    retry_counter = _RetryCounter()
    root = logging.getLogger("git_commit_release_notes_generator.ollama_client")
    root.addHandler(retry_counter)
    root.setLevel(logging.WARNING)

    results: list[Result] = []
    total = len(cases) * runs
    for i in range(runs):
        for case in cases:
            retries_before = retry_counter.count
            start = time.perf_counter()
            try:
                output, issues = case.run()
                result = Result(case.prompt, case.name, True, retry_counter.count > retries_before,
                                time.perf_counter() - start, issues, output)
            except _GENERATION_ERRORS as e:
                result = Result(case.prompt, case.name, False, retry_counter.count > retries_before,
                                time.perf_counter() - start, error=str(e))
            results.append(result)
            _save_json(json_path, results)
            status = "OK " if result.ok and not result.issues else ("QUALITÉ" if result.ok else "ÉCHEC")
            print(f"[{len(results)}/{total}] {case.prompt:<8} {case.name:<32} {status:<8} {result.elapsed:5.1f}s",
                  file=sys.stderr, flush=True)
    return results


def print_report(results: list[Result]) -> None:
    for prompt in dict.fromkeys(r.prompt for r in results):
        subset = [r for r in results if r.prompt == prompt]
        n = len(subset)
        ok = [r for r in subset if r.ok]
        clean = [r for r in ok if not r.issues]
        retries = sum(1 for r in subset if r.retry)
        latencies = [r.elapsed for r in subset]

        print(f"\n=== Prompt {prompt} ({n} générations) ===")
        print(f"{'Scénario':<32} {'Conformes':<10} {'Qualité OK':<11} {'Retry':<6} {'Latence moy.'}")
        for name in dict.fromkeys(r.name for r in subset):
            rs = [r for r in subset if r.name == name]
            print(f"{name:<32} {sum(r.ok for r in rs)}/{len(rs):<8} "
                  f"{sum(1 for r in rs if r.ok and not r.issues)}/{len(rs):<9} "
                  f"{sum(r.retry for r in rs):<6} {sum(r.elapsed for r in rs) / len(rs):.1f}s")
        print(f"Conformité (accepté par le code)      : {len(ok)}/{n} ({len(ok) / n:.0%})")
        print(f"Qualité (aucun problème relevé)       : {len(clean)}/{n} ({len(clean) / n:.0%})")
        print(f"Générations avec retry                : {retries}/{n} ({retries / n:.0%})")
        print(f"Latence moyenne / min / max           : "
              f"{sum(latencies) / n:.1f}s / {min(latencies):.1f}s / {max(latencies):.1f}s")
        issues = Counter(issue.split(" : ")[0] for r in ok for issue in r.issues)
        for issue, count in issues.most_common():
            print(f"  - {issue} : {count}")
        for r in subset:
            if not r.ok:
                print(f"  - ÉCHEC {r.name} : {r.error}")


def main(argv: list[str] | None = None) -> None:
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--prompt", choices=["commit", "release", "conflict", "vision", "all"], default=None,
                        help="prompt à mesurer (défaut : commit sur les seuls golden diffs, comme historiquement)")
    parser.add_argument("--runs", type=int, default=1, help="nombre d'essais par scénario (défaut : 1)")
    parser.add_argument("--json", type=Path, default=None,
                        help="enregistre le détail des résultats dans ce fichier (mis à jour après chaque génération)")
    parser.add_argument("--report", type=Path, default=None,
                        help="affiche seulement le rapport d'un fichier --json existant, sans rien générer")
    args = parser.parse_args(argv)

    if args.report:
        data = json.loads(args.report.read_text(encoding="utf-8"))
        print_report([Result(**item) for item in data])
        return

    cases = _commit_cases(golden_only=True) if args.prompt is None else build_cases(args.prompt)
    results = run_cases(cases, max(1, args.runs), args.json)
    print_report(results)


if __name__ == "__main__":
    main()

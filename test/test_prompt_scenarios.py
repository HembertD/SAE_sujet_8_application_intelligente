"""Tests rapides (sans modèle) des contrôles qualité des prompts (#124).

Les contrôles de `test/fixtures/prompt_scenarios.py` jugent les sorties du vrai
modèle dans `scripts/run_metrics.py` : s'ils se trompent, les métriques
présentées sont fausses. On vérifie donc qu'ils acceptent une sortie
conforme et relèvent chaque défaut visé.
"""
from __future__ import annotations

import importlib.util
import struct
import sys
import zlib
from pathlib import Path

import pytest

from git_commit_release_notes_generator.models import CommitMessage
from test.fixtures.prompt_scenarios import (
    CONFLICT_SCENARIOS,
    RELEASE_SCENARIOS,
    VISION_SCENARIOS,
    check_commit_message,
    check_conflict_resolution,
    check_image_description,
    check_release_notes,
    count_sentences,
    looks_english,
    make_png,
)

_ROOT = Path(__file__).resolve().parent.parent


def _scenario(scenarios, name):
    return next(s for s in scenarios if s.name == name)


# --- Heuristiques -----------------------------------------------------------


@pytest.mark.parametrize("text, expected", [
    ("add login button to the header", True),
    ("Fix crash when the cart is empty", True),
    ("ajout du bouton de connexion dans l'en-tête", False),
    ("correction du plantage sur un panier vide", False),
    ("mise à jour de httpx", False),
])
def test_looks_english(text, expected):
    assert looks_english(text) is expected


def test_count_sentences():
    assert count_sentences("Un logo rouge. Il est centré.") == 2
    assert count_sentences("Version 1.2 du logo, sans point final") == 1


# --- Message de commit -------------------------------------------------------


def test_check_commit_message_accepts_good_message():
    msg = CommitMessage(type="fix", scope="cart", subject="correction du total des articles retirés",
                        body="Les articles retirés étaient encore facturés au client.")
    assert check_commit_message(msg, "fix") == []


@pytest.mark.parametrize("msg, expected_issue", [
    (CommitMessage("feat", None, "ajout de l'export", None), "type inattendu"),
    (CommitMessage("fix", None, "fix crash when the cart is empty", None), "subject en anglais"),
    (CommitMessage("fix", None, "Correction du plantage", None), "majuscule"),
    (CommitMessage("fix", None, "fix du plantage sur un panier vide", None), "répète le type"),
    (CommitMessage("fix", "cart total", "correction du total", None), "scope"),
    (CommitMessage("fix", None, "correction du total", "correction du total."), "répète le subject"),
])
def test_check_commit_message_reports_issue(msg, expected_issue):
    issues = check_commit_message(msg, "fix")
    assert any(expected_issue in issue for issue in issues), issues


# --- Release notes -------------------------------------------------------------


_GOOD_NOTES = """# Release Notes (v2.0.0 ➔ v2.0.1)

### 🐛 Corrections de bogues (Fixes)
- **api** : code HTTP 404 renvoyé pour un identifiant inconnu
- **ui** : bouton d'envoi réactivé après une erreur réseau
"""


def test_check_release_notes_accepts_good_notes():
    assert check_release_notes(_GOOD_NOTES, _scenario(RELEASE_SCENARIOS, "fixes_only")) == []


@pytest.mark.parametrize("markdown, expected_issue", [
    (_GOOD_NOTES.replace("v2.0.1)", "v2.1.0)"), "titre inattendu"),
    (_GOOD_NOTES + "\n### 🚀 Nouveautés (Features)\n", "section vide"),
    (_GOOD_NOTES.replace("### 🐛", "## 🐛"), "titre de section non prévu"),
    (_GOOD_NOTES.replace("- **ui** : bouton d'envoi réactivé après une erreur réseau\n", ""), "commit oublié"),
    (_GOOD_NOTES + "- **db** : migration des index\n", "entrées en trop"),
    ("```markdown\n" + _GOOD_NOTES + "```", "```"),
    (_GOOD_NOTES.replace("### 🐛 Corrections de bogues (Fixes)", "### 🚀 Nouveautés (Features)"), "mauvaise section"),
])
def test_check_release_notes_reports_issue(markdown, expected_issue):
    issues = check_release_notes(markdown, _scenario(RELEASE_SCENARIOS, "fixes_only"))
    assert any(expected_issue in issue for issue in issues), issues


# --- Conflits ------------------------------------------------------------------


def test_check_conflict_accepts_combined_imports():
    scenario = _scenario(CONFLICT_SCENARIOS, "independent_imports")
    code = "import json\nimport logging\nimport os"
    assert check_conflict_resolution(code, "Les deux côtés ajoutent un import indépendant : je garde les deux.",
                                     scenario) == []


def test_check_conflict_reports_lost_intention_and_invalid_python():
    scenario = _scenario(CONFLICT_SCENARIOS, "indented_body_with_context")
    # Indentation perdue + filtre "removed" oublié : fichier invalide et intention perdue.
    code = "prices = [i.price for i in self.items]\nreturn round(sum(prices), 2)"
    issues = check_conflict_resolution(code, "Je garde l'arrondi de notre branche.", scenario)
    assert any("not i.removed" in issue for issue in issues), issues
    assert any("fichier Python invalide" in issue for issue in issues), issues


def test_check_conflict_reports_duplicated_context():
    scenario = _scenario(CONFLICT_SCENARIOS, "indented_body_with_context")
    code = (
        "    def total(self):\n"
        "        prices = [i.price for i in self.items if not i.removed]\n"
        "        return round(sum(prices), 2)"
    )
    issues = check_conflict_resolution(code, "Je combine les deux côtés.", scenario)
    assert any("contexte dupliquée" in issue for issue in issues), issues


def test_check_conflict_requires_incompatibility_warning():
    scenario = _scenario(CONFLICT_SCENARIOS, "contradictory_timeout")
    assert any("non signalé" in issue for issue in
               check_conflict_resolution("REQUEST_TIMEOUT_S = 30", "Je garde 30 secondes.", scenario))
    assert check_conflict_resolution(
        "REQUEST_TIMEOUT_S = 30",
        "Les deux côtés sont incompatibles (30 s contre 5 s) : je garde 30 s, à vérifier.",
        scenario,
    ) == []


# --- Images ----------------------------------------------------------------------


def test_make_png_produces_valid_png():
    png = make_png(4, 3, lambda x, y: (x * 60, y * 80, 0))
    assert png.startswith(b"\x89PNG\r\n\x1a\n")
    width, height = struct.unpack(">II", png[16:24])
    assert (width, height) == (4, 3)
    idat_len = struct.unpack(">I", png[33:37])[0]
    raw = zlib.decompress(png[41:41 + idat_len])
    assert len(raw) == 3 * (1 + 4 * 3)


def test_check_image_description():
    scenario = _scenario(VISION_SCENARIOS, "square_blue_to_green")
    assert check_image_description("Le carré central passe du bleu au vert.", scenario) == []
    issues = check_image_description("The square changes from blue to green.", scenario)
    assert any("anglais" in issue for issue in issues), issues
    assert any("mot attendu absent" in issue for issue in issues), issues


def test_check_image_description_matches_whole_words():
    # "or" (doré) ne doit pas être reconnu dans "orange".
    scenario = _scenario(VISION_SCENARIOS, "deleted_square")
    issues = check_image_description("Un carré orange sur fond blanc.", scenario)
    assert any("mot attendu absent" in issue for issue in issues), issues



def test_check_image_description_requires_change_nature():
    # Une image supprimée décrite sans dire qu'elle a été supprimée (cas réel sur gemma-4-26b-a4b-it).
    scenario = _scenario(VISION_SCENARIOS, "deleted_square")
    issues = check_image_description("Un carré jaune uni sur fond blanc.", scenario)
    assert any("suppr" in issue for issue in issues), issues
    assert check_image_description("Suppression d'un carré jaune sur fond blanc.", scenario) == []

# --- Script de métriques -------------------------------------------------------------


def _load_run_metrics():
    spec = importlib.util.spec_from_file_location("run_metrics", _ROOT / "scripts" / "run_metrics.py")
    module = importlib.util.module_from_spec(spec)
    sys.modules["run_metrics"] = module
    spec.loader.exec_module(module)
    return module


def test_run_metrics_builds_every_scenario():
    run_metrics = _load_run_metrics()
    cases = run_metrics.build_cases("all")
    assert {c.prompt for c in cases} == {"commit", "release", "conflict", "vision"}
    assert len(run_metrics.build_cases("release")) == len(RELEASE_SCENARIOS)


def test_run_metrics_report_counts_quality_separately(capsys):
    run_metrics = _load_run_metrics()
    results = [
        run_metrics.Result("release", "fixes_only", True, False, 10.0),
        run_metrics.Result("release", "fixes_only", True, True, 20.0, ["section vide : '### x'"]),
        run_metrics.Result("release", "fixes_only", False, True, 30.0, error="markdown vide"),
    ]
    run_metrics.print_report(results)
    out = capsys.readouterr().out
    assert "Conformité (accepté par le code)      : 2/3" in out
    assert "Qualité (aucun problème relevé)       : 1/3" in out
    assert "Générations avec retry                : 2/3" in out
    assert "section vide : 1" in out
    assert "ÉCHEC fixes_only : markdown vide" in out


def test_run_metrics_saves_json_after_each_generation_and_reports_it(tmp_path, capsys):
    run_metrics = _load_run_metrics()
    out = tmp_path / "mesure.json"
    calls = []

    def run():
        calls.append(out.exists())
        return "feat: ajout", []

    cases = [run_metrics.Case("commit", "a", run), run_metrics.Case("commit", "b", run)]
    run_metrics.run_cases(cases, runs=1, json_path=out)
    # Le fichier existe déjà pendant la 2e génération : une interruption ne perd rien.
    assert calls == [False, True]
    capsys.readouterr()

    run_metrics.main(["--report", str(out)])
    assert "Qualité (aucun problème relevé)       : 2/2" in capsys.readouterr().out

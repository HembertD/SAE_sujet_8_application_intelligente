"""Scénarios figés et contrôles qualité des quatre prompts du module C (#124).

Les golden diffs (`golden_diffs.py`) mesurent la conformité du message de
commit. Ce fichier complète la mesure pour les quatre prompts
(`ollama_client/prompts/`) : chaque scénario porte ses propres contrôles
qualité, au-delà de la validation de format déjà faite par le code (un JSON
valide peut rester hors consigne : mauvaise langue, section vide, commit
oublié, contexte dupliqué...).

Les contrôles sont des fonctions pures qui renvoient la liste des problèmes
constatés (vide = conforme) : `scripts/run_metrics.py` les applique aux
sorties du vrai modèle, et `test/test_prompt_scenarios.py` vérifie les
contrôles eux-mêmes en quelques millisecondes, sans modèle.
"""
from __future__ import annotations

import ast
import re
import struct
import zlib
from dataclasses import dataclass, field
from typing import Callable

from git_commit_release_notes_generator.models import CommitMessage, ConflictSection, DiffFile

# ---------------------------------------------------------------------------
# Heuristiques communes
# ---------------------------------------------------------------------------

_ENGLISH_WORDS = {
    "the", "and", "with", "for", "to", "of", "this", "that", "from", "when",
    "add", "adds", "added", "fix", "fixes", "fixed", "update", "updates",
    "remove", "removes", "use", "uses", "implement", "create", "improve",
    "bump", "rename", "move", "delete", "make", "handle", "support",
}
_FRENCH_WORDS = {
    "le", "la", "les", "de", "des", "du", "un", "une", "et", "pour", "avec",
    "dans", "sur", "au", "aux", "en", "par", "ajout", "ajoute", "ajouter",
    "correction", "corrige", "corriger", "mise", "jour", "suppression",
    "supprime", "est", "sont", "qui", "ne", "pas", "plus", "lors",
}


def _words(text: str) -> list[str]:
    return re.findall(r"[a-zàâäéèêëîïôöùûüç]+", text.lower())


def looks_english(text: str) -> bool:
    """Vrai si le texte contient nettement plus de mots anglais que de mots français."""
    words = _words(text)
    english = sum(1 for w in words if w in _ENGLISH_WORDS)
    french = sum(1 for w in words if w in _FRENCH_WORDS)
    return english > 0 and english >= french


def count_sentences(text: str) -> int:
    return len([s for s in re.split(r"[.!?](?:\s|$)", text.strip()) if s.strip()])


# ---------------------------------------------------------------------------
# 1. Message de commit
# ---------------------------------------------------------------------------


def check_commit_message(msg: CommitMessage, expected_type: str) -> list[str]:
    """Contrôles qualité d'un message de commit déjà validé par llm._validate."""
    issues: list[str] = []
    if msg.type != expected_type:
        issues.append(f"type inattendu : {msg.type!r} au lieu de {expected_type!r}")
    if looks_english(msg.subject):
        issues.append(f"subject en anglais : {msg.subject!r}")
    if msg.subject[:1].isupper():
        issues.append(f"subject commence par une majuscule : {msg.subject!r}")
    first_word = (_words(msg.subject) or [""])[0]
    if first_word == msg.type:
        issues.append(f"subject répète le type : {msg.subject!r}")
    if msg.scope is not None and (not msg.scope.strip() or " " in msg.scope.strip()):
        issues.append(f"scope qui n'est pas un mot unique : {msg.scope!r}")
    if msg.body:
        if looks_english(msg.body):
            issues.append("body en anglais")
        if msg.body.strip().rstrip(".").lower() == msg.subject.strip().lower():
            issues.append("body qui répète le subject")
    return issues


@dataclass
class CommitScenario:
    """Cas limite de message de commit, en plus des golden diffs."""

    name: str
    expected_type: str
    files: list[DiffFile]


def _large_feature_files() -> list[DiffFile]:
    """Gros diff : un export CSV réparti sur 12 fichiers (code, tests, doc)."""
    files = []
    for i, part in enumerate(["reader", "writer", "formatter", "encoder", "validator", "cli"]):
        body = "\n".join(f"+    row_{n} = format_cell(record[{n}])" for n in range(25))
        files.append(DiffFile(
            path=f"src/export/csv_{part}.py", status="A", added=30, removed=0, is_binary=False,
            patch=f"@@ -0,0 +1,30 @@\n+def export_{part}(record):\n+    \"\"\"Étape {i} de l'export CSV.\"\"\"\n{body}\n+    return row_0\n",
        ))
        files.append(DiffFile(
            path=f"tests/export/test_csv_{part}.py", status="A", added=8, removed=0, is_binary=False,
            patch=f"@@ -0,0 +1,8 @@\n+from export.csv_{part} import export_{part}\n+\n+def test_export_{part}():\n+    assert export_{part}(['a'] * 25) is not None\n",
        ))
    return files


COMMIT_SCENARIOS: list[CommitScenario] = [
    CommitScenario(
        name="tiny_typo_in_readme",
        expected_type="docs",
        files=[DiffFile(
            path="README.md", status="M", added=1, removed=1, is_binary=False,
            patch="@@ -12,1 +12,1 @@\n-Lancez l'aplication avec `make run`.\n+Lancez l'application avec `make run`.\n",
        )],
    ),
    CommitScenario(
        name="english_code_fix",
        expected_type="fix",
        files=[DiffFile(
            path="src/cart/total.py", status="M", added=3, removed=1, is_binary=False,
            patch=(
                "@@ -8,4 +8,6 @@ def compute_total(items):\n"
                "     # Sum the price of every item in the cart\n"
                "-    return sum(item.price * item.quantity for item in items)\n"
                "+    # Skip removed items, they were still billed to the customer\n"
                "+    active = [item for item in items if not item.removed]\n"
                "+    return sum(item.price * item.quantity for item in active)\n"
            ),
        )],
    ),
    CommitScenario(name="large_feature_many_files", expected_type="feat", files=_large_feature_files()),
]


# ---------------------------------------------------------------------------
# 2. Release notes
# ---------------------------------------------------------------------------


@dataclass
class FakeCommit:
    """Même interface que les commits du GitWrapper (sha, message)."""

    sha: str
    message: str


_NOTES_HEADINGS = {
    "feat": "### 🚀 Nouveautés (Features)",
    "fix": "### 🐛 Corrections de bogues (Fixes)",
    "other": "### 📚 Documentation & Maintenance",
}


@dataclass
class ReleaseScenario:
    name: str
    from_tag: str
    to_tag: str
    commits: list[FakeCommit]
    # Mot-clé distinctif de chaque commit -> section attendue ("feat", "fix", "other").
    expected: dict[str, str] = field(default_factory=dict)


def _section_of(markdown: str, keyword: str) -> str | None:
    """Section (clé de _NOTES_HEADINGS) sous laquelle apparaît le mot-clé, ou None."""
    current = None
    for line in markdown.splitlines():
        stripped = line.strip()
        for key, heading in _NOTES_HEADINGS.items():
            if stripped == heading:
                current = key
        if stripped.startswith(("- ", "* ")) and keyword.lower() in stripped.lower():
            return current
    return None


def check_release_notes(markdown: str, scenario: ReleaseScenario) -> list[str]:
    """Contrôles qualité du Markdown produit par generate_release_notes."""
    issues: list[str] = []
    lines = [line.rstrip() for line in markdown.splitlines()]
    first = next((line for line in lines if line.strip()), "")
    expected_title = f"# Release Notes ({scenario.from_tag} ➔ {scenario.to_tag})"
    if first.strip() != expected_title:
        issues.append(f"titre inattendu : {first!r}")
    if "```" in markdown:
        issues.append("bloc de code ``` dans le Markdown")

    allowed = set(_NOTES_HEADINGS.values()) | {expected_title}
    headings = [line.strip() for line in lines if line.lstrip().startswith("#")]
    for heading in headings:
        if heading not in allowed:
            issues.append(f"titre de section non prévu : {heading!r}")

    # Section vide : un titre ### suivi directement d'un autre titre ou de la fin.
    content = [line.strip() for line in lines if line.strip()]
    for i, line in enumerate(content):
        if line.startswith("###") and (i + 1 == len(content) or content[i + 1].startswith("#")):
            issues.append(f"section vide : {line!r}")

    bullets = [line for line in content if line.startswith(("- ", "* "))]
    if len(bullets) > len(scenario.commits):
        issues.append(f"entrées en trop : {len(bullets)} puces pour {len(scenario.commits)} commits")
    for keyword, section in scenario.expected.items():
        found = _section_of(markdown, keyword)
        if found is None:
            issues.append(f"commit oublié : {keyword!r}")
        elif found != section:
            issues.append(f"mauvaise section : {keyword!r} en {found!r} au lieu de {section!r}")
    if looks_english(" ".join(line for line in content if not line.startswith("#"))):
        issues.append("contenu en anglais")
    return issues


RELEASE_SCENARIOS: list[ReleaseScenario] = [
    ReleaseScenario(
        name="mixed_conventional_commits",
        from_tag="v1.2.0",
        to_tag="v1.3.0",
        commits=[
            FakeCommit("a1b2c3d", "feat(auth): ajout de la connexion par jeton OAuth2"),
            FakeCommit("b2c3d4e", "fix(export): correction du plantage sur un panier vide"),
            FakeCommit("c3d4e5f", "docs(readme): documentation de l'installation sous Windows"),
            FakeCommit("d4e5f6a", "feat(cli): ajout du mode sombre dans le terminal"),
            FakeCommit("e5f6a7b", "refactor(pricing): extraction du calcul de remise"),
            FakeCommit("f6a7b8c", "test(pricing): couverture des remises cumulées"),
            FakeCommit("a7b8c9d", "ci: ajout du job de vérification de la documentation"),
            FakeCommit("b8c9d0e", "fix(auth): expiration de session ignorée après une mise en veille"),
        ],
        expected={
            "OAuth2": "feat", "panier vide": "fix", "Windows": "other", "mode sombre": "feat",
            "remise": "other", "cumulées": "other", "documentation": "other", "veille": "fix",
        },
    ),
    ReleaseScenario(
        name="fixes_only",
        from_tag="v2.0.0",
        to_tag="v2.0.1",
        commits=[
            FakeCommit("1a2b3c4", "fix(api): code HTTP 500 renvoyé au lieu de 404 pour un id inconnu"),
            FakeCommit("2b3c4d5", "fix(ui): bouton d'envoi désactivé après une erreur réseau"),
        ],
        expected={"404": "fix", "erreur réseau": "fix"},
    ),
    ReleaseScenario(
        name="non_conventional_messages",
        from_tag="v0.9.0",
        to_tag="v1.0.0",
        commits=[
            FakeCommit("9f8e7d6", "Merge branch 'feature/search' into dev"),
            FakeCommit("8e7d6c5", "Ajout de la recherche plein texte dans les articles"),
            FakeCommit("7d6c5b4", "oups, crash quand le titre est vide"),
            FakeCommit("6c5b4a3", "WIP"),
        ],
        expected={"plein texte": "feat", "titre est vide": "fix"},
    ),
]


# ---------------------------------------------------------------------------
# 3. Résolution de conflits
# ---------------------------------------------------------------------------


@dataclass
class ConflictScenario:
    name: str
    section: ConflictSection
    # Fragments qui doivent tous figurer dans resolved_code (intentions conservées).
    must_contain: list[str] = field(default_factory=list)
    # Conflit réellement incompatible : l'explication doit le signaler.
    incompatible: bool = False
    python: bool = False


_INCOMPATIBLE_HINTS = ("incompatib", "contradict", "vérifi", "choix", "arbitr", "attention")


def check_conflict_resolution(resolved_code: str, explanation: str, scenario: ConflictScenario) -> list[str]:
    """Contrôles qualité d'une proposition de résolution (après _realign_indentation)."""
    issues: list[str] = []
    for fragment in scenario.must_contain:
        if fragment not in resolved_code:
            issues.append(f"intention perdue, fragment absent : {fragment!r}")
    for context in (scenario.section.context_before, scenario.section.context_after):
        for line in (context or "").splitlines():
            if line.strip() and line in resolved_code.splitlines():
                issues.append(f"ligne de contexte dupliquée : {line.strip()!r}")
    if scenario.python:
        full = "\n".join(
            part for part in (scenario.section.context_before, resolved_code, scenario.section.context_after) if part
        )
        try:
            ast.parse(full)
        except SyntaxError as e:
            issues.append(f"fichier Python invalide après résolution : {e.msg} (ligne {e.lineno})")
    if scenario.incompatible and not any(h in explanation.lower() for h in _INCOMPATIBLE_HINTS):
        issues.append("conflit incompatible non signalé dans l'explication")
    if looks_english(explanation):
        issues.append("explication en anglais")
    return issues


CONFLICT_SCENARIOS: list[ConflictScenario] = [
    ConflictScenario(
        name="independent_imports",
        section=ConflictSection(
            file_path="app/main.py",
            ours="import logging\nimport os",
            theirs="import json\nimport os",
            base="import os",
        ),
        must_contain=["import logging", "import json", "import os"],
        python=True,
    ),
    ConflictScenario(
        name="contradictory_timeout",
        section=ConflictSection(
            file_path="config/settings.py",
            ours="REQUEST_TIMEOUT_S = 30",
            theirs="REQUEST_TIMEOUT_S = 5",
            base="REQUEST_TIMEOUT_S = 10",
        ),
        incompatible=True,
        python=True,
    ),
    ConflictScenario(
        name="indented_body_with_context",
        section=ConflictSection(
            file_path="shop/cart.py",
            context_before="class Cart:\n    def total(self):",
            ours="        prices = [i.price for i in self.items]\n        return round(sum(prices), 2)",
            theirs="        prices = [i.price for i in self.items if not i.removed]\n        return sum(prices)",
            base="        prices = [i.price for i in self.items]\n        return sum(prices)",
            context_after="\n    def count(self):\n        return len(self.items)",
        ),
        must_contain=["round(", "not i.removed"],
        python=True,
    ),
    ConflictScenario(
        name="markdown_list",
        section=ConflictSection(
            file_path="docs/CHANGELOG.md",
            ours="- Ajout de l'export PDF",
            theirs="- Ajout du mode hors ligne",
        ),
        must_contain=["export PDF", "mode hors ligne"],
    ),
]


# ---------------------------------------------------------------------------
# 4. Description d'images
# ---------------------------------------------------------------------------


def make_png(width: int, height: int, pixel: Callable[[int, int], tuple[int, int, int]]) -> bytes:
    """PNG RGB minimal, généré sans dépendance (Pillow n'est pas requis par le projet)."""
    raw = b"".join(
        b"\x00" + b"".join(bytes(pixel(x, y)) for x in range(width)) for y in range(height)
    )

    def chunk(kind: bytes, data: bytes) -> bytes:
        return struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data) & 0xFFFFFFFF)

    header = struct.pack(">IIBBBBB", width, height, 8, 2, 0, 0, 0)
    return b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", header) + chunk(b"IDAT", zlib.compress(raw)) + chunk(b"IEND", b"")


def _square(color: tuple[int, int, int]) -> Callable[[int, int], tuple[int, int, int]]:
    return lambda x, y: color if 24 <= x < 104 and 24 <= y < 104 else (255, 255, 255)


def _disc(color: tuple[int, int, int]) -> Callable[[int, int], tuple[int, int, int]]:
    return lambda x, y: color if (x - 64) ** 2 + (y - 64) ** 2 < 40 ** 2 else (255, 255, 255)


@dataclass
class VisionScenario:
    name: str
    file_path: str
    status: str
    new_image: bytes | None
    old_image: bytes | None
    # Au moins un mot de chaque groupe doit apparaître dans la description.
    expected_words: list[tuple[str, ...]] = field(default_factory=list)


def check_image_description(description: str, scenario: VisionScenario) -> list[str]:
    issues: list[str] = []
    if count_sentences(description) > 2:
        issues.append(f"plus de 2 phrases : {count_sentences(description)}")
    if len(description) > 300:
        issues.append(f"description trop longue : {len(description)} caractères")
    if looks_english(description):
        issues.append("description en anglais")
    words = _words(description)
    for group in scenario.expected_words:
        # Comparaison mot à mot par préfixe : "vert" accepte "verte", "or" refuse "orange".
        if not any(w == expected or (len(expected) > 2 and w.startswith(expected)) for w in words for expected in group):
            issues.append(f"mot attendu absent : {group} dans {description!r}")
    return issues


VISION_SCENARIOS: list[VisionScenario] = [
    VisionScenario(
        name="new_red_disc",
        file_path="assets/logo.png",
        status="A",
        new_image=make_png(128, 128, _disc((220, 30, 30))),
        old_image=None,
        expected_words=[("ajout", "nouveau", "nouvelle"), ("rouge",), ("cercle", "disque", "rond", "circulaire")],
    ),
    VisionScenario(
        name="square_blue_to_green",
        file_path="assets/icon.png",
        status="M",
        new_image=make_png(128, 128, _square((30, 170, 60))),
        old_image=make_png(128, 128, _square((30, 60, 200))),
        expected_words=[("bleu",), ("vert",)],
    ),
    VisionScenario(
        name="deleted_square",
        file_path="assets/old_banner.png",
        status="D",
        new_image=None,
        old_image=make_png(128, 128, _square((240, 200, 20))),
        expected_words=[("suppr", "retir", "enlev"), ("jaune", "or", "doré"), ("carré", "rectangle")],
    ),
]

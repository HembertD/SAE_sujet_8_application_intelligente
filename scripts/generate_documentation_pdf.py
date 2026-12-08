"""Génère le PDF de la documentation utilisateur à partir de mkdocs.yml.

Contrairement à l'ancien livrable, le PDF ne contient que la section
"Documentation utilisateur" : la documentation miroir technique reste sur le
site MkDocs mais n'est plus incluse dans le document PDF.
"""
from __future__ import annotations

import re
import shutil
import subprocess
from datetime import date
from pathlib import Path
from typing import Any

import yaml

ROOT = Path(__file__).resolve().parents[1]
USER_SECTION = "Documentation utilisateur"
IMAGE_RE = re.compile(r"!\[([^\]]*)\]\(([^)]+)\)")
LINK_RE = re.compile(r"(?<!!)\[([^\]]+)\]\(([^)]+)\)")
EXCLUDE_BLOCK_RE = re.compile(
    r"<!--\s*PDF-EXCLUDE:START\s*-->.*?<!--\s*PDF-EXCLUDE:END\s*-->", re.S
)


def collect_pages(entry: Any, pages: list[tuple[str, str]], seen: set[str]) -> None:
    """Collecte récursivement les couples (titre, chemin) sans doublon."""
    if isinstance(entry, dict):
        for title, value in entry.items():
            if isinstance(value, str):
                relative_path = value.strip()
                if relative_path not in seen:
                    pages.append((title, relative_path))
                    seen.add(relative_path)
            elif isinstance(value, (list, dict)):
                collect_pages(value, pages, seen)
    elif isinstance(entry, list):
        for item in entry:
            collect_pages(item, pages, seen)


def collect_user_pages(config: dict[str, Any]) -> list[tuple[str, str]]:
    """Renvoie uniquement les pages de la section Documentation utilisateur."""
    for entry in config.get("nav", []):
        if isinstance(entry, dict) and USER_SECTION in entry:
            pages: list[tuple[str, str]] = []
            collect_pages(entry[USER_SECTION], pages, set())
            if not pages:
                raise ValueError(f"Aucune page trouvée dans la section '{USER_SECTION}'.")
            return pages
    raise ValueError(
        f"Section '{USER_SECTION}' introuvable dans mkdocs.yml : "
        "le PDF utilisateur ne peut pas être généré."
    )


def git_version() -> str:
    """Renvoie une version lisible du dépôt pour la page de couverture."""
    commands = (
        ["git", "describe", "--tags", "--always", "--dirty"],
        ["git", "rev-parse", "--short", "HEAD"],
    )
    for command in commands:
        try:
            result = subprocess.run(
                command,
                cwd=ROOT,
                capture_output=True,
                text=True,
                check=False,
            )
        except OSError:
            continue
        value = result.stdout.strip()
        if result.returncode == 0 and value:
            return value
    return "inconnue"


def rewrite_image_paths(text: str, file_path: Path) -> str:
    """Rend les images locales accessibles depuis le Markdown concaténé."""

    def replace(match: re.Match[str]) -> str:
        alt, src = match.group(1), match.group(2).strip()
        if src.startswith(("http://", "https://", "data:", "/")):
            return match.group(0)
        image_path = (file_path.parent / src).resolve()
        if not image_path.exists():
            return match.group(0)
        # Limite la largeur au texte afin que Pandoc/LaTeX n'empile pas une
        # image plus haute que la zone imprimable (et ne la coupe pas).
        return f"![{alt}]({image_path}){{width=95%}}"

    return IMAGE_RE.sub(replace, text)


def pandoc_slug(heading: str) -> str:
    """Reproduit l'identifiant automatique de Pandoc pour un titre H1."""
    cleaned = re.sub(r"\[([^\]]+)\]\([^)]+\)", r"\1", heading)
    cleaned = re.sub(r"[`*_]", "", cleaned)
    cleaned = "".join(ch for ch in cleaned if ch.isalnum() or ch in " -_")
    return re.sub(r"\s+", "-", cleaned.strip()).lower()


def first_heading(text: str) -> str | None:
    """Renvoie le premier titre H1 d'un fichier Markdown."""
    for line in text.splitlines():
        if line.startswith("# "):
            return line[2:].strip()
    return None


def rewrite_markdown_links(text: str, file_path: Path) -> str:
    """Convertit les liens .md relatifs en ancres internes du PDF."""

    def replace(match: re.Match[str]) -> str:
        label, target = match.group(1), match.group(2).strip()
        if target.startswith(("http://", "https://", "mailto:", "data:", "#")):
            return match.group(0)
        path_part = target.split("#", 1)[0].split("?", 1)[0]
        if not path_part.endswith(".md"):
            return match.group(0)
        target_path = (file_path.parent / path_part).resolve()
        if not target_path.exists():
            return match.group(0)
        heading = first_heading(target_path.read_text(encoding="utf-8"))
        if not heading:
            return match.group(0)
        return f"[{label}](#{pandoc_slug(heading)})"

    return LINK_RE.sub(replace, text)


def build_markdown() -> Path:
    mkdocs_path = ROOT / "mkdocs.yml"
    config = yaml.safe_load(mkdocs_path.read_text(encoding="utf-8"))
    pages = collect_user_pages(config)

    content = [
        "# Documentation utilisateur - Gitelligence {-}",
        "",
        f"Date de génération : {date.today().isoformat()}",
        "",
        f"Version du dépôt : {git_version()}",
        "",
        r"\newpage",
        "",
        r"\tableofcontents",
        "",
        r"\newpage",
        "",
    ]

    for title, relative_path in pages:
        file_path = ROOT / relative_path
        if not file_path.exists():
            file_path = ROOT / "docs" / relative_path
        if not file_path.exists():
            raise FileNotFoundError(
                f"Missing Markdown file referenced in mkdocs.yml: {relative_path}"
            )

        text = file_path.read_text(encoding="utf-8").strip()
        # Le bloc "Version PDF" n'a pas de sens à l'intérieur du PDF lui-même.
        text = EXCLUDE_BLOCK_RE.sub("", text)
        text = rewrite_markdown_links(text, file_path)
        text = rewrite_image_paths(text, file_path)
        # La plupart des pages commencent déjà par leur propre titre H1 : ne pas
        # en ajouter un second basé sur le titre de navigation, sinon le PDF
        # affiche le grand titre en doublon.
        if text.startswith("# "):
            content.extend((text, "", "---", ""))
        else:
            clean_title = title.strip() if title else file_path.stem.replace("_", " ").title()
            content.extend((f"# {clean_title}", "", text, "", "---", ""))

    output = ROOT / ".tmp-doc" / "documentation.md"
    output.parent.mkdir(parents=True, exist_ok=True)
    output.write_text("\n".join(content).strip() + "\n", encoding="utf-8")
    print(f"Generated {output} with {len(pages)} user documentation pages.")
    return output


def main() -> None:
    required_tools = ("pandoc", "xelatex")
    missing_tools = [tool for tool in required_tools if shutil.which(tool) is None]
    if missing_tools:
        missing = ", ".join(missing_tools)
        raise SystemExit(
            f"Dependance manquante : {missing}. Installez-la avec :\n"
            "sudo apt-get update && sudo apt-get install -y pandoc "
            "texlive-xetex texlive-latex-recommended "
            "texlive-fonts-recommended lmodern"
        )

    markdown_path = build_markdown()
    subprocess.run(
        [
            "pandoc",
            str(markdown_path.relative_to(ROOT)),
            "--from=markdown+raw_tex",
            "--standalone",
            "--number-sections",
            "--pdf-engine=xelatex",
            "-V",
            "geometry:margin=0.6in",
            "-V",
            "colorlinks=true",
            "-V",
            "linkcolor=black",
            "-V",
            "urlcolor=blue",
            "-V",
            "mainfont=DejaVu Sans",
            "-V",
            "monofont=DejaVu Sans Mono",
            "-V",
            (
                r"header-includes=\renewcommand{\contentsname}{Table des matières}"
                r"\makeatletter"
                r"\renewcommand*\l@section{\@dottedtocline{1}{0.5em}{4em}}"
                r"\renewcommand*\l@subsection{\@dottedtocline{2}{3.5em}{4em}}"
                r"\renewcommand*\l@subsubsection{\@dottedtocline{3}{5em}{3.5em}}"
                r"\let\OriginalTableOfContents\tableofcontents"
                # Police inchangée (10 pt) : on ajuste seulement l'interlignage
                # pour répartir le sommaire sur deux pages sans page trop vide.
                r"\renewcommand{\tableofcontents}{\begingroup\fontsize{10pt}{13pt}\selectfont\OriginalTableOfContents\endgroup}"
                r"\makeatother"
            ),
            "-o",
            "documentation.pdf",
        ],
        check=True,
        cwd=ROOT,
    )


if __name__ == "__main__":
    main()

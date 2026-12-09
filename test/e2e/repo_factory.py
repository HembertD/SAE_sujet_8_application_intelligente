"""Fabrique déterministe de dépôts Git de test pour la suite E2E.

Remplace les dépôts manuels de type `depo_test_de_merde` en générant à la volée
des dépôts Git propres et isolés dans `tmp_path`, couvrant :
- texte simple (ajout, modification, suppression, renommage, fichier vide, secrets) ;
- gros volumes de texte (> max_chars, multi-fichiers) ;
- documents riches (.pdf multi-pages, PDF corrompu, .docx avec paragraphes et tableaux) ;
- images (.png ajout, modification, suppression) ;
- binaires opaques (.zip) ;
- commits mixtes combinant tous ces formats ;
- conflits de merge (both_modified, diff3, binaire en conflit) ;
- historiques pour release notes (tags, caractères spéciaux, plage vide, >100 commits).
"""
from __future__ import annotations

import io
import struct
import subprocess
import zipfile
import zlib
from pathlib import Path
from typing import Iterable

from docx import Document
from git import Repo

# Secrets synthétiques respectant les motifs de GitWrapper.SECRET_PATTERNS
# (assemblés dynamiquement pour éviter tout faux positif de scanner de secrets).
FAKE_GITHUB_TOKEN = "ghp_" + "A1b2C3d4E5f6G7h8I9j0K1l2M3n4O5p6Q7r8"
FAKE_JWT_TOKEN = (
    "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9."
    "eyJzdWIiOiIxMjM0NTY3ODkwIiwibmFtZSI6IlRlc3RVc2VyIn0."
    "SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c"
)
FAKE_API_KEY_LINE = 'API_KEY = "sk_test_1234567890abcdef_secret"'


def build_minimal_png(width: int = 4, height: int = 4, rgb: tuple[int, int, int] = (20, 120, 220)) -> bytes:
    """Construit un fichier PNG RGB valide sans dépendance externe (Pillow inutile)."""
    r, g, b = rgb
    row = b"\x00" + bytes([r, g, b]) * width
    raw = row * height

    def _chunk(tag: bytes, data: bytes) -> bytes:
        crc = zlib.crc32(tag + data) & 0xFFFFFFFF
        return struct.pack("!I", len(data)) + tag + data + struct.pack("!I", crc)

    ihdr = struct.pack("!IIBBBBB", width, height, 8, 2, 0, 0, 0)
    idat = zlib.compress(raw)
    return (
        b"\x89PNG\r\n\x1a\n"
        + _chunk(b"IHDR", ihdr)
        + _chunk(b"IDAT", idat)
        + _chunk(b"IEND", b"")
    )


def build_pdf_bytes(pages: Iterable[str]) -> bytes:
    """Génère un PDF 1.4 minimal valide multi-pages lisible par `pypdf`."""
    page_texts = list(pages) or ["Page vide"]
    objects: list[bytes] = []

    # 1: Catalog, 2: Pages, 3: Font Helvetica
    # Pages commencent à l'objet 4 (2 objets par page : Page + Contents)
    kids_refs = " ".join(f"{4 + i * 2} 0 R" for i in range(len(page_texts)))
    objects.append(b"<< /Type /Catalog /Pages 2 0 R >>")
    objects.append(f"<< /Type /Pages /Kids [{kids_refs}] /Count {len(page_texts)} >>".encode("ascii"))
    objects.append(b"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")

    for i, text in enumerate(page_texts):
        page_obj_id = 4 + i * 2
        content_obj_id = page_obj_id + 1
        lines = [line for line in text.splitlines() if line.strip()] or [text]
        stream_cmds = ["BT", "/F1 12 Tf", "50 750 Td"]
        for line_idx, line in enumerate(lines):
            escaped = (
                line.encode("latin-1", errors="replace")
                .decode("latin-1")
                .replace("\\", "\\\\")
                .replace("(", "\\(")
                .replace(")", "\\)")
            )
            if line_idx > 0:
                stream_cmds.append("0 -16 Td")
            stream_cmds.append(f"({escaped}) Tj")
        stream_cmds.append("ET")
        stream_bytes = "\n".join(stream_cmds).encode("latin-1")

        page_dict = (
            f"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] "
            f"/Resources << /Font << /F1 3 0 R >> >> /Contents {content_obj_id} 0 R >>"
        ).encode("ascii")
        content_dict = (
            f"<< /Length {len(stream_bytes)} >>\nstream\n".encode("ascii")
            + stream_bytes
            + b"\nendstream"
        )
        objects.append(page_dict)
        objects.append(content_dict)

    buf = io.BytesIO()
    buf.write(b"%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
    offsets: list[int] = [0]
    for obj_id, obj_body in enumerate(objects, start=1):
        offsets.append(buf.tell())
        buf.write(f"{obj_id} 0 obj\n".encode("ascii"))
        buf.write(obj_body)
        buf.write(b"\nendobj\n")

    xref_pos = buf.tell()
    buf.write(f"xref\n0 {len(objects) + 1}\n".encode("ascii"))
    buf.write(b"0000000000 65535 f \n")
    for off in offsets[1:]:
        buf.write(f"{off:010d} 00000 n \n".encode("ascii"))

    buf.write(
        f"trailer\n<< /Size {len(objects) + 1} /Root 1 0 R >>\nstartxref\n{xref_pos}\n%%EOF\n".encode("ascii")
    )
    return buf.getvalue()


def build_docx_bytes(paragraphs: Iterable[str], table_rows: list[list[str]] | None = None) -> bytes:
    """Génère un document Word (.docx) contenant paragraphes et tableaux."""
    doc = Document()
    for p in paragraphs:
        doc.add_paragraph(p)
    if table_rows:
        cols = max(len(r) for r in table_rows)
        table = doc.add_table(rows=len(table_rows), cols=cols)
        for r_idx, row in enumerate(table_rows):
            for c_idx, val in enumerate(row):
                table.rows[r_idx].cells[c_idx].text = val
    buf = io.BytesIO()
    doc.save(buf)
    return buf.getvalue()


def build_zip_bytes(entries: dict[str, bytes]) -> bytes:
    """Génère une archive ZIP en mémoire."""
    buf = io.BytesIO()
    with zipfile.ZipFile(buf, "w", compression=zipfile.ZIP_DEFLATED) as zf:
        for name, data in entries.items():
            zf.writestr(name, data)
    return buf.getvalue()


def init_git_repo(repo_dir: Path, initial_commit: bool = True) -> Repo:
    """Initialise un dépôt Git autonome (signature GPG désactivée) avec commit initial optionnel."""
    repo_dir.mkdir(parents=True, exist_ok=True)
    repo = Repo.init(repo_dir)
    with repo.config_writer() as cw:
        cw.set_value("user", "name", "Test E2E")
        cw.set_value("user", "email", "e2e@example.com")
        cw.set_value("commit", "gpgsign", "false")
    # Évite qu'un outil externe (ex. coverage) ne pollue `git add -A` dans les dépôts de test
    exclude_file = repo_dir / ".git" / "info" / "exclude"
    exclude_file.parent.mkdir(parents=True, exist_ok=True)
    exclude_file.write_text(".coverage*\n", encoding="utf-8")
    if initial_commit:
        readme = repo_dir / "README.md"
        readme.write_text("# Dépôt de test E2E\n\nInitialisé automatiquement.\n", encoding="utf-8")
        repo.index.add(["README.md"])
        repo.index.commit("chore: initialisation du dépôt")
    return repo


def _write_file(repo_dir: Path, rel_path: str, content: str | bytes) -> Path:
    target = repo_dir / rel_path
    target.parent.mkdir(parents=True, exist_ok=True)
    if isinstance(content, bytes):
        target.write_bytes(content)
    else:
        target.write_text(content, encoding="utf-8")
    return target


def create_text_repo(repo_dir: Path, staged: bool = True) -> Path:
    """Crée un dépôt avec ajout, modification, suppression, renommage et secrets."""
    repo = init_git_repo(repo_dir, initial_commit=False)
    _write_file(repo_dir, "app.py", "def add(a, b):\n    return a + b\n")
    _write_file(repo_dir, "legacy.py", "# Ancien module\ndef old():\n    return 0\n")
    _write_file(repo_dir, "to_rename.txt", "ligne 1\nligne 2\n")
    repo.index.add(["app.py", "legacy.py", "to_rename.txt"])
    repo.index.commit("chore: base code")

    # Modifications variées
    _write_file(
        repo_dir,
        "app.py",
        "def add(a, b):\n    return a + b\n\ndef mul(a, b):\n    return a * b\n",
    )
    _write_file(
        repo_dir,
        "secrets_config.py",
        f"{FAKE_API_KEY_LINE}\nGITHUB_TOKEN = \"{FAKE_GITHUB_TOKEN}\"\nJWT = \"{FAKE_JWT_TOKEN}\"\n",
    )
    (repo_dir / "legacy.py").unlink()
    (repo_dir / "to_rename.txt").rename(repo_dir / "renamed.txt")
    _write_file(repo_dir, "empty_placeholder.txt", "")

    if staged:
        repo.git.add("-A")
    return repo_dir


def create_large_text_repo(
    repo_dir: Path,
    char_count: int = 22_000,
    extra_files: int = 10,
    staged: bool = True,
) -> Path:
    """Crée un dépôt dépassant `max_chars` (8 000) avec de nombreux fichiers texte."""
    repo = init_git_repo(repo_dir)
    big_lines = [
        f"def compute_block_{i:04d}(value: int) -> int:  # ligne de remplissage volumineuse {i:04d}\n    return value + {i}\n"
        for i in range(max(250, char_count // 90))
    ]
    _write_file(repo_dir, "src/huge_module.py", "".join(big_lines))

    for idx in range(extra_files):
        chunk = "\n".join(f"ITEM_{idx}_{j} = 'valeur_texte_{idx}_{j}'" for j in range(60))
        _write_file(repo_dir, f"src/generated/part_{idx:02d}.py", chunk + "\n")

    if staged:
        repo.git.add("-A")
    return repo_dir


def create_pdf_repo(repo_dir: Path, mode: str = "add", staged: bool = True) -> Path:
    """Crée un dépôt avec un PDF multi-pages (add, modify, rename ou corrupt)."""
    repo = init_git_repo(repo_dir)

    if mode == "add":
        pdf_bytes = build_pdf_bytes([
            "Cahier des charges Gitelligence\nObjectif principal : automatiser les commits",
            "Annexe technique page 2\nSupport de Playwright et CI GitHub Actions",
        ])
        _write_file(repo_dir, "docs/cahier_des_charges.pdf", pdf_bytes)
    elif mode == "modify":
        v1 = build_pdf_bytes(["Version 1 du cahier des charges\nModule CLI uniquement"])
        _write_file(repo_dir, "docs/cahier_des_charges.pdf", v1)
        repo.index.add(["docs/cahier_des_charges.pdf"])
        repo.index.commit("docs: ajout v1 cahier des charges PDF")

        v2 = build_pdf_bytes([
            "Version 2 du cahier des charges\nModule CLI et interface graphique Wails",
            "Page 2 ajoutee : tests E2E Playwright",
        ])
        _write_file(repo_dir, "docs/cahier_des_charges.pdf", v2)
    elif mode == "rename":
        v1 = build_pdf_bytes(["Specification initiale\nContenu conserve lors du renommage"])
        _write_file(repo_dir, "docs/ancien_nom.pdf", v1)
        repo.index.add(["docs/ancien_nom.pdf"])
        repo.index.commit("docs: ajout spec PDF")

        (repo_dir / "docs/ancien_nom.pdf").unlink()
        v2 = build_pdf_bytes(["Specification renommee\nNouveau chapitre Playwright CI"])
        _write_file(repo_dir, "docs/nouveau_nom.pdf", v2)
    elif mode == "corrupt":
        _write_file(repo_dir, "docs/corrompu.pdf", b"%PDF-1.4\n\x00\xff\xfe\xfdCONTENU_CORROMPU")
    else:
        raise ValueError(f"Mode PDF inconnu : {mode}")

    if staged:
        repo.git.add("-A")
    return repo_dir


def create_docx_repo(repo_dir: Path, mode: str = "add", staged: bool = True) -> Path:
    """Crée un dépôt avec un fichier .docx contenant paragraphes et tableaux."""
    repo = init_git_repo(repo_dir)

    if mode == "add":
        docx_bytes = build_docx_bytes(
            ["Architecture logicielle Gitelligence", "Découpage en modules Go et Python"],
            [["Module", "Langage", "Rôle"], ["CLI", "Go", "Interface TUI"], ["Core", "Python", "Analyse Git et LLM"]],
        )
        _write_file(repo_dir, "docs/architecture.docx", docx_bytes)
    elif mode == "modify":
        v1 = build_docx_bytes(
            ["Architecture v1"],
            [["Composant", "Statut"], ["Backend", "Stable"]],
        )
        _write_file(repo_dir, "docs/architecture.docx", v1)
        repo.index.add(["docs/architecture.docx"])
        repo.index.commit("docs: ajout architecture.docx v1")

        v2 = build_docx_bytes(
            ["Architecture v2 avec CI E2E"],
            [["Composant", "Statut"], ["Backend", "Stable"], ["Playwright", "Planifie"]],
        )
        _write_file(repo_dir, "docs/architecture.docx", v2)
    elif mode == "rename":
        v1 = build_docx_bytes(["Document initial Word"], [["Cle", "Valeur"], ["Port", "11434"]])
        _write_file(repo_dir, "docs/brouillon.docx", v1)
        repo.index.add(["docs/brouillon.docx"])
        repo.index.commit("docs: ajout brouillon.docx")

        (repo_dir / "docs/brouillon.docx").unlink()
        v2 = build_docx_bytes(["Document final Word"], [["Cle", "Valeur"], ["Port", "11434"], ["CI", "Active"]])
        _write_file(repo_dir, "docs/final.docx", v2)
    else:
        raise ValueError(f"Mode DOCX inconnu : {mode}")

    if staged:
        repo.git.add("-A")
    return repo_dir


def create_image_repo(repo_dir: Path, mode: str = "add", staged: bool = True) -> Path:
    """Crée un dépôt avec image PNG (ajout, modification ou suppression)."""
    repo = init_git_repo(repo_dir)

    if mode == "add":
        _write_file(repo_dir, "assets/logo.png", build_minimal_png(8, 8, (10, 180, 90)))
    elif mode == "modify":
        _write_file(repo_dir, "assets/logo.png", build_minimal_png(8, 8, (10, 180, 90)))
        repo.index.add(["assets/logo.png"])
        repo.index.commit("feat(assets): ajout logo initial")
        _write_file(repo_dir, "assets/logo.png", build_minimal_png(8, 8, (240, 60, 40)))
    elif mode == "delete":
        _write_file(repo_dir, "assets/obsolete.png", build_minimal_png(6, 6, (100, 100, 100)))
        repo.index.add(["assets/obsolete.png"])
        repo.index.commit("feat(assets): ajout image temporaire")
        (repo_dir / "assets/obsolete.png").unlink()
    else:
        raise ValueError(f"Mode image inconnu : {mode}")

    if staged:
        repo.git.add("-A")
    return repo_dir


def create_zip_repo(repo_dir: Path, staged: bool = True) -> Path:
    """Crée un dépôt contenant une archive binaire opaque (.zip)."""
    repo = init_git_repo(repo_dir)
    zip_bytes = build_zip_bytes({
        "notes.txt": b"Archive de sauvegarde binaire opaque",
        "data.bin": b"\x00\x01\x02\x03\xff\xfe",
    })
    _write_file(repo_dir, "archives/sauvegarde.zip", zip_bytes)
    if staged:
        repo.git.add("-A")
    return repo_dir


def create_mixed_repo(repo_dir: Path, staged: bool = True) -> Path:
    """Crée un dépôt combinant code + secret + gros texte + PDF + DOCX + PNG + ZIP."""
    repo = init_git_repo(repo_dir)

    _write_file(repo_dir, "src/service.py", f"def connect():\n    {FAKE_API_KEY_LINE}\n    return True\n")
    big_body = "\n".join(f"LINE_{i:04d} = 'contenu volumineux mixte {i}'" for i in range(300))
    _write_file(repo_dir, "src/large_data.py", big_body + "\n")
    _write_file(repo_dir, "docs/spec.pdf", build_pdf_bytes(["Specification mixte PDF\nExtraction attendue"]))
    _write_file(
        repo_dir,
        "docs/guide.docx",
        build_docx_bytes(["Guide utilisateur Word"], [["Etape", "Action"], ["1", "Lancer CI"]]),
    )
    _write_file(repo_dir, "assets/capture.png", build_minimal_png(6, 6, (56, 189, 248)))
    _write_file(repo_dir, "archives/bundle.zip", build_zip_bytes({"a.txt": b"archive"}))

    if staged:
        repo.git.add("-A")
    return repo_dir


def create_conflict_repo(repo_dir: Path, style: str = "merge") -> Path:
    """Crée un vrai dépôt Git en état de conflit de merge (`both_modified`, `diff3` ou `binary`)."""
    repo = init_git_repo(repo_dir, initial_commit=False)
    if style == "binary":
        _write_file(repo_dir, "assets/banner.png", build_minimal_png(4, 4, (0, 0, 0)))
        repo.index.add(["assets/banner.png"])
    else:
        _write_file(repo_dir, "calcul.py", "def calcul(x):\n    return x + 1\n")
        repo.index.add(["calcul.py"])
    repo.index.commit("chore: commit commun")

    default_branch = repo.active_branch.name
    if style == "diff3":
        with repo.config_writer() as cw:
            cw.set_value("merge", "conflictstyle", "diff3")

    repo.git.checkout("-b", "feature/incoming")
    if style == "binary":
        _write_file(repo_dir, "assets/banner.png", build_minimal_png(4, 4, (255, 0, 0)))
        repo.index.add(["assets/banner.png"])
    else:
        _write_file(repo_dir, "calcul.py", "def calcul(x):\n    return x * 10\n")
        repo.index.add(["calcul.py"])
    repo.index.commit("feat: modification branche entrante")

    repo.git.checkout(default_branch)
    if style == "binary":
        _write_file(repo_dir, "assets/banner.png", build_minimal_png(4, 4, (0, 255, 0)))
        repo.index.add(["assets/banner.png"])
    else:
        _write_file(repo_dir, "calcul.py", "def calcul(x):\n    return x + 42\n")
        repo.index.add(["calcul.py"])
    repo.index.commit("fix: modification branche courante")

    # Déclenche un vrai conflit de merge (code de retour != 0 attendu)
    proc = subprocess.run(
        ["git", "merge", "feature/incoming"],
        cwd=repo_dir,
        capture_output=True,
        text=True,
        encoding="utf-8",
    )
    if proc.returncode == 0:
        raise RuntimeError("Le merge de test aurait dû produire un conflit Git.")
    return repo_dir


def create_release_notes_repo(
    repo_dir: Path,
    commit_count: int = 8,
    with_tags: bool = True,
    special_tag_chars: bool = False,
    long_messages: bool = False,
) -> Path:
    """Crée un dépôt doté d'un historique complet pour tester les release notes."""
    repo = init_git_repo(repo_dir)
    if with_tags:
        repo.create_tag("release/0.1.0" if special_tag_chars else "v0.1.0")

    for i in range(1, commit_count + 1):
        rel_path = f"src/module_{i % 5}.py"
        _write_file(repo_dir, rel_path, f"VERSION_STEP = {i}\n")
        repo.index.add([rel_path])
        prefix = "feat" if i % 2 == 0 else "fix"
        title = f"{prefix}(core): étape automatisée numéro {i}"
        if long_messages:
            details = "\n".join(
                f"- Détail technique long {i}.{j} : validation de charge sur le contexte release notes"
                for j in range(10)
            )
            msg = f"{title}\n\n{details}"
        else:
            msg = title
        repo.index.commit(msg)

        if with_tags and i == max(1, commit_count // 2):
            repo.create_tag("release/0.2.0" if special_tag_chars else "v0.2.0")

    if with_tags and commit_count >= 2:
        repo.create_tag("release/0.3.0" if special_tag_chars else "v0.3.0")

    return repo_dir

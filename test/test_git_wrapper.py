import io
import json
import subprocess
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "src"))

import pytest

from git_commit_release_notes_generator.models import ConflictSection
from git_commit_release_notes_generator.service.git_wrapper import (
    GitWrapper,
    GitWrapperError,
    _extract_docx_text,
    _extract_pdf_text,
)


class GitWrapperParsingTests(unittest.TestCase):
    def test_parse_diff_into_structured_files(self):
        raw_diff = '''diff --git a/app.py b/app.py
index 1111111..2222222 100644
--- a/app.py
+++ b/app.py
@@ -1,2 +1,3 @@
 old
+new
 diff --git a/config.yml b/config.yml
index 3333333..4444444 100644
--- a/config.yml
+++ b/config.yml
@@ -1 +1 @@
-secret: abcdefghijklmnopqrst
+secret: [REDACTED_SECRET]
'''

        diffs = GitWrapper._parse_diff(raw_diff)

        self.assertEqual(len(diffs), 2)
        self.assertEqual(diffs[0].path, "app.py")
        self.assertIn("old", diffs[0].patch)
        self.assertIn("+new", diffs[0].patch)
        self.assertEqual(diffs[1].path, "config.yml")
        self.assertIn("[REDACTED_SECRET]", diffs[1].patch)

    def test_sanitize_removes_sensitive_tokens(self):
        wrapper = GitWrapper.__new__(GitWrapper)
        sanitized = wrapper.sanitize_diff("api_key=abc1234567890")
        self.assertIn("[REDACTED_SECRET]", sanitized)

    def test_json_payload_is_structured_per_file(self):
        raw_diff = '''diff --git a/app.py b/app.py
index 1111111..2222222 100644
--- a/app.py
+++ b/app.py
@@ -1,2 +1,3 @@
 old
+new
 diff --git a/config.yml b/config.yml
index 3333333..4444444 100644
--- a/config.yml
+++ b/config.yml
@@ -1 +1 @@
-secret: abcdefghijklmnopqrst
+secret: [REDACTED_SECRET]
'''

        files = GitWrapper._parse_diff(raw_diff)
        payload = [item.to_dict() for item in files]

        self.assertEqual(len(payload), 2)
        self.assertIn("path", payload[0])
        self.assertIn("status", payload[0])
        self.assertIn("added", payload[0])
        self.assertIn("removed", payload[0])
        self.assertIn("patch", payload[0])
        self.assertIn("is_binary", payload[0])
        self.assertNotIn("binary", payload[0])
        self.assertEqual(payload[0]["path"], "app.py")
        self.assertIn("+new", payload[0]["patch"])

    def test_llm_payload_has_summary_and_files_without_context(self):
        payload = {
            "summary": {
                "file_count": 2,
                "binary_file_count": 0,
                "truncated": False,
            },
            "files": [
                {
                    "path": "app.py",
                    "status": "M",
                    "added": 1,
                    "removed": 0,
                    "patch": "diff --git a/app.py b/app.py\n+new",
                    "binary": False,
                },
                {
                    "path": "config.yml",
                    "status": "M",
                    "added": 0,
                    "removed": 1,
                    "patch": "diff --git a/config.yml b/config.yml\n-secret: test",
                    "binary": False,
                },
            ],
        }

        self.assertNotIn("context", payload)
        self.assertEqual(payload["summary"]["file_count"], 2)
        self.assertIn("files", payload)
        self.assertEqual(payload["files"][0]["path"], "app.py")


def _make_docx_bytes(text: str) -> bytes:
    from docx import Document

    document = Document()
    for line in text.splitlines():
        document.add_paragraph(line)
    buf = io.BytesIO()
    document.save(buf)
    return buf.getvalue()


def _make_pdf_bytes(text: str) -> bytes:
    """Construit un PDF minimal mais valide avec un unique flux de texte,
    exploitable par `pypdf.PdfReader.extract_text()` (pas de dépendance à
    reportlab : seul pypdf, déjà requis par le module, est utilisé)."""
    from pypdf import PdfWriter
    from pypdf.generic import DecodedStreamObject, DictionaryObject, NameObject

    writer = PdfWriter()
    page = writer.add_blank_page(width=300, height=300)

    content = f"BT /F1 14 Tf 10 250 Td ({text}) Tj ET".encode("latin-1")
    stream = DecodedStreamObject()
    stream.set_data(content)
    stream_ref = writer._add_object(stream)
    page[NameObject("/Contents")] = stream_ref

    font = DictionaryObject()
    font[NameObject("/Type")] = NameObject("/Font")
    font[NameObject("/Subtype")] = NameObject("/Type1")
    font[NameObject("/BaseFont")] = NameObject("/Helvetica")
    font_ref = writer._add_object(font)

    fonts_dict = DictionaryObject()
    fonts_dict[NameObject("/F1")] = font_ref
    resources = DictionaryObject()
    resources[NameObject("/Font")] = fonts_dict
    page[NameObject("/Resources")] = resources

    buf = io.BytesIO()
    writer.write(buf)
    return buf.getvalue()


def test_extract_docx_text_reads_paragraphs():
    data = _make_docx_bytes("première ligne\nseconde ligne")
    text = _extract_docx_text(data)
    assert "première ligne" in text
    assert "seconde ligne" in text


def test_extract_docx_text_reads_table_cells():
    from docx import Document

    document = Document()
    document.add_paragraph("intro")
    table = document.add_table(rows=1, cols=2)
    table.rows[0].cells[0].text = "budget"
    table.rows[0].cells[1].text = "1200 euros"
    buf = io.BytesIO()
    document.save(buf)

    text = _extract_docx_text(buf.getvalue())
    assert "intro" in text
    assert "budget" in text
    assert "1200 euros" in text


def test_extract_pdf_text_reads_content():
    data = _make_pdf_bytes("Hello PDF")
    text = _extract_pdf_text(data)
    assert "Hello PDF" in text


def _run_git(args: list[str], cwd: Path) -> None:
    subprocess.run(["git", *args], cwd=cwd, check=True, capture_output=True, text=True)


def _init_repo_with_base_commit(repo_dir: Path) -> None:
    repo_dir.mkdir()
    _run_git(["init"], repo_dir)
    _run_git(["config", "user.email", "test@example.com"], repo_dir)
    _run_git(["config", "user.name", "Test"], repo_dir)
    (repo_dir / "README.md").write_text("base\n")
    _run_git(["add", "-A"], repo_dir)
    _run_git(["commit", "-m", "base"], repo_dir)


def test_get_staged_diff_converts_modified_docx_to_text_diff(tmp_path):
    repo_dir = tmp_path / "repo"
    _init_repo_with_base_commit(repo_dir)

    docx_path = repo_dir / "rapport.docx"
    docx_path.write_bytes(_make_docx_bytes("version initiale"))
    _run_git(["add", "-A"], repo_dir)
    _run_git(["commit", "-m", "ajout du rapport"], repo_dir)

    docx_path.write_bytes(_make_docx_bytes("version modifiee"))
    _run_git(["add", "-A"], repo_dir)

    wrapper = GitWrapper(repo_dir)
    files = wrapper.get_staged_diff()

    docx_entries = [f for f in files if f.path == "rapport.docx"]
    assert len(docx_entries) == 1
    entry = docx_entries[0]
    assert entry.is_binary is False
    assert entry.status == "M"
    assert "version initiale" in entry.patch
    assert "version modifiee" in entry.patch
    assert entry.added > 0
    assert entry.removed > 0


def test_get_staged_diff_converts_renamed_docx_to_incremental_diff(tmp_path):
    """Un document renomme (git mv) doit etre diffe contre son contenu HEAD sous
    l'ANCIEN chemin, pas traite comme un ajout complet sous le nouveau chemin."""
    repo_dir = tmp_path / "repo"
    _init_repo_with_base_commit(repo_dir)

    docx_path = repo_dir / "rapport.docx"
    docx_path.write_bytes(_make_docx_bytes("version initiale"))
    _run_git(["add", "-A"], repo_dir)
    _run_git(["commit", "-m", "ajout du rapport"], repo_dir)

    _run_git(["mv", "rapport.docx", "rapport_final.docx"], repo_dir)
    (repo_dir / "rapport_final.docx").write_bytes(_make_docx_bytes("version initiale\nligne ajoutee"))
    _run_git(["add", "-A"], repo_dir)

    wrapper = GitWrapper(repo_dir)
    files = wrapper.get_staged_diff()

    entries = [f for f in files if f.path == "rapport_final.docx"]
    assert len(entries) == 1
    entry = entries[0]
    assert entry.status == "R"
    assert entry.added == 1
    assert entry.removed == 0
    # "version initiale" doit rester une ligne de contexte inchangee (pas "+version initiale") :
    # sinon c'est que l'ancien contenu n'a pas ete retrouve et que tout est traite comme un ajout.
    assert "+version initiale" not in entry.patch
    assert "+ligne ajoutee" in entry.patch


def test_get_staged_diff_converts_newly_added_pdf_to_text_diff(tmp_path):
    repo_dir = tmp_path / "repo"
    _init_repo_with_base_commit(repo_dir)

    pdf_path = repo_dir / "notice.pdf"
    pdf_path.write_bytes(_make_pdf_bytes("Contenu du PDF"))
    _run_git(["add", "-A"], repo_dir)

    wrapper = GitWrapper(repo_dir)
    files = wrapper.get_staged_diff()

    pdf_entries = [f for f in files if f.path == "notice.pdf"]
    assert len(pdf_entries) == 1
    entry = pdf_entries[0]
    assert entry.is_binary is False
    assert entry.status == "A"
    assert "Contenu du PDF" in entry.patch
    assert entry.added > 0
    assert entry.removed == 0
    # Un PDF minimal n'a pas forcément d'octet nul dans ses premiers Ko : Git peut
    # le classer comme "texte" et laisser passer le bytecode brut (en-tête %PDF,
    # octets non-UTF8) s'il n'est pas réellement passé par l'extracteur pypdf.
    assert "%PDF" not in entry.patch
    json.dumps(entry.to_dict(), ensure_ascii=False)


def test_get_staged_diff_handles_corrupted_document_without_crashing(tmp_path):
    """Un .docx/.pdf corrompu ne doit jamais faire planter le diff : l'extraction
    échoue et le fichier est gardé comme binaire opaque, sans patch."""
    repo_dir = tmp_path / "repo"
    _init_repo_with_base_commit(repo_dir)

    (repo_dir / "corrompu.docx").write_bytes(b"faux_document_corrompu")
    (repo_dir / "corrompu.pdf").write_bytes(b"faux_document_corrompu")
    _run_git(["add", "-A"], repo_dir)

    wrapper = GitWrapper(repo_dir)
    files = {f.path: f for f in wrapper.get_staged_diff()}

    for name in ("corrompu.docx", "corrompu.pdf"):
        assert files[name].is_binary is True
        assert files[name].patch == ""
        json.dumps(files[name].to_dict(), ensure_ascii=False)


def test_get_staged_diff_handles_deleted_document(tmp_path):
    repo_dir = tmp_path / "repo"
    _init_repo_with_base_commit(repo_dir)

    docx_path = repo_dir / "rapport.docx"
    docx_path.write_bytes(_make_docx_bytes("contenu a supprimer"))
    _run_git(["add", "-A"], repo_dir)
    _run_git(["commit", "-m", "ajout du rapport"], repo_dir)

    _run_git(["rm", "rapport.docx"], repo_dir)

    wrapper = GitWrapper(repo_dir)
    files = wrapper.get_staged_diff()

    docx_entries = [f for f in files if f.path == "rapport.docx"]
    assert len(docx_entries) == 1
    entry = docx_entries[0]
    assert entry.status == "D"
    assert entry.is_binary is False
    assert "contenu a supprimer" in entry.patch
    json.dumps(entry.to_dict(), ensure_ascii=False)


def test_get_staged_diff_keeps_opaque_binary_files_without_patch(tmp_path):
    """Les binaires sans extracteur (images, archives) restent dans la liste avec
    is_binary=True : sinon le TUI Go croit que rien n'est indexé alors qu'un
    fichier l'est. Patch vide pour ne jamais exposer d'octets bruts."""
    repo_dir = tmp_path / "repo"
    _init_repo_with_base_commit(repo_dir)

    (repo_dir / "logo.png").write_bytes(b"\x89PNG\r\n\x1a\n" + b"\x00" * 50)
    (repo_dir / "archive.zip").write_bytes(b"PK\x03\x04" + b"\x00" * 50)
    _run_git(["add", "-A"], repo_dir)

    wrapper = GitWrapper(repo_dir)
    files = {f.path: f for f in wrapper.get_staged_diff()}

    for name in ("logo.png", "archive.zip"):
        assert files[name].is_binary is True
        assert files[name].status == "A"
        assert files[name].patch == ""


_PNG_BYTES_V1 = b"\x89PNG\r\n\x1a\n" + bytes(range(50))
_PNG_BYTES_V2 = b"\x89PNG\r\n\x1a\n" + bytes(range(50, 100))


def test_get_staged_image_changes_detects_addition(tmp_path):
    repo_dir = tmp_path / "repo"
    _init_repo_with_base_commit(repo_dir)

    (repo_dir / "photo.png").write_bytes(_PNG_BYTES_V1)
    _run_git(["add", "-A"], repo_dir)

    wrapper = GitWrapper(repo_dir)
    changes = wrapper.get_staged_image_changes()

    assert len(changes) == 1
    assert changes[0].path == "photo.png"
    assert changes[0].status == "A"
    assert changes[0].new_bytes == _PNG_BYTES_V1
    assert changes[0].old_bytes is None


def test_get_staged_image_changes_detects_modification(tmp_path):
    repo_dir = tmp_path / "repo"
    _init_repo_with_base_commit(repo_dir)

    photo = repo_dir / "photo.png"
    photo.write_bytes(_PNG_BYTES_V1)
    _run_git(["add", "-A"], repo_dir)
    _run_git(["commit", "-m", "ajout photo"], repo_dir)

    photo.write_bytes(_PNG_BYTES_V2)
    _run_git(["add", "-A"], repo_dir)

    wrapper = GitWrapper(repo_dir)
    changes = wrapper.get_staged_image_changes()

    assert len(changes) == 1
    assert changes[0].status == "M"
    assert changes[0].old_bytes == _PNG_BYTES_V1
    assert changes[0].new_bytes == _PNG_BYTES_V2


def test_get_staged_image_changes_detects_deletion(tmp_path):
    repo_dir = tmp_path / "repo"
    _init_repo_with_base_commit(repo_dir)

    photo = repo_dir / "photo.png"
    photo.write_bytes(_PNG_BYTES_V1)
    _run_git(["add", "-A"], repo_dir)
    _run_git(["commit", "-m", "ajout photo"], repo_dir)

    _run_git(["rm", "photo.png"], repo_dir)

    wrapper = GitWrapper(repo_dir)
    changes = wrapper.get_staged_image_changes()

    assert len(changes) == 1
    assert changes[0].status == "D"
    assert changes[0].old_bytes == _PNG_BYTES_V1
    assert changes[0].new_bytes is None


def test_get_staged_image_changes_ignores_text_and_document_files(tmp_path):
    repo_dir = tmp_path / "repo"
    _init_repo_with_base_commit(repo_dir)

    (repo_dir / "notes.txt").write_text("hello\n")
    (repo_dir / "rapport.docx").write_bytes(_make_docx_bytes("contenu"))
    _run_git(["add", "-A"], repo_dir)

    wrapper = GitWrapper(repo_dir)
    changes = wrapper.get_staged_image_changes()

    assert changes == []


_FILLER = "".join(f"# ligne neutre {i}\n" for i in range(10))
_CONFLICT_BASE = "def total(a, b):\n    return a + b\n" + _FILLER + "def salut():\n    return 'bonjour'\n"


def _make_merge_conflict(tmp_path: Path, newline: str = "\n") -> Path:
    """Dépôt réel en plein merge, avec 2 sections de conflit dans calc.py."""
    repo_dir = tmp_path / "repo"
    repo_dir.mkdir()
    _run_git(["init", "-b", "main"], repo_dir)
    _run_git(["config", "user.email", "test@example.com"], repo_dir)
    _run_git(["config", "user.name", "Test"], repo_dir)
    _run_git(["config", "core.autocrlf", "false"], repo_dir)

    def write(text: str) -> None:
        (repo_dir / "calc.py").write_bytes(text.replace("\n", newline).encode("utf-8"))

    write(_CONFLICT_BASE)
    _run_git(["add", "-A"], repo_dir)
    _run_git(["commit", "-m", "base"], repo_dir)
    _run_git(["switch", "-c", "feature"], repo_dir)
    write(_CONFLICT_BASE.replace("a + b", "round(a + b, 2)").replace("'bonjour'", "'hello'"))
    _run_git(["commit", "-am", "feature"], repo_dir)
    _run_git(["switch", "main"], repo_dir)
    write(_CONFLICT_BASE.replace("a + b", "int(a) + int(b)").replace("'bonjour'", "'salut'"))
    _run_git(["commit", "-am", "main"], repo_dir)
    subprocess.run(["git", "merge", "feature"], cwd=repo_dir, capture_output=True)
    return repo_dir


def test_build_resolved_file_content_replaces_each_section(tmp_path):
    repo_dir = _make_merge_conflict(tmp_path)
    wrapper = GitWrapper(repo_dir)
    sections = wrapper.get_conflict_files()[0].sections
    assert len(sections) == 2

    content = wrapper.build_resolved_file_content(
        "calc.py", sections, ["    return int(round(a + b, 2))", "    return 'salut hello'"]
    )

    assert content == (
        "def total(a, b):\n    return int(round(a + b, 2))\n" + _FILLER + "def salut():\n    return 'salut hello'\n"
    )
    assert "<<<<<<<" in (repo_dir / "calc.py").read_text()


def test_build_resolved_file_content_keeps_crlf_line_endings(tmp_path):
    repo_dir = _make_merge_conflict(tmp_path, newline="\r\n")
    wrapper = GitWrapper(repo_dir)
    sections = wrapper.get_conflict_files()[0].sections

    content = wrapper.build_resolved_file_content("calc.py", sections, ["    return 1", "    return 2"])

    assert content.count("\r\n") == content.count("\n")
    assert content.endswith("\r\n")


def test_build_resolved_file_content_rejects_resolution_count_mismatch(tmp_path):
    repo_dir = _make_merge_conflict(tmp_path)
    wrapper = GitWrapper(repo_dir)
    sections = wrapper.get_conflict_files()[0].sections

    with pytest.raises(GitWrapperError):
        wrapper.build_resolved_file_content("calc.py", sections, ["    return 1"])


def test_build_resolved_file_content_uses_whole_code_for_index_section():
    """Section issue de l'index (fichier sans marqueurs) : le code résolu est le fichier entier."""
    wrapper = GitWrapper.__new__(GitWrapper)
    section = ConflictSection(file_path="x.py", ours="a = 1\n", theirs="", source="index")

    assert wrapper.build_resolved_file_content("x.py", [section], ["a = 1"]) == "a = 1\n"


def test_apply_conflict_resolution_writes_and_stages(tmp_path):
    repo_dir = _make_merge_conflict(tmp_path, newline="\r\n")
    wrapper = GitWrapper(repo_dir)
    resolved = "def total(a, b):\r\n    return a\r\n"

    wrapper.apply_conflict_resolution("calc.py", resolved)

    assert (repo_dir / "calc.py").read_bytes() == resolved.encode("utf-8")
    assert wrapper.get_unmerged_paths() == []


def test_apply_conflict_resolution_rejects_leftover_markers(tmp_path):
    repo_dir = _make_merge_conflict(tmp_path)
    wrapper = GitWrapper(repo_dir)
    before = (repo_dir / "calc.py").read_bytes()

    with pytest.raises(GitWrapperError):
        wrapper.apply_conflict_resolution("calc.py", "<<<<<<< HEAD\nx\n=======\ny\n>>>>>>> feature\n")

    assert (repo_dir / "calc.py").read_bytes() == before
    assert wrapper.get_unmerged_paths() == ["calc.py"]


def test_apply_conflict_resolution_rejects_path_not_in_conflict(tmp_path):
    repo_dir = _make_merge_conflict(tmp_path)
    wrapper = GitWrapper(repo_dir)

    for path in ("README.md", "../dehors.txt"):
        with pytest.raises(GitWrapperError):
            wrapper.apply_conflict_resolution(path, "contenu")
    assert not (tmp_path / "dehors.txt").exists()


def test_parse_diff_and_docx_edge_cases():
    # _parse_diff vide, en-tête invalide, chemins sans préfixes a/ b/ et /dev/null
    assert GitWrapper._parse_diff("") == []
    assert GitWrapper._parse_diff("diff --git entete_invalide\n+ligne\n") == []
    parsed = GitWrapper._parse_diff(
        "diff --git /dev/null nouveau.txt\n+hi\n"
        "diff --git ancien.txt /dev/null\n-bye\n"
        "diff --git /dev/null /dev/null\n"
    )
    assert [p.status for p in parsed] == ["A", "D", "A"]
    assert parsed[2].path == "/dev/null"

    # DOCX avec ligne de tableau entièrement vide
    from docx import Document
    doc = Document()
    tbl = doc.add_table(rows=2, cols=2)
    tbl.rows[0].cells[0].text = "Col1"
    tbl.rows[0].cells[1].text = "Col2"
    buf = io.BytesIO()
    doc.save(buf)
    assert _extract_docx_text(buf.getvalue()) == "Col1 | Col2"


def test_staged_diff_empty_file_multiple_renamed_docs_and_git_errors(tmp_path, monkeypatch):
    repo_dir = tmp_path / "repo_edges"
    repo_dir.mkdir()
    _run_git(["init", "-b", "main"], repo_dir)
    _run_git(["config", "user.email", "t@t.fr"], repo_dir)
    _run_git(["config", "user.name", "T"], repo_dir)
    _run_git(["config", "commit.gpgsign", "false"], repo_dir)

    # Dépôt sans commit : _read_head_blob_bytes, get_recent_commits, commit() sans rien staged
    wrapper = GitWrapper(repo_dir)
    assert wrapper._read_head_blob_bytes("absent.txt") is None
    assert wrapper._read_staged_blob_bytes("absent.txt") is None
    assert wrapper.get_recent_commits() == []
    with pytest.raises(GitWrapperError, match="Aucune modification indexée"):
        wrapper.commit("chore: rien")

    # Fichier vide staged -> diff_text vide mais get_staged_file_names non vide
    (repo_dir / "vide.txt").write_text("", encoding="utf-8")
    _run_git(["add", "vide.txt"], repo_dir)
    empty_diffs = wrapper.get_staged_diff()
    assert len(empty_diffs) == 1 and empty_diffs[0].path == "vide.txt"
    sha = wrapper.commit("chore: fichier vide")
    assert sha

    # Commit racine dans get_commits_between_tags (c_start sans parent)
    commits = wrapper.get_commits_between_tags(sha, "HEAD")
    assert len(commits) == 1

    # PDF vide (texte non extractible) + 2 DOCX renommés dans un même diff
    from docx import Document
    def _docx(text: str) -> bytes:
        d = Document()
        d.add_paragraph(text)
        b = io.BytesIO()
        d.save(b)
        return b.getvalue()

    (repo_dir / "d1.docx").write_bytes(_docx("Doc 1 v1"))
    (repo_dir / "d2.docx").write_bytes(_docx("Doc 2 v1"))
    _run_git(["add", "-A"], repo_dir)
    wrapper.commit("docs: ajout deux docx")

    (repo_dir / "d1.docx").unlink()
    (repo_dir / "d2.docx").unlink()
    (repo_dir / "d1_ren.docx").write_bytes(_docx("Doc 1 v2"))
    (repo_dir / "d2_ren.docx").write_bytes(_docx("Doc 2 v2"))
    _run_git(["add", "-A"], repo_dir)

    as_json = wrapper.get_staged_diff_as_json()
    payload = wrapper.get_staged_diff_payload()
    assert len(as_json) == 2
    assert payload["summary"]["file_count"] == 2
    assert wrapper._read_head_blob_bytes("inexistant.txt") is None

    # Image vide ignorée par get_staged_image_changes
    (repo_dir / "empty.png").write_bytes(b"")
    _run_git(["add", "empty.png"], repo_dir)
    assert wrapper.get_staged_image_changes() == []

    # Erreurs git simulées
    class _FailingGit:
        def diff(self, *_a, **_k):
            raise RuntimeError("git diff failed")

    orig_git = wrapper.repo.git
    monkeypatch.setattr(wrapper.repo, "git", _FailingGit())
    assert wrapper._get_staged_rename_sources() == {}
    with pytest.raises(GitWrapperError):
        wrapper.get_staged_file_names()
    with pytest.raises(GitWrapperError):
        wrapper.get_staged_diff()
    with pytest.raises(GitWrapperError):
        wrapper.get_staged_image_changes()
    monkeypatch.setattr(wrapper.repo, "git", orig_git)

    # _get_staged_rename_sources avec une ligne malformée (non 3 colonnes / non R)
    from unittest.mock import patch as _patch
    class _WeirdRenameGit:
        def diff(self, *_a, **_k):
            return "M\tignore.txt\nR100\told.docx\tnew.docx\n"
    with _patch.object(wrapper.repo, "git", _WeirdRenameGit()):
        assert wrapper._get_staged_rename_sources() == {"new.docx": "old.docx"}

    # _try_build_document_diff quand l'extracteur renvoie vide + diff_text vide avec fichier staged
    from unittest.mock import patch as _patch
    from git_commit_release_notes_generator.models import DiffFile
    (repo_dir / "blank.pdf").write_bytes(b"fake")
    _run_git(["add", "blank.pdf"], repo_dir)
    monkeypatch.setattr(wrapper, "_read_staged_blob_bytes", lambda _p: b"")
    assert wrapper._try_build_document_diff(DiffFile("blank.pdf", "A", 0, 0, True, "")) is None

    # get_staged_diff quand diff_text est vide mais qu'un fichier est staged
    class _EmptyDiffGit:
        def diff(self, *args, **_k):
            if "--name-only" in args:
                return "vide_only.txt\n"
            return ""
    with _patch.object(wrapper.repo, "git", _EmptyDiffGit()):
        empty_only = wrapper.get_staged_diff()
        assert len(empty_only) == 1 and empty_only[0].path == "vide_only.txt"

    # get_staged_image_changes ignore une image binaire sans octets récupérables
    (repo_dir / "ghost.png").write_bytes(b"\x89PNG\r\n\x1a\n\x00\x00\x00\x00")
    _run_git(["add", "ghost.png"], repo_dir)
    with _patch.object(wrapper, "_read_staged_blob_bytes", return_value=None):
        assert wrapper.get_staged_image_changes() == []

    # get_recent_commits avec limit, tag cassé, erreur iter_commits et erreur index.commit
    assert len(wrapper.get_recent_commits(limit=1)) == 1
    class _BadTag:
        name = "broken"
        @property
        def commit(self):
            raise RuntimeError("tag broken")
    with _patch.object(type(wrapper.repo), "tags", [_BadTag()]):
        assert len(wrapper.get_recent_commits()) == 2
    with _patch.object(type(wrapper.repo), "iter_commits", side_effect=RuntimeError("iter fail")):
        with pytest.raises(GitWrapperError, match="iter fail"):
            wrapper.get_recent_commits()

    with _patch.object(type(wrapper.repo.index), "commit", side_effect=RuntimeError("commit fail")):
        with pytest.raises(GitWrapperError, match="commit fail"):
            wrapper.commit("chore: fail")


def test_build_resolved_and_apply_conflict_error_branches(tmp_path, monkeypatch):
    repo_dir = _make_merge_conflict(tmp_path)
    wrapper = GitWrapper(repo_dir)
    sections = wrapper.get_conflict_files()[0].sections

    with pytest.raises(GitWrapperError, match="Aucune section"):
        wrapper.build_resolved_file_content("calc.py", [], [])

    with pytest.raises(GitWrapperError, match="incohérentes"):
        wrapper.build_resolved_file_content(
            "x.py",
            [ConflictSection("x.py", "a", "b", source="index"), ConflictSection("x.py", "c", "d", source="index")],
            ["1", "2"],
        )

    # Fichier disparu / binaire lors de la reconstruction
    monkeypatch.setattr(wrapper, "_read_worktree_text", lambda _p: (None, True))
    with pytest.raises(GitWrapperError, match="Impossible de lire"):
        wrapper.build_resolved_file_content("calc.py", sections, ["1", "2"])
    monkeypatch.undo()

    # Fichier modifié entre détection et reconstruction (start/end hors bornes)
    out_of_bounds = [ConflictSection("calc.py", "a", "b", start_line=999, end_line=1005)]
    with pytest.raises(GitWrapperError, match="a changé"):
        wrapper.build_resolved_file_content("calc.py", out_of_bounds, ["x"])

    # Fichier sans '\n' final conserve l'absence de saut final
    (repo_dir / "noeol.py").write_bytes(b"<<<<<<< HEAD\na\n=======\nb\n>>>>>>> feat")
    s_noeol = GitWrapper._parse_conflict_sections("noeol.py", (repo_dir / "noeol.py").read_text())
    rebuilt = wrapper.build_resolved_file_content("noeol.py", s_noeol, ["c"])
    assert rebuilt == "c"

    # apply_conflict_resolution sur bare repo & erreur d'écriture
    from unittest.mock import patch as _patch
    with _patch.object(type(wrapper.repo), "working_tree_dir", None):
        with pytest.raises(GitWrapperError, match="bare"):
            wrapper.apply_conflict_resolution("calc.py", "clean\n")

    class _FailingAddGit:
        def ls_files(self, *_a, **_k):
            return "100644 sha 2\tcalc.py\x00"
        def add(self, *_a, **_k):
            raise RuntimeError("add fail")

    with _patch.object(wrapper.repo, "git", _FailingAddGit()):
        with pytest.raises(GitWrapperError, match="add fail"):
            wrapper.apply_conflict_resolution("calc.py", "clean\n")


if __name__ == "__main__":
    unittest.main()

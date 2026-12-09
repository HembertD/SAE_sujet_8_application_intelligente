"""Tests E2E complets du backend Python (`core.py` + `GitWrapper` + `mock_llm.py`).

Exécute la vraie chaîne applicative en sous-processus (`python -m
git_commit_release_notes_generator.service.core`) sur des dépôts Git réels
générés par `repo_factory.py`, avec `MOCK_AI=true` et inspection via
`MOCK_AI_TRACE_FILE` et `MOCK_AI_SCENARIO`.
"""
from __future__ import annotations

import json
import subprocess
import sys
from pathlib import Path

import pytest
from git import Repo

from git_commit_release_notes_generator import config
from test.e2e.helpers import build_mock_env, read_trace_lines
from test.e2e.repo_factory import (
    FAKE_GITHUB_TOKEN,
    FAKE_JWT_TOKEN,
    build_docx_bytes,
    build_minimal_png,
    build_pdf_bytes,
    create_conflict_repo,
    create_docx_repo,
    create_image_repo,
    create_large_text_repo,
    create_mixed_repo,
    create_pdf_repo,
    create_release_notes_repo,
    create_text_repo,
    create_zip_repo,
    init_git_repo,
)

pytestmark = pytest.mark.e2e


def _run_core_cli(
    repo_dir: Path,
    action: str,
    extra_args: list[str] | None = None,
    *,
    trace_file: Path | None = None,
    scenario: str = "normal",
    contextual: bool = False,
    app_dir: Path | None = None,
) -> dict:
    """Exécute `service.core` en sous-processus et valide le contrat JSON pur sur stdout."""
    env = build_mock_env(trace_file=trace_file, scenario=scenario, contextual=contextual)

    if app_dir is not None:
        env["GITELLIGENCE_APP_ROOT"] = str(app_dir)
    else:
        # Pointe vers un répertoire vide pour ne jamais dépendre d'un .env local
        env["GITELLIGENCE_APP_ROOT"] = str(repo_dir)

    cmd = [
        sys.executable,
        "-m",
        "git_commit_release_notes_generator.service.core",
        "--action",
        action,
        "--repo",
        str(repo_dir),
        *(extra_args or []),
    ]
    proc = subprocess.run(cmd, env=env, capture_output=True, text=True, encoding="utf-8", check=False)
    assert proc.returncode == 0, f"core.py a quitté avec {proc.returncode} (stderr={proc.stderr!r})"

    raw_stdout = proc.stdout.strip()
    assert raw_stdout, f"stdout vide pour action={action} (stderr={proc.stderr!r})"
    # Le contrat Go <-> Python exige un unique objet JSON valide sur stdout sans bruit
    return json.loads(raw_stdout)


def test_e2e_commit_text_secrets_and_apply(tmp_path: Path) -> None:
    """Cycle complet texte simple + secrets masqués + fichier vide + renommage + apply-commit."""
    repo_dir = create_text_repo(tmp_path / "repo_text", staged=True)
    trace_file = tmp_path / "trace.jsonl"

    status = _run_core_cli(repo_dir, "status", trace_file=trace_file)
    assert status["is_git_repo"] is True
    assert status["staged_count"] >= 4

    diff = _run_core_cli(repo_dir, "diff", trace_file=trace_file)
    assert diff["success"] is True
    by_path = {f["path"]: f for f in diff["files"]}
    assert "app.py" in by_path and by_path["app.py"]["status"] == "M"
    assert "secrets_config.py" in by_path
    assert by_path["secrets_config.py"]["has_secrets_masked"] is True
    assert "[REDACTED_SECRET]" in by_path["secrets_config.py"]["patch"]
    assert FAKE_GITHUB_TOKEN not in by_path["secrets_config.py"]["patch"]
    assert FAKE_JWT_TOKEN not in by_path["secrets_config.py"]["patch"]
    assert "empty_placeholder.txt" in by_path

    gen = _run_core_cli(
        repo_dir,
        "generate-commit",
        ["--feedback", "type: fix. Masquer les secrets et corriger app.py"],
        trace_file=trace_file,
        contextual=True,
    )
    assert gen["success"] is True
    assert gen["type"] == "fix"
    assert "Masquer les secrets" in gen["body"]

    traces = read_trace_lines(trace_file)
    chat_traces = [t for t in traces if t["endpoint"] == "/api/chat"]
    assert len(chat_traces) == 1
    user_blob = "\n".join(chat_traces[0]["user_contents"])
    assert "[REDACTED_SECRET]" in user_blob
    assert FAKE_GITHUB_TOKEN not in user_blob
    assert FAKE_JWT_TOKEN not in user_blob

    applied = _run_core_cli(repo_dir, "apply-commit", ["--message", gen["raw_formatted"]])
    assert applied["success"] is True
    assert applied["sha"]

    status_after = _run_core_cli(repo_dir, "status")
    assert status_after["staged_count"] == 0
    assert Repo(repo_dir).head.commit.message.startswith("fix(mock):")


def test_e2e_commit_unstaged_then_stage_all(tmp_path: Path) -> None:
    """Sans fichiers staged, generate-commit échoue puis stage-all débloque le flux."""
    repo_dir = create_text_repo(tmp_path / "repo_unstaged", staged=False)

    gen_empty = _run_core_cli(repo_dir, "generate-commit")
    assert gen_empty["success"] is False

    staged = _run_core_cli(repo_dir, "stage-all")
    assert staged["success"] is True

    gen_ok = _run_core_cli(repo_dir, "generate-commit")
    assert gen_ok["success"] is True


def test_e2e_commit_large_text_truncation_and_num_ctx(tmp_path: Path) -> None:
    """Beaucoup de texte (> max_chars + multi-fichiers) déclenche la troncature sans casser le JSON."""
    repo_dir = create_large_text_repo(tmp_path / "repo_large", char_count=22_000, extra_files=12)
    trace_file = tmp_path / "trace_large.jsonl"

    diff = _run_core_cli(repo_dir, "diff", trace_file=trace_file)
    assert diff["success"] is True
    assert diff["staged_count"] == 13
    by_path = {f["path"]: f for f in diff["files"]}
    assert "[DIFF TRUNCATED: TROP VOLUMINEUX]" in by_path["src/huge_module.py"]["patch"]

    gen = _run_core_cli(repo_dir, "generate-commit", trace_file=trace_file, contextual=True)
    assert gen["success"] is True

    chat_traces = [t for t in read_trace_lines(trace_file) if t["endpoint"] == "/api/chat"]
    assert len(chat_traces) == 1
    assert chat_traces[0]["num_ctx"] == config.OLLAMA_NUM_CTX
    assert any("DIFF TRUNCATED" in c for c in chat_traces[0]["user_contents"])

    applied = _run_core_cli(repo_dir, "apply-commit", ["--message", gen["raw_formatted"]])
    assert applied["success"] is True


@pytest.mark.parametrize("mode", ["add", "modify", "rename", "corrupt"])
def test_e2e_commit_pdf_variants(tmp_path: Path, mode: str) -> None:
    """PDF multi-pages (ajout, modif, renommage) extraits en texte ; PDF corrompu replié en binaire."""
    repo_dir = create_pdf_repo(tmp_path / f"repo_pdf_{mode}", mode=mode)
    trace_file = tmp_path / f"trace_pdf_{mode}.jsonl"

    diff = _run_core_cli(repo_dir, "diff")
    assert diff["success"] is True
    assert len(diff["files"]) == 1
    pdf_file = diff["files"][0]

    if mode == "corrupt":
        assert pdf_file["binary"] is True
        assert pdf_file["patch"] == ""
    else:
        assert pdf_file["binary"] is False
        assert pdf_file["added"] > 0

    gen = _run_core_cli(repo_dir, "generate-commit", trace_file=trace_file, contextual=True)
    assert gen["success"] is True

    chat_traces = [t for t in read_trace_lines(trace_file) if t["endpoint"] == "/api/chat"]
    assert len(chat_traces) == 1
    user_blob = "\n".join(chat_traces[0]["user_contents"])
    if mode == "add":
        assert "Cahier des charges Gitelligence" in user_blob
        assert "Playwright" in user_blob
    elif mode == "modify":
        assert "Module CLI uniquement" in user_blob
        assert "interface graphique Wails" in user_blob
    elif mode == "rename":
        assert "Contenu conserve lors du renommage" in user_blob
        assert "Nouveau chapitre Playwright CI" in user_blob

    applied = _run_core_cli(repo_dir, "apply-commit", ["--message", gen["raw_formatted"]])
    assert applied["success"] is True


@pytest.mark.parametrize("mode", ["add", "modify", "rename"])
def test_e2e_commit_docx_variants(tmp_path: Path, mode: str) -> None:
    """DOCX (paragraphes + tableaux) extraits en diff textuel pour add/modify/rename."""
    repo_dir = create_docx_repo(tmp_path / f"repo_docx_{mode}", mode=mode)
    trace_file = tmp_path / f"trace_docx_{mode}.jsonl"

    diff = _run_core_cli(repo_dir, "diff")
    assert diff["success"] is True
    assert diff["files"][0]["binary"] is False

    gen = _run_core_cli(repo_dir, "generate-commit", trace_file=trace_file)
    assert gen["success"] is True

    chat_traces = [t for t in read_trace_lines(trace_file) if t["endpoint"] == "/api/chat"]
    assert len(chat_traces) == 1
    user_blob = "\n".join(chat_traces[0]["user_contents"])
    if mode == "add":
        assert "Architecture logicielle Gitelligence" in user_blob
        assert "CLI | Go | Interface TUI" in user_blob
    elif mode == "modify":
        assert "Playwright | Planifie" in user_blob
    elif mode == "rename":
        assert "CI | Active" in user_blob

    applied = _run_core_cli(repo_dir, "apply-commit", ["--message", gen["raw_formatted"]])
    assert applied["success"] is True


@pytest.mark.parametrize(
    ("mode", "expected_images", "expected_marker"),
    [
        ("add", 1, "[mock] Nouvelle image assets/logo.png"),
        ("modify", 2, "[mock] Changement visuel détecté dans assets/logo.png"),
        ("delete", 1, "[mock] Nouvelle image assets/obsolete.png"),
    ],
)
def test_e2e_commit_image_vision_flow(
    tmp_path: Path,
    mode: str,
    expected_images: int,
    expected_marker: str,
) -> None:
    """Image PNG (ajout, modif avant/après, suppression) déclenche l'appel vision puis commit."""
    repo_dir = create_image_repo(tmp_path / f"repo_img_{mode}", mode=mode)
    trace_file = tmp_path / f"trace_img_{mode}.jsonl"

    diff = _run_core_cli(repo_dir, "diff")
    assert diff["success"] is True
    assert diff["files"][0]["binary"] is True
    assert diff["files"][0]["patch"] == ""

    gen = _run_core_cli(repo_dir, "generate-commit", trace_file=trace_file)
    assert gen["success"] is True

    chat_traces = [t for t in read_trace_lines(trace_file) if t["endpoint"] == "/api/chat"]
    assert len(chat_traces) == 2

    vision_call, commit_call = chat_traces
    assert vision_call["schema_keys"] == ["description"]
    assert vision_call["has_images"] is True
    assert vision_call["image_count"] == expected_images

    assert commit_call["schema_keys"] == ["body", "scope", "subject", "type"]
    assert commit_call["has_images"] is False
    commit_prompt = "\n".join(commit_call["user_contents"])
    assert "[Analyse visuelle]" in commit_prompt
    assert expected_marker in commit_prompt


def test_e2e_commit_zip_binary_only(tmp_path: Path) -> None:
    """Archive .zip traitée en binaire opaque sans appel vision ni octets bruts."""
    repo_dir = create_zip_repo(tmp_path / "repo_zip")
    trace_file = tmp_path / "trace_zip.jsonl"

    diff = _run_core_cli(repo_dir, "diff")
    assert diff["success"] is True
    assert diff["files"][0]["path"] == "archives/sauvegarde.zip"
    assert diff["files"][0]["binary"] is True
    assert diff["files"][0]["patch"] == ""

    gen = _run_core_cli(repo_dir, "generate-commit", trace_file=trace_file)
    assert gen["success"] is True

    chat_traces = [t for t in read_trace_lines(trace_file) if t["endpoint"] == "/api/chat"]
    assert len(chat_traces) == 1
    assert chat_traces[0]["schema_keys"] == ["body", "scope", "subject", "type"]


def test_e2e_commit_mixed_all_types(tmp_path: Path) -> None:
    """Commit mixte : code + secret + gros texte + PDF + DOCX + PNG + ZIP simultanément."""
    repo_dir = create_mixed_repo(tmp_path / "repo_mixed")
    trace_file = tmp_path / "trace_mixed.jsonl"

    gen = _run_core_cli(repo_dir, "generate-commit", trace_file=trace_file, contextual=True)
    assert gen["success"] is True

    chat_traces = [t for t in read_trace_lines(trace_file) if t["endpoint"] == "/api/chat"]
    assert len(chat_traces) == 2  # 1 vision pour assets/capture.png + 1 commit
    commit_prompt = "\n".join(chat_traces[1]["user_contents"])
    assert "[REDACTED_SECRET]" in commit_prompt
    assert "DIFF TRUNCATED" in commit_prompt
    assert "Specification mixte PDF" in commit_prompt
    assert "Guide utilisateur Word" in commit_prompt
    assert "[Analyse visuelle]" in commit_prompt
    assert "archives/bundle.zip" in commit_prompt

    applied = _run_core_cli(repo_dir, "apply-commit", ["--message", gen["raw_formatted"]])
    assert applied["success"] is True


@pytest.mark.parametrize("style", ["merge", "diff3"])
def test_e2e_conflicts_list_resolve_and_apply(tmp_path: Path, style: str) -> None:
    """Conflits merge / diff3 : détection, proposition LLM tracée (sans écriture), puis application."""
    repo_dir = create_conflict_repo(tmp_path / f"repo_conflict_{style}", style=style)
    trace_file = tmp_path / f"trace_conflict_{style}.jsonl"

    listed = _run_core_cli(repo_dir, "list-conflicts")
    assert listed["success"] is True
    assert listed["in_progress"] is True
    assert listed["operation"] == "merge"
    assert len(listed["conflicts"]) == 1
    conflict = listed["conflicts"][0]
    assert conflict["path"] == "calcul.py"
    assert conflict["resolution_supported"] is True

    before_disk = (repo_dir / "calcul.py").read_text(encoding="utf-8")
    assert "<<<<<<<" in before_disk

    resolved = _run_core_cli(
        repo_dir,
        "resolve-conflict",
        ["--file", "calcul.py"],
        trace_file=trace_file,
    )
    assert resolved["success"] is True
    assert "<<<<<<<" not in resolved["resolved_full_content"]
    assert "return x + 42" in resolved["resolved_full_content"]
    # resolve-conflict ne doit jamais écrire sur disque avant validation humaine
    assert (repo_dir / "calcul.py").read_text(encoding="utf-8") == before_disk

    chat_traces = [t for t in read_trace_lines(trace_file) if t["endpoint"] == "/api/chat"]
    assert len(chat_traces) == 1
    conflict_prompt = "\n".join(chat_traces[0]["user_contents"])
    assert "return x + 42" in conflict_prompt
    assert "return x * 10" in conflict_prompt
    if style == "diff3":
        assert "return x + 1" in conflict_prompt

    resolved_file = tmp_path / f"resolved_{style}.py"
    resolved_file.write_text(resolved["resolved_full_content"], encoding="utf-8")
    applied = _run_core_cli(
        repo_dir,
        "apply-conflict",
        ["--file", "calcul.py", "--resolved-content-file", str(resolved_file)],
    )
    assert applied["success"] is True
    assert "<<<<<<<" not in (repo_dir / "calcul.py").read_text(encoding="utf-8")

    # Plus aucun conflit en suspens
    listed_after = _run_core_cli(repo_dir, "list-conflicts")
    assert listed_after["conflicts"] == []


def test_e2e_conflicts_binary_and_errors(tmp_path: Path) -> None:
    """Conflit binaire et paramètres invalides refusés proprement sans appel LLM."""
    repo_dir = create_conflict_repo(tmp_path / "repo_conflict_bin", style="binary")
    trace_file = tmp_path / "trace_conflict_bin.jsonl"

    listed = _run_core_cli(repo_dir, "list-conflicts")
    assert listed["success"] is True
    assert listed["conflicts"][0]["is_binary"] is True
    assert listed["conflicts"][0]["resolution_supported"] is False

    res_bin = _run_core_cli(
        repo_dir,
        "resolve-conflict",
        ["--file", "assets/banner.png"],
        trace_file=trace_file,
    )
    assert res_bin["success"] is False
    assert read_trace_lines(trace_file) == []

    res_unknown = _run_core_cli(repo_dir, "resolve-conflict", ["--file", "absent.py"])
    assert res_unknown["success"] is False


def test_e2e_chained_commits_into_release_notes(tmp_path: Path) -> None:
    """Scénario chaîné complet : texte -> gros texte -> PDF -> DOCX -> image -> release notes."""
    repo_dir = tmp_path / "repo_chained"
    repo = init_git_repo(repo_dir)
    trace_file = tmp_path / "trace_chained.jsonl"

    steps: list[tuple[str, dict[str, str | bytes], str | None]] = [
        ("texte", {"src/app.py": "def hello():\n    return 'bonjour'\n"}, "v0.1.0"),
        (
            "gros_texte",
            {"src/big.py": "\n".join(f"VAR_{i} = {i}" for i in range(450)) + "\n"},
            None,
        ),
        (
            "pdf",
            {"docs/manuel.pdf": build_pdf_bytes(["Manuel utilisateur\nChapitre 1 : installation"])},
            None,
        ),
        (
            "docx",
            {
                "docs/specs.docx": build_docx_bytes(
                    ["Spécifications fonctionnelles"],
                    [["Fonction", "Etat"], ["Release notes", "OK"]],
                )
            },
            None,
        ),
        ("image", {"assets/schema.png": build_minimal_png(8, 8, (120, 40, 200))}, "v0.2.0"),
    ]

    for label, files, tag_after in steps:
        for rel, content in files.items():
            target = repo_dir / rel
            target.parent.mkdir(parents=True, exist_ok=True)
            if isinstance(content, bytes):
                target.write_bytes(content)
            else:
                target.write_text(content, encoding="utf-8")

        assert _run_core_cli(repo_dir, "stage-all")["success"] is True
        gen = _run_core_cli(
            repo_dir,
            "generate-commit",
            ["--feedback", f"étape {label}"],
            trace_file=trace_file,
            contextual=True,
        )
        assert gen["success"] is True
        applied = _run_core_cli(repo_dir, "apply-commit", ["--message", gen["raw_formatted"]])
        assert applied["success"] is True
        if tag_after:
            repo.create_tag(tag_after)

    commits_resp = _run_core_cli(repo_dir, "commits", ["--limit", "0"])
    assert commits_resp["success"] is True
    assert len(commits_resp["commits"]) == 6  # init + 5 étapes

    rn_tags = _run_core_cli(
        repo_dir,
        "release-notes",
        ["--from", "v0.1.0", "--to", "v0.2.0"],
        trace_file=trace_file,
        contextual=True,
    )
    assert rn_tags["success"] is True
    assert rn_tags["commit_count"] == 4
    assert "big.py" in rn_tags["markdown"]
    assert "manuel.pdf" in rn_tags["markdown"]
    assert "specs.docx" in rn_tags["markdown"]
    assert "schema.png" in rn_tags["markdown"]

    # Même intervalle exprimé par SHA (bornes inclusives pour un SHA de départ)
    head_sha = commits_resp["commits"][0]["sha"]
    v010_sha = next(c["sha"] for c in commits_resp["commits"] if c["tag"] == "v0.1.0")
    rn_sha = _run_core_cli(
        repo_dir,
        "release-notes",
        ["--from", v010_sha, "--to", head_sha],
        contextual=True,
    )
    assert rn_sha["success"] is True
    assert rn_sha["commit_count"] == 5
    assert "app.py" in rn_sha["markdown"]


def test_e2e_release_notes_massive_history_and_edge_cases(tmp_path: Path) -> None:
    """Historique massif (110 commits avec longs messages) + plage vide + tags invalides."""
    repo_dir = create_release_notes_repo(
        tmp_path / "repo_rn_big",
        commit_count=110,
        with_tags=True,
        long_messages=True,
    )
    trace_file = tmp_path / "trace_rn_big.jsonl"

    rn_all = _run_core_cli(
        repo_dir,
        "release-notes",
        ["--from", "v0.1.0", "--to", "v0.3.0"],
        trace_file=trace_file,
        contextual=True,
    )
    assert rn_all["success"] is True
    assert rn_all["commit_count"] == 110
    assert "étape automatisée numéro 110" in rn_all["markdown"]

    rn_traces = [t for t in read_trace_lines(trace_file) if t["endpoint"] == "/api/chat"]
    assert len(rn_traces) == 1
    assert rn_traces[0]["num_ctx"] == config.OLLAMA_NUM_CTX

    # Plage vide (même tag)
    rn_empty = _run_core_cli(repo_dir, "release-notes", ["--from", "v0.3.0", "--to", "v0.3.0"])
    assert rn_empty["success"] is True
    assert rn_empty["commit_count"] == 0

    # Tag inexistant
    rn_invalid = _run_core_cli(repo_dir, "release-notes", ["--from", "tag-inexistant", "--to", "HEAD"])
    assert rn_invalid["success"] is False


@pytest.mark.parametrize(
    ("scenario", "expected_commit_ok", "expected_rn_ok", "expected_chat_calls"),
    [
        ("unreachable", False, False, 0),
        ("model_missing", False, False, 0),
        ("http_500", False, False, 2),
        ("malformed_once", True, True, 4),  # 2 pour commit (1 + retry) + 2 pour release-notes
        ("invalid_schema_once", True, True, 4),
        ("malformed_always", False, False, 4),
        ("incomplete_done", False, False, 2),
    ],
)
def test_e2e_error_and_retry_scenarios_subprocess(
    tmp_path: Path,
    scenario: str,
    expected_commit_ok: bool,
    expected_rn_ok: bool,
    expected_chat_calls: int,
) -> None:
    """Vérifie en sous-processus tous les scénarios de panne/retry de MOCK_AI_SCENARIO."""
    repo_dir = create_release_notes_repo(tmp_path / f"repo_err_{scenario}", commit_count=3)
    # Ajoute un fichier staged pour pouvoir aussi tester generate-commit
    (repo_dir / "change.py").write_text("x = 1\n", encoding="utf-8")
    Repo(repo_dir).index.add(["change.py"])
    trace_file = tmp_path / f"trace_err_{scenario}.jsonl"

    gen = _run_core_cli(repo_dir, "generate-commit", trace_file=trace_file, scenario=scenario)
    assert gen["success"] is expected_commit_ok

    rn = _run_core_cli(
        repo_dir,
        "release-notes",
        ["--from", "v0.1.0", "--to", "v0.3.0"],
        trace_file=trace_file,
        scenario=scenario,
    )
    assert rn["success"] is expected_rn_ok

    chat_traces = [t for t in read_trace_lines(trace_file) if t["endpoint"] == "/api/chat"]
    assert len(chat_traces) == expected_chat_calls

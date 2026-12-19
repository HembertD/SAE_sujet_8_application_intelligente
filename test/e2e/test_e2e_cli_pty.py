"""Tests E2E du vrai binaire CLI Go (`git-generator`) piloté dans un pseudo-terminal (PTY).

Compile le binaire Go réel depuis `src/cli` et utilise `pexpect` pour simuler
les frappes clavier d'un utilisateur sur tous les menus et boutons du TUI :
- garde `--dev` ;
- menu `[1]` Commit (stage-all auto, diff, feedback `[R]`, type forcé `[T]`, édition `[M]`, validation `[V]`, annulation `[A]`) sur texte/secrets, gros texte, PDF, DOCX, image PNG et archive ZIP ;
- menu `[2]` Release Notes (navigation clavier dans `SelectCommit` en mode raw `stty`, génération et sauvegarde `[S]` dans `release-notes/*.md`) ;
- menu `[6]` Configuration (ping `[T]`, choix du modèle `[L]`, check Python `[P]`, sauvegarde `.env` `[M]` dans un `--app-dir` isolé) ;
- menu `[3]` Conflits sur un vrai merge en conflit (proposition IA `[I]`, validation `[V]`, fin du merge `[F]`, version entrante `[T]`, annulation `[X]`) ;
- gestion d'erreurs CLI (`MOCK_AI_SCENARIO=unreachable` et `malformed_once`).
"""
from __future__ import annotations

import os
import shutil
import signal
import subprocess
import sys
import time
from pathlib import Path

import pexpect
import pytest
from git import Repo

from test.e2e.helpers import ROOT, build_mock_env, read_trace_lines
from test.e2e.repo_factory import (
    build_minimal_png,
    build_pdf_bytes,
    create_conflict_repo,
    create_mixed_repo,
    create_release_notes_repo,
    create_text_repo,
    init_git_repo,
)

pytestmark = [
    pytest.mark.e2e,
    pytest.mark.skipif(
        not hasattr(pexpect, "spawn"),
        reason="pexpect.spawn indisponible (pas de PTY POSIX, ex: Windows) : tests PTY exécutés en CI Linux",
    ),
]

CLI_SRC_DIR = ROOT / "src" / "cli"


@pytest.fixture(scope="session")
def cli_binary(tmp_path_factory: pytest.TempPathFactory) -> Path:
    """Compile le binaire réel `git-generator` une seule fois pour la session E2E."""
    if shutil.which("go") is None:
        pytest.skip("Compilateur Go absent : tests E2E CLI PTY ignorés.")

    bin_dir = tmp_path_factory.mktemp("cli_bin")
    bin_path = bin_dir / ("git-generator.exe" if os.name == "nt" else "git-generator")
    build_cmd = ["go", "build"]
    go_cover_dir = os.environ.get("GOCOVERDIR", "").strip()
    if go_cover_dir:
        Path(go_cover_dir).mkdir(parents=True, exist_ok=True)
        build_cmd.append("-cover")
    build_cmd.extend(["-o", str(bin_path), "."])
    proc = subprocess.run(
        build_cmd,
        cwd=CLI_SRC_DIR,
        capture_output=True,
        text=True,
        encoding="utf-8",
        check=False,
    )
    assert proc.returncode == 0, f"Échec compilation CLI Go : {proc.stderr}"
    return bin_path


def _make_isolated_app_dir(base_dir: Path) -> Path:
    """Crée un `--app-dir` temporaire avec `.env` isolé pour ne jamais toucher au dépôt principal."""
    app_dir = base_dir / "app_root"
    app_dir.mkdir(parents=True, exist_ok=True)
    (app_dir / ".env").write_text(
        "\n".join([
            "OLLAMA_BASE_URL=http://localhost:11434",
            "OLLAMA_MODEL=gemma4:26b",
            "OLLAMA_TIMEOUT_S=30",
            "MOCK_INTERFACE=false",
            "MOCK_AI=true",
            "USE_DOCKER_LLM=false",
            "ENABLE_NOTIFICATIONS=false",
            f"PYTHON_BIN={sys.executable}",
        ]) + "\n",
        encoding="utf-8",
    )
    return app_dir


def _spawn_cli(
    cli_binary: Path,
    repo_dir: Path,
    app_dir: Path,
    *,
    extra_cli_args: list[str] | None = None,
    trace_file: Path | None = None,
    scenario: str = "normal",
    contextual: bool = False,
    classic: bool = True,
) -> pexpect.spawn:
    """Lance `./git-generator` dans un pseudo-terminal interactif."""
    env = build_mock_env(trace_file=trace_file, scenario=scenario, contextual=contextual)
    # Term standard pour éviter les surprises de séquences ANSI
    env["TERM"] = "xterm-256color"
    if classic:
        env["GITELLIGENCE_CLASSIC_CLI"] = "1"
    else:
        env.pop("GITELLIGENCE_CLASSIC_CLI", None)

    args = [
        "--dev",
        "--mockIA",
        "--repo",
        str(repo_dir),
        "--app-dir",
        str(app_dir),
        "--python-bin",
        sys.executable,
        *(extra_cli_args or []),
    ]
    return pexpect.spawn(
        str(cli_binary),
        args,
        cwd=str(ROOT),
        env=env,
        encoding="utf-8",
        timeout=25,
        dimensions=(40, 120),
    )


def test_cli_refuses_mock_flags_without_dev(cli_binary: Path, tmp_path: Path) -> None:
    """Le binaire doit refuser `--mockIA` sans `--dev` avec code de sortie 1."""
    repo_dir = create_text_repo(tmp_path / "repo_nodev", staged=True)
    app_dir = _make_isolated_app_dir(tmp_path)
    proc = subprocess.run(
        [str(cli_binary), "--mockIA", "--repo", str(repo_dir), "--app-dir", str(app_dir)],
        cwd=ROOT,
        capture_output=True,
        text=True,
        encoding="utf-8",
        check=False,
    )
    assert proc.returncode == 1
    assert "Mode Développeur Requis" in proc.stdout or "--dev" in proc.stdout


def test_cli_pty_commit_full_interactions_unstaged_to_apply(cli_binary: Path, tmp_path: Path) -> None:
    """Pilote le TUI sur `[1]` : stage-all auto, [R] feedback, [T] type forcé, [M] édition, [V] commit."""
    repo_dir = create_text_repo(tmp_path / "repo_tui_commit", staged=False)
    app_dir = _make_isolated_app_dir(tmp_path)
    trace_file = tmp_path / "trace_tui_commit.jsonl"

    child = _spawn_cli(cli_binary, repo_dir, app_dir, trace_file=trace_file, contextual=True)
    try:
        child.expect("Menu Principal")
        child.send("1\r")

        # Aucun fichier staged -> propose git add -A
        child.expect(r"Voulez-vous indexer automatiquement")
        child.send("o\r")

        # Tableau + proposition initiale -> on teste [R] feedback
        child.expect("Actions sur le Commit")
        child.send("R\r")
        child.expect("Donnez votre consigne")
        child.send("Précise le nettoyage des secrets\r")

        # Puis [T] imposer type (2 = fix) + consigne vide
        child.expect("Actions sur le Commit")
        child.send("T\r")
        child.expect("Imposer un type Conventional Commit")
        child.send("2\r")
        child.expect("Consigne additionnelle")
        child.send("\r")

        # Puis [M] modification manuelle
        child.expect("Actions sur le Commit")
        child.send("M\r")
        child.expect(r"Type.*\[")
        child.send("refactor\r")
        child.expect(r"Scope.*\[")
        child.send("e2e\r")
        child.expect(r"Sujet.*\[")
        child.send("validation manuelle via pty\r")
        child.expect(r"Description / Body.*\[")
        child.send("Corps édité interactivement\r")

        # Enfin [V] valider et commiter (sans push)
        child.expect("Actions sur le Commit")
        child.send("V\r")
        child.expect("Commit créé avec succès")
        child.expect(r"git push.*\[o/N\]")
        child.send("n\r")
        child.expect("Appuyez sur Entrée pour continuer")
        child.send("\r")

        # Quitter proprement avec [7]
        child.expect("Menu Principal")
        child.send("7\r")
        child.expect(pexpect.EOF)
    finally:
        child.close()

    assert child.exitstatus == 0
    head_msg = Repo(repo_dir).head.commit.message
    assert head_msg.startswith("refactor(e2e): validation manuelle via pty")
    assert "Corps édité interactivement" in head_msg

    # Vérifie que le vrai binaire a déclenché les 3 générations (initiale, R, T)
    chat_traces = [t for t in read_trace_lines(trace_file) if t["endpoint"] == "/api/chat"]
    assert len(chat_traces) == 3
    assert any("[REDACTED_SECRET]" in "\n".join(t["user_contents"]) for t in chat_traces)


def test_cli_pty_commit_mixed_pdf_docx_image_large_zip_and_cancel(cli_binary: Path, tmp_path: Path) -> None:
    """Pilote `[1]` sur un dépôt mixte (PDF+DOCX+PNG+gros texte+ZIP+secret) puis annule avec [A]."""
    repo_dir = create_mixed_repo(tmp_path / "repo_tui_mixed", staged=True)
    app_dir = _make_isolated_app_dir(tmp_path)
    trace_file = tmp_path / "trace_tui_mixed.jsonl"
    initial_sha = Repo(repo_dir).head.commit.hexsha

    child = _spawn_cli(cli_binary, repo_dir, app_dir, trace_file=trace_file, contextual=True)
    try:
        child.expect("Menu Principal")
        child.send("1\r")

        child.expect("Actions sur le Commit")
        child.send("A\r")
        child.expect("Opération abandonnée")
        child.expect("Appuyez sur Entrée pour continuer")
        child.send("\r")

        child.expect("Menu Principal")
        child.send("q\r")
        child.expect(pexpect.EOF)
    finally:
        child.close()

    assert child.exitstatus == 0
    # [A] ne doit créer aucun commit
    assert Repo(repo_dir).head.commit.hexsha == initial_sha

    chat_traces = [t for t in read_trace_lines(trace_file) if t["endpoint"] == "/api/chat"]
    assert len(chat_traces) == 2  # vision + commit
    assert chat_traces[0]["has_images"] is True
    commit_prompt = "\n".join(chat_traces[1]["user_contents"])
    assert "Specification mixte PDF" in commit_prompt
    assert "Guide utilisateur Word" in commit_prompt
    assert "DIFF TRUNCATED" in commit_prompt
    assert "[REDACTED_SECRET]" in commit_prompt


def test_cli_pty_release_notes_select_commit_and_save_file(cli_binary: Path, tmp_path: Path) -> None:
    """Pilote `[2]` avec navigation clavier PTY dans `SelectCommit` et sauvegarde `[S]` sur disque."""
    repo_dir = create_release_notes_repo(
        tmp_path / "repo_tui_rn",
        commit_count=5,
        with_tags=True,
        special_tag_chars=True,  # tags avec '/' type release/0.1.0 -> normalisés en '-'
    )
    app_dir = _make_isolated_app_dir(tmp_path)
    trace_file = tmp_path / "trace_tui_rn.jsonl"

    child = _spawn_cli(cli_binary, repo_dir, app_dir, trace_file=trace_file, contextual=True)
    try:
        child.expect("Menu Principal")
        child.send("2\r")

        # Sélecteur 1 : commit de DÉPART (on descend jusqu'au commit le plus ancien via 'G')
        child.expect("Sélection du commit de DÉPART")
        child.send("G")
        child.send("\r")

        # Sélecteur 2 : commit d'ARRIVÉE (on garde HEAD par défaut)
        child.expect("Sélection du commit d'ARRIVÉE")
        child.send("\r")

        # Sauvegarde [S]
        child.expect("Actions Release Notes")
        child.send("S\r")
        child.expect("Release notes enregistrées dans")
        child.expect("Appuyez sur Entrée pour continuer")
        child.send("\r")

        child.expect("Menu Principal")
        child.send("7\r")
        child.expect(pexpect.EOF)
    finally:
        child.close()

    assert child.exitstatus == 0
    rn_dir = repo_dir / "release-notes"
    saved_files = list(rn_dir.glob("*.md"))
    assert len(saved_files) == 1
    content = saved_files[0].read_text(encoding="utf-8")
    assert "Release Notes" in content
    assert "étape automatisée numéro 5" in content

    chat_traces = [t for t in read_trace_lines(trace_file) if t["endpoint"] == "/api/chat"]
    assert len(chat_traces) == 1
    assert chat_traces[0]["schema_keys"] == ["markdown"]


def test_cli_pty_config_ping_python_check_and_save_env(cli_binary: Path, tmp_path: Path) -> None:
    """Pilote `[6]` Configuration : `[T]` Ping Ollama, `[P]` Vérif Python, `[M]` Sauvegarde `.env`."""
    repo_dir = create_text_repo(tmp_path / "repo_tui_cfg", staged=True)
    app_dir = _make_isolated_app_dir(tmp_path)

    child = _spawn_cli(cli_binary, repo_dir, app_dir)
    try:
        child.expect("Menu Principal")
        child.send("6\r")

        # [T] Ping Ollama mocké
        child.expect("Actions de Configuration")
        child.send("T\r")
        child.expect("Connexion réussie")
        child.expect("gemma4:26b")
        child.expect("Appuyez sur Entrée pour continuer")
        child.send("\r")

        # [P] Vérification Python
        child.expect("Actions de Configuration")
        child.send("P\r")
        child.expect("Environnement Python opérationnel")
        child.expect("Appuyez sur Entrée pour continuer")
        child.send("\r")

        # [M] Modification de paramètres (changement du modèle, le reste par défaut)
        child.expect("Actions de Configuration")
        child.send("M\r")
        child.expect(r"URL Serveur.*\[")
        child.send("\r")
        child.expect(r"Modèle.*\[")
        child.send("gemma4:12b\r")
        child.expect(r"Timeout \(s\).*\[")
        child.send("\r")
        child.expect(r"Notifications IA")
        child.send("\r")
        child.expect(r"Interpréteur Python")
        child.send("\r")
        child.expect(r"Mock Interface")
        child.send("\r")
        child.expect(r"Mock IA")
        child.send("\r")
        child.expect(r"LLM via Docker")
        child.send("\r")
        child.expect(r"Arrêter le conteneur Ollama si actif")
        child.send("n\r")
        child.expect("Appuyez sur Entrée pour continuer")
        child.send("\r")

        # [R] Retour au menu puis [7] Quitter
        child.expect("Actions de Configuration")
        child.send("R\r")
        child.expect("Menu Principal")
        child.send("7\r")
        child.expect(pexpect.EOF)
    finally:
        child.close()

    assert child.exitstatus == 0
    env_content = (app_dir / ".env").read_text(encoding="utf-8")
    assert "OLLAMA_MODEL=gemma4:12b" in env_content


def test_cli_pty_config_choose_model_from_server_list(cli_binary: Path, tmp_path: Path) -> None:
    """Pilote `[6]` Configuration > `[L]` : liste des modèles du serveur, puis choix enregistré dans le `.env`.

    Le backend Python réel interroge `/api/tags` (transport simulé par `MOCK_AI`) :
    la liste affichée vient donc bien du serveur, pas du client Go.
    """
    repo_dir = create_text_repo(tmp_path / "repo_tui_models", staged=True)
    app_dir = _make_isolated_app_dir(tmp_path)
    trace_file = tmp_path / "trace_models.jsonl"

    child = _spawn_cli(cli_binary, repo_dir, app_dir, trace_file=trace_file)
    try:
        child.expect("Menu Principal")
        child.send("6\r")

        # [L] Liste des modèles installés : le modèle courant est signalé
        child.expect("Actions de Configuration")
        child.send("L\r")
        child.expect("Modèles IA disponibles sur")
        child.expect("gemma4:26b")
        child.expect(r"\(actuel\)")
        child.expect("mistral:latest")

        # Numéro hors liste : refusé, la question est reposée
        child.expect(r"Modèle à utiliser \(numéro ou nom, 0 pour annuler\)")
        child.send("99\r")
        child.expect("Numéro invalide")

        # Nom sans le tag :latest : retrouvé et enregistré
        child.expect(r"Modèle à utiliser")
        child.send("mistral\r")
        child.expect(r"Modèle mistral:latest enregistré dans le \.env")
        child.expect(r"Effort / Réflexion")
        child.send("\r")
        child.expect("Appuyez sur Entrée pour continuer")
        child.send("\r")

        # Le nouvel écran Configuration affiche le modèle choisi
        child.expect("mistral:latest")
        child.expect("Actions de Configuration")
        child.send("R\r")
        child.expect("Menu Principal")
        child.send("7\r")
        child.expect(pexpect.EOF)
    finally:
        child.close()

    assert child.exitstatus == 0
    env_content = (app_dir / ".env").read_text(encoding="utf-8")
    assert "OLLAMA_MODEL=mistral:latest" in env_content
    assert "OLLAMA_MODEL=gemma4:26b" not in env_content
    # Les autres réglages sont conservés
    assert "OLLAMA_BASE_URL=http://localhost:11434" in env_content
    assert "OLLAMA_TIMEOUT_S=30" in env_content
    # La liste vient bien du backend Python (GET /api/tags), sans appel au LLM
    traces = read_trace_lines(trace_file)
    assert any(t["endpoint"] == "/api/tags" and t["method"] == "GET" for t in traces)
    assert not any(t["endpoint"] == "/api/chat" for t in traces)


def test_cli_pty_config_api_key_masked_echo(cli_binary: Path, tmp_path: Path) -> None:
    """Pilote `[6]` Configuration > `[F]` > `[2]` Par clé API dans un vrai PTY et vérifie que la clé n'est jamais affichée en clair."""
    repo_dir = create_text_repo(tmp_path / "repo_tui_apikey", staged=True)
    app_dir = _make_isolated_app_dir(tmp_path)
    secret_key = "sk-ant-pty-secret-never-echo-987654"
    chunks: list[str] = []

    child = _spawn_cli(cli_binary, repo_dir, app_dir)
    try:
        child.expect("Menu Principal")
        chunks.append(child.before or "")
        child.send("6\r")

        child.expect("Actions de Configuration")
        chunks.append(child.before or "")
        child.send("F\r")

        child.expect(r"Mode \(1/2 ou 0 pour annuler\)")
        chunks.append(child.before or "")
        child.send("2\r")

        child.expect(r"Collez votre clé API")
        chunks.append(child.before or "")
        child.send(f"{secret_key}\r")

        child.expect("Fournisseur détecté automatiquement : Anthropic")
        chunks.append(child.before or "")
        child.expect("Confidentialité : vos diffs")
        chunks.append(child.before or "")
        child.expect(r"Modèle \[")
        chunks.append(child.before or "")
        child.send("\r")

        child.expect(r"Effort / Réflexion")
        chunks.append(child.before or "")
        child.send("\r")

        child.expect("Appuyez sur Entrée pour continuer")
        chunks.append(child.before or "")
        child.send("\r")

        child.expect("Actions de Configuration")
        chunks.append(child.before or "")
        child.send("R\r")
        child.expect("Menu Principal")
        chunks.append(child.before or "")
        child.send("7\r")
        child.expect(pexpect.EOF)
        chunks.append(child.before or "")
    finally:
        child.close()

    assert child.exitstatus == 0
    full_output = "".join(chunks)
    assert secret_key not in full_output, "La clé API ne doit jamais apparaître en clair dans la sortie du terminal PTY"
    assert "Mode Par clé API activé (Anthropic" in full_output


def test_cli_pty_error_unreachable_and_retry_malformed_once(cli_binary: Path, tmp_path: Path) -> None:
    """Vérifie le TUI face à une panne Ollama (`unreachable`) et un retry (`malformed_once`)."""
    repo_dir = create_text_repo(tmp_path / "repo_tui_err", staged=True)
    app_dir = _make_isolated_app_dir(tmp_path)

    # 1. Serveur injoignable -> [V] interdit, [A] permet de sortir proprement
    child_err = _spawn_cli(cli_binary, repo_dir, app_dir, scenario="unreachable")
    try:
        child_err.expect("Menu Principal")
        child_err.send("1\r")
        child_err.expect("Erreur de Génération du Commit")
        child_err.expect("Actions sur le Commit")
        child_err.send("A\r")
        child_err.expect("Appuyez sur Entrée pour continuer")
        child_err.send("\r")
        child_err.expect("Menu Principal")
        child_err.send("7\r")
        child_err.expect(pexpect.EOF)
    finally:
        child_err.close()
    assert child_err.exitstatus == 0

    # 2. Réponse malformée 1 fois -> le retry transparent permet au CLI de commiter !
    trace_retry = tmp_path / "trace_tui_retry.jsonl"
    child_ok = _spawn_cli(
        cli_binary,
        repo_dir,
        app_dir,
        trace_file=trace_retry,
        scenario="malformed_once",
    )
    try:
        child_ok.expect("Menu Principal")
        child_ok.send("1\r")
        child_ok.expect("Actions sur le Commit")
        child_ok.send("V\r")
        child_ok.expect("Commit créé avec succès")
        child_ok.expect(r"git push.*\[o/N\]")
        child_ok.send("n\r")
        child_ok.expect("Appuyez sur Entrée pour continuer")
        child_ok.send("\r")
        child_ok.expect("Menu Principal")
        child_ok.send("7\r")
        child_ok.expect(pexpect.EOF)
    finally:
        child_ok.close()

    assert child_ok.exitstatus == 0
    chat_traces = [t for t in read_trace_lines(trace_retry) if t["endpoint"] == "/api/chat"]
    assert len(chat_traces) == 2


def test_cli_pty_chained_pdf_image_large_into_release_notes(cli_binary: Path, tmp_path: Path) -> None:
    """Parcours TUI chaîné : commit PDF -> commit image+gros texte -> release notes sauvegardées."""
    repo_dir = tmp_path / "repo_tui_chained"
    repo = init_git_repo(repo_dir)
    repo.create_tag("v0.1.0")
    app_dir = _make_isolated_app_dir(tmp_path)
    trace_file = tmp_path / "trace_tui_chained.jsonl"

    # Étape 1 : ajout d'un PDF non indexé -> stage auto + commit via TUI
    pdf_path = repo_dir / "docs" / "rapport.pdf"
    pdf_path.parent.mkdir(parents=True, exist_ok=True)
    pdf_path.write_bytes(build_pdf_bytes(["Rapport technique PDF\nValidation TUI"]))

    child1 = _spawn_cli(cli_binary, repo_dir, app_dir, trace_file=trace_file, contextual=True)
    try:
        child1.expect("Menu Principal")
        child1.send("1\r")
        child1.expect(r"Voulez-vous indexer automatiquement")
        child1.send("o\r")
        child1.expect("Actions sur le Commit")
        child1.send("V\r")
        child1.expect("Commit créé avec succès")
        child1.expect(r"git push.*\[o/N\]")
        child1.send("n\r")
        child1.expect("Appuyez sur Entrée pour continuer")
        child1.send("\r")
        child1.expect("Menu Principal")
        child1.send("7\r")
        child1.expect(pexpect.EOF)
    finally:
        child1.close()
    assert child1.exitstatus == 0

    # Étape 2 : ajout d'une image + gros fichier texte -> stage auto + commit via TUI -> release notes
    (repo_dir / "ui.png").write_bytes(build_minimal_png(6, 6, (40, 200, 140)))
    (repo_dir / "big_notes.txt").write_text(
        "\n".join(f"Ligne volumineuse {i}" for i in range(450)) + "\n",
        encoding="utf-8",
    )

    child2 = _spawn_cli(cli_binary, repo_dir, app_dir, trace_file=trace_file, contextual=True)
    try:
        child2.expect("Menu Principal")
        child2.send("1\r")
        child2.expect(r"Voulez-vous indexer automatiquement")
        child2.send("o\r")
        child2.expect("Actions sur le Commit")
        child2.send("V\r")
        child2.expect("Commit créé avec succès")
        child2.expect(r"git push.*\[o/N\]")
        child2.send("n\r")
        child2.expect("Appuyez sur Entrée pour continuer")
        child2.send("\r")

        # Enchaînement immédiat sur [2] Release Notes
        child2.expect("Menu Principal")
        child2.send("2\r")
        child2.expect("Sélection du commit de DÉPART")
        child2.send("G")
        child2.send("\r")
        child2.expect("Sélection du commit d'ARRIVÉE")
        child2.send("\r")
        child2.expect("Actions Release Notes")
        child2.send("S\r")
        child2.expect("Release notes enregistrées dans")
        child2.expect("Appuyez sur Entrée pour continuer")
        child2.send("\r")

        child2.expect("Menu Principal")
        child2.send("7\r")
        child2.expect(pexpect.EOF)
    finally:
        child2.close()

    assert child2.exitstatus == 0
    saved = list((repo_dir / "release-notes").glob("*.md"))
    assert len(saved) == 1
    md = saved[0].read_text(encoding="utf-8")
    assert "rapport.pdf" in md
    assert "ui.png" in md

    traces = read_trace_lines(trace_file)
    chat_traces = [t for t in traces if t["endpoint"] == "/api/chat"]
    assert any(t["has_images"] for t in chat_traces)
    assert any("Rapport technique PDF" in "\n".join(t["user_contents"]) for t in chat_traces)
    assert any(t["schema_keys"] == ["markdown"] for t in chat_traces)


def test_cli_refuses_mock_interface_and_bad_python_bin(cli_binary: Path, tmp_path: Path) -> None:
    """Vérifie le refus de --mockInterface sans --dev et l'erreur Python invalide au démarrage."""
    repo_dir = create_text_repo(tmp_path / "repo_bad_py", staged=True)
    app_dir = _make_isolated_app_dir(tmp_path)

    proc_no_dev = subprocess.run(
        [str(cli_binary), "--mockInterface", "--repo", str(repo_dir), "--app-dir", str(app_dir)],
        cwd=ROOT,
        capture_output=True,
        text=True,
        encoding="utf-8",
        check=False,
    )
    assert proc_no_dev.returncode == 1

    proc_both = subprocess.run(
        [str(cli_binary), "--mockInterface", "--mockIA", "--repo", str(repo_dir), "--app-dir", str(app_dir)],
        cwd=ROOT,
        capture_output=True,
        text=True,
        encoding="utf-8",
        check=False,
    )
    assert proc_both.returncode == 1

    proc_bad_py = subprocess.run(
        [
            str(cli_binary),
            "--dev",
            "--repo",
            str(repo_dir),
            "--app-dir",
            str(app_dir),
            "--python-bin",
            str(tmp_path / "missing_python"),
        ],
        cwd=ROOT,
        capture_output=True,
        text=True,
        encoding="utf-8",
        check=False,
    )
    assert proc_bad_py.returncode == 1
    assert "Environnement Python Invalide" in proc_bad_py.stdout


def test_cli_pty_select_commit_arrows_scroll_and_cancel(cli_binary: Path, tmp_path: Path) -> None:
    """Teste toutes les touches de navigation du sélecteur (flèches, PageUp/Down, Home/End, j/k, q) sur >10 commits."""
    repo_dir = create_release_notes_repo(tmp_path / "repo_scroll", commit_count=15, with_tags=True)
    Repo(repo_dir).create_tag("v1.0.0-alpha.beta.gamma.delta.epsilon.omega.release")
    app_dir = _make_isolated_app_dir(tmp_path)

    child = _spawn_cli(cli_binary, repo_dir, app_dir)
    try:
        child.expect("Menu Principal")
        child.send("2\r")
        child.expect("Sélection du commit de DÉPART")
        # Navigation complète dans le viewport (>10 commits) en attendant chaque re-rendu
        for key in ("k", "j", "\x1b[B", "\x1b[A", "\x1b[6~", "\x1b[5~", "\x1b[F", "j", "\x1b[H", "G", "g", "z"):
            child.send(key)
            child.expect(r"Commit \d+/16")
        # Filtre instantané avec '/' puis réinitialisation avec Échap
        child.send("/alpha\r")
        child.expect(r"Filtre :.*alpha")
        child.send("\x1b")
        child.expect(r"Commit \d+/16")
        child.send("q")        # Annulation
        child.expect("Opération annulée")
        child.expect("Appuyez sur Entrée pour continuer")
        child.send("\r")
        child.expect("Menu Principal")
        child.send("7\r")
        child.expect(pexpect.EOF)
    finally:
        child.close()
    assert child.exitstatus == 0


def test_cli_pty_commit_with_real_push_and_mock_interface(cli_binary: Path, tmp_path: Path) -> None:
    """Teste un vrai git push depuis [1] (remote bare local) ainsi que le mode --mockInterface."""
    bare = tmp_path / "remote.git"
    Repo.init(bare, bare=True)
    repo_dir = create_text_repo(tmp_path / "repo_push", staged=True)
    repo = Repo(repo_dir)
    repo.create_remote("origin", str(bare))
    branch = repo.active_branch.name
    repo.git.push("-u", "origin", branch)
    app_dir = _make_isolated_app_dir(tmp_path)

    child = _spawn_cli(cli_binary, repo_dir, app_dir)
    try:
        child.expect("Menu Principal")
        child.send("1\r")
        child.expect("Actions sur le Commit")
        child.send("V\r")
        child.expect("Commit créé avec succès")
        child.expect(r"git push.*\[o/N\]")
        child.send("o\r")
        child.expect("poussées avec succès")
        child.expect("Appuyez sur Entrée pour continuer")
        child.send("\r")
        child.expect("Menu Principal")
        child.send("7\r")
        child.expect(pexpect.EOF)
    finally:
        child.close()
    assert child.exitstatus == 0

    # Mode --mockInterface --dev (sans Python) : exécute [1]->V->o, [2]->R, [5]
    env = build_mock_env()
    env["TERM"] = "xterm-256color"
    env["GITELLIGENCE_CLASSIC_CLI"] = "1"
    mock_child = pexpect.spawn(
        str(cli_binary),
        ["--dev", "--mockInterface", "--repo", str(repo_dir), "--app-dir", str(app_dir)],
        cwd=str(ROOT),
        env=env,
        encoding="utf-8",
        timeout=25,
        dimensions=(40, 120),
    )
    try:
        mock_child.expect("Menu Principal")
        mock_child.send("1\r")
        mock_child.expect("Actions sur le Commit")
        mock_child.send("V\r")
        mock_child.expect(r"git push.*\[o/N\]")
        mock_child.send("o\r")
        mock_child.expect("Appuyez sur Entrée pour continuer")
        mock_child.send("\r")
        mock_child.expect("Menu Principal")
        mock_child.send("7\r")
        mock_child.expect(pexpect.EOF)
    finally:
        mock_child.close()
    assert mock_child.exitstatus == 0


def test_cli_pty_main_flags_signal_and_selector_step2_cancel(cli_binary: Path, tmp_path: Path) -> None:
    """Couvre les branches restantes de main.go (--mockIA, --docker-llm, SIGTERM, choix invalide) et l'annulation à l'étape 2 du sélecteur."""
    repo_dir = create_release_notes_repo(tmp_path / "repo_sig", commit_count=4, with_tags=True)
    app_dir = _make_isolated_app_dir(tmp_path)

    # 1. --mockIA seul sans --dev
    proc_mock_ia = subprocess.run(
        [str(cli_binary), "--mockIA", "--repo", str(repo_dir), "--app-dir", str(app_dir)],
        cwd=ROOT,
        capture_output=True,
        text=True,
        encoding="utf-8",
        check=False,
    )
    assert proc_mock_ia.returncode == 1

    # 2. --python-bin avec missing_deps puis app_load_error
    for name, payload in (
        ("py_missing_deps.sh", '{"executable":"/p","version":"3.14","missing_deps":["git"],"app_load_error":"","success":false}'),
        ("py_app_err.sh", '{"executable":"/p","version":"3.14","missing_deps":[],"app_load_error":"import boom","success":false}'),
    ):
        script = tmp_path / name
        script.write_text(f"#!/bin/sh\necho '{payload}'\n", encoding="utf-8")
        script.chmod(0o755)
        proc = subprocess.run(
            [str(cli_binary), "--repo", str(repo_dir), "--app-dir", str(app_dir), "--python-bin", str(script)],
            cwd=ROOT,
            capture_output=True,
            text=True,
            encoding="utf-8",
            check=False,
        )
        assert proc.returncode == 1
        assert "Environnement Python Invalide" in proc.stdout

    # 3. --docker-llm + touche inconnue ("9" ignorée) + [2] annulation à l'étape 2 avec Échap + [5]
    env = build_mock_env()
    env["TERM"] = "xterm-256color"
    child = _spawn_cli(cli_binary, repo_dir, app_dir, extra_cli_args=["--docker-llm"])
    try:
        child.expect("Menu Principal")
        child.send("9")
        child.send("2\r")
        child.expect("Sélection du commit de DÉPART")
        child.send("\r")
        child.expect("Sélection du commit d'ARRIVÉE")
        child.send("\x1b")
        child.expect("Opération annulée")
        child.expect("Appuyez sur Entrée pour continuer")
        child.send("\r")
        child.expect("Menu Principal")
        child.send("7\r")
        child.expect(pexpect.EOF)
    finally:
        child.close()
    assert child.exitstatus == 0

    # 4. Signal SIGTERM capturé proprement par main.go
    env["GITELLIGENCE_CLASSIC_CLI"] = "1"
    sig_child = pexpect.spawn(
        str(cli_binary),
        ["--dev", "--mockInterface", "--repo", str(repo_dir), "--app-dir", str(app_dir)],
        cwd=str(ROOT),
        env=env,
        encoding="utf-8",
        timeout=25,
        dimensions=(40, 120),
    )
    try:
        sig_child.expect("Menu Principal")
        sig_child.kill(signal.SIGTERM)
        sig_child.expect("Arrêt de Gitelligence")
        sig_child.expect(pexpect.EOF)
    finally:
        sig_child.close()
    assert sig_child.exitstatus == 0

    # 5. Signal SIGINT (Ctrl+C) au menu principal : doit quitter proprement (pas de génération active).
    sigint_child = pexpect.spawn(
        str(cli_binary),
        ["--dev", "--mockInterface", "--repo", str(repo_dir), "--app-dir", str(app_dir)],
        cwd=str(ROOT),
        env=env,
        encoding="utf-8",
        timeout=25,
        dimensions=(40, 120),
    )
    try:
        sigint_child.expect("Menu Principal")
        sigint_child.kill(signal.SIGINT)
        sigint_child.expect("Arrêt de Gitelligence")
        sigint_child.expect(pexpect.EOF)
    finally:
        sigint_child.close()
    assert sigint_child.exitstatus == 0


def _merge_parents(repo_dir: Path) -> list[str]:
    return [p.hexsha for p in Repo(repo_dir).head.commit.parents]


def test_cli_pty_conflict_ai_resolution_then_merge_commit(cli_binary: Path, tmp_path: Path) -> None:
    """Pilote `[3]` sur un vrai conflit : proposition IA `[I]`, validation `[V]`, puis `[F]` (commit de merge)."""
    repo_dir = create_conflict_repo(tmp_path / "repo_tui_conflict")
    app_dir = _make_isolated_app_dir(tmp_path)
    trace_file = tmp_path / "trace_tui_conflict.jsonl"
    head_before = Repo(repo_dir).head.commit.hexsha

    child = _spawn_cli(cli_binary, repo_dir, app_dir, trace_file=trace_file)
    try:
        # Le bandeau et le menu signalent le merge en cours
        child.expect("Opération en cours : merge")
        child.expect("Menu Principal")
        child.send("3\r")

        # Sélecteur au clavier : la touche place le curseur, Entrée valide
        child.expect("Fichiers et actions")
        child.send("1\r")
        child.expect("Résoudre calcul.py")
        child.send("I\r")

        # Progression en temps réel puis métriques, comme pour un commit (#78)
        child.expect("Métriques IA")
        # La proposition est affichée, rien n'est encore écrit sur disque
        child.expect("Proposition de l'IA")
        child.expect("Proposition pour calcul.py")
        assert "<<<<<<<" in (repo_dir / "calcul.py").read_text(encoding="utf-8")
        child.send("V\r")
        child.expect(r"marquer comme résolu \? \[o/N\]")
        child.send("o\r")
        child.expect("Appuyez sur Entrée pour continuer")
        child.send("\r")

        # Plus aucun conflit : [F] termine le merge avec le message préparé par Git
        child.expect("Tous les conflits sont résolus")
        child.expect("Fichiers et actions")
        child.send("F\r")
        child.expect("Message du commit")
        child.send("\r")
        child.expect(r"\[o/N\]")
        child.send("o\r")
        child.expect("Le merge terminé")
        child.expect("Appuyez sur Entrée pour continuer")
        child.send("\r")

        child.expect("Menu Principal")
        child.send("7\r")
        child.expect(pexpect.EOF)
    finally:
        child.close()

    assert child.exitstatus == 0
    # Vrai commit de merge : 2 parents, le premier est l'ancien HEAD
    parents = _merge_parents(repo_dir)
    assert len(parents) == 2 and parents[0] == head_before
    assert Repo(repo_dir).head.commit.message.startswith("Merge branch 'feature/incoming'")
    assert not (repo_dir / ".git" / "MERGE_HEAD").exists()
    content = (repo_dir / "calcul.py").read_text(encoding="utf-8")
    assert "<<<<<<<" not in content and "def calcul" in content

    chat_traces = [t for t in read_trace_lines(trace_file) if t["endpoint"] == "/api/chat"]
    assert len(chat_traces) == 1


def test_cli_pty_conflict_blocks_commit_then_take_side_and_abort(cli_binary: Path, tmp_path: Path) -> None:
    """`[1]` est bloqué pendant un conflit ; `[3]` garde la version entrante puis `[X]` annule le merge."""
    repo_dir = create_conflict_repo(tmp_path / "repo_tui_abort")
    app_dir = _make_isolated_app_dir(tmp_path)
    head_before = Repo(repo_dir).head.commit.hexsha

    child = _spawn_cli(cli_binary, repo_dir, app_dir)
    try:
        # [1] Commit : refusé, sans proposer git add -A
        child.expect("Menu Principal")
        child.send("1\r")
        child.expect("Conflits Non Résolus")
        child.expect("Appuyez sur Entrée pour continuer")
        child.send("\r")

        # [3] -> fichier 1 -> [T] garder la version entrante, refus puis accord
        child.expect("Menu Principal")
        child.send("3\r")
        child.expect("Fichiers et actions")
        child.send("1\r")
        child.expect("Résoudre calcul.py")
        child.send("T\r")
        child.expect(r"\[o/N\]")
        child.send("n\r")
        child.expect("Rien n'a été modifié")
        child.expect("Résoudre calcul.py")
        child.send("T\r")
        child.expect(r"\[o/N\]")
        child.send("o\r")
        child.expect("version entrante conservée")
        child.expect("Appuyez sur Entrée pour continuer")
        child.send("\r")

        # [X] annule le merge après confirmation (navigation aux flèches : Fin puis haut)
        child.expect("Fichiers et actions")
        child.send("\x1b[F")
        child.send("\x1b[A")
        child.send("\r")
        child.expect(r"\[o/N\]")
        child.send("o\r")
        child.expect("annulé")
        child.expect("Appuyez sur Entrée pour continuer")
        child.send("\r")

        child.expect("Menu Principal")
        child.send("7\r")
        child.expect(pexpect.EOF)
    finally:
        child.close()

    assert child.exitstatus == 0
    assert Repo(repo_dir).head.commit.hexsha == head_before
    assert not (repo_dir / ".git" / "MERGE_HEAD").exists()
    # Version de la branche courante écrite par create_conflict_repo
    assert (repo_dir / "calcul.py").read_text(encoding="utf-8") == "def calcul(x):\n    return x + 42\n"


def test_cli_pty_bubbletea_fullscreen_app_end_to_end(cli_binary: Path, tmp_path: Path) -> None:
    """Pilote la nouvelle application TUI plein écran (style OpenCode / Antigravity) dans un vrai PTY."""
    repo_dir = create_text_repo(tmp_path / "repo_bubbletea", staged=True)
    app_dir = _make_isolated_app_dir(tmp_path)

    child = _spawn_cli(cli_binary, repo_dir, app_dir, classic=False)
    try:
        # 1. Écran d'accueil Workbench centré avec les 4 espaces et la palette Ctrl+K
        child.expect("Workbench")
        child.expect("Commit IA")
        child.expect("Configuration")

        # 2. Ouverture rapide de la palette de commandes ('/') puis fermeture Esc
        child.send("/")
        child.expect("Palette de Commandes")
        child.send("\x1b")
        time.sleep(0.15)

        # 3. Ouverture de [7] Configuration -> [T] Ping -> Esc -> [R] Accueil
        child.send("7")
        child.expect("Choisissez un parcours")
        child.send("t")
        child.expect("Serveur :")
        child.send("\x1b")
        time.sleep(0.15)
        child.send("r")
        child.expect("Configuration")

        # 4. Ouverture de [1] Commit IA -> inspection diff -> [G] génération -> [V] Valider -> [n] sans push -> Entrée
        child.send("1")
        child.expect("Visionneuse Diff Unifié")
        child.send("g")
        child.expect("Proposition Conventional Commit")
        child.send("v")
        child.expect("Commit créé avec succès")
        child.send("n")
        child.send("\r")
        child.expect("Workbench")

        # 5. Modale d'aide '?' puis fermeture et sortie propre avec 'q'
        child.send("?")
        child.expect("Raccourcis Clavier Gitelligence")
        child.send("\x1b")
        child.send("q")
        child.expect(pexpect.EOF)
    finally:
        child.close()

    assert child.exitstatus == 0
    assert len(list(Repo(repo_dir).iter_commits())) >= 2


@pytest.mark.e2e
def test_cli_sprint_report_flag(cli_binary: Path, tmp_path: Path) -> None:
    """Vérifie le mode CLI non-interactif --sprint (stdout et --output)."""
    repo_dir = create_text_repo(tmp_path / "repo_sprint_flag", staged=False)
    app_dir = _make_isolated_app_dir(tmp_path)
    out_file = tmp_path / "sprint-02.md"

    # 1. Sortie stdout
    res_stdout = subprocess.run(
        [
            str(cli_binary),
            "--dev",
            "--mockInterface",
            "--repo",
            str(repo_dir),
            "--app-dir",
            str(app_dir),
            "--sprint",
            "--sprint-number",
            "1",
        ],
        capture_output=True,
        text=True,
        timeout=30,
        check=False,
    )
    assert res_stdout.returncode == 0, res_stdout.stderr
    assert "# Sprint #1" in res_stdout.stdout

    # 2. Sortie fichier (--output)
    res_file = subprocess.run(
        [
            str(cli_binary),
            "--dev",
            "--mockInterface",
            "--repo",
            str(repo_dir),
            "--app-dir",
            str(app_dir),
            "--sprint",
            "--sprint-number",
            "2",
            "--output",
            str(out_file),
        ],
        capture_output=True,
        text=True,
        timeout=30,
        check=False,
    )
    assert res_file.returncode == 0, res_file.stderr
    assert out_file.exists()
    assert "# Sprint #2" in out_file.read_text(encoding="utf-8")

    # 3. Erreur d'écriture (--output pointe vers un dossier existant)
    res_err = subprocess.run(
        [
            str(cli_binary),
            "--dev",
            "--mockInterface",
            "--repo",
            str(repo_dir),
            "--app-dir",
            str(app_dir),
            "--sprint",
            "--sprint-number",
            "0",
            "--output",
            str(tmp_path),
        ],
        capture_output=True,
        text=True,
        timeout=30,
        check=False,
    )
    assert res_err.returncode != 0



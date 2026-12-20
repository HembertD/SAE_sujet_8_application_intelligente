"""Tests E2E Playwright complets pour l'interface graphique Wails (mode serveur HTTP --serve).

Utilise `test.e2e.repo_factory` pour générer de vrais dépôts Git isolés et couvrir
100 % des écrans et interactions de la GUI avec de vraies assertions métier :
- garde-fou `--dev` ;
- Dashboard (KPIs réels, commits, specs, thème sombre/clair + localStorage, 5 accents, raccourcis Ctrl+1..5) ;
- Vue unifiée Diffs & Commits sur vrais dépôts (texte, secrets masqués, auto-staging, feedback, type forcé,
  dépôt mixte PDF/DOCX/PNG/ZIP, dépôt vide, dossier non-Git) ;
- Release Notes sur vrai historique tagué (presets, recherche, Preview/Raw, sauvegarde Markdown sur disque) ;
- Conflits Git sur vrais merges (`both_modified`, `diff3`, `binary`) : visionneuse VS Code, CodeLens
  (Accepter actuel / entrant / les deux), proposition IA + apply, `TakeSide` (`ours`/`theirs`), `AbortOperation` ;
- Configuration sur `--app-dir` isolé : liste déroulante modèles + saisie manuelle `__custom__`, persistance `.env`,
  diagnostic & sélection Python, contrôles Docker & logs, Ping Ollama + chips ;
- Gestion d'erreurs LLM (`MOCK_AI_SCENARIO=unreachable`) : bannières d'erreur UI ;
- Progression temps réel SSE (`/api/events` + `GetGenerationProgress`) et tous les endpoints RPC HTTP + sécurité.
"""

from __future__ import annotations

import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import time
from typing import Iterator
import uuid

from git import Repo
import pytest

from test.e2e.repo_factory import (
    FAKE_GITHUB_TOKEN,
    FAKE_JWT_TOKEN,
    build_minimal_png,
    create_conflict_repo,
    create_mixed_repo,
    create_release_notes_repo,
    create_text_repo,
    init_git_repo,
)


pytestmark = pytest.mark.e2e

PROJECT_ROOT = Path(__file__).resolve().parents[2]
GUI_SRC_DIR = PROJECT_ROOT / "src" / "gui"


def _make_isolated_app_dir(base_dir: Path, *, mock_interface: bool = False) -> Path:
    """Crée un `--app-dir` isolé avec `.env` dédié pour ne jamais modifier le dépôt principal."""
    app_dir = base_dir / "app_root"
    app_dir.mkdir(parents=True, exist_ok=True)
    src_link = app_dir / "src"
    if not src_link.exists():
        src_link.symlink_to(PROJECT_ROOT / "src")
    (app_dir / ".env").write_text(
        "\n".join([
            "OLLAMA_BASE_URL=http://localhost:11434",
            "OLLAMA_MODEL=gemma4:12b",
            "OLLAMA_TIMEOUT=30",
            f"MOCK_INTERFACE={'true' if mock_interface else 'false'}",
            "MOCK_AI=true",
            "USE_DOCKER_LLM=false",
            "ENABLE_NOTIFICATIONS=false",
            f"PYTHON_BIN={sys.executable}",
        ]) + "\n",
        encoding="utf-8",
    )
    return app_dir


def _start_gui_server(
    gui_binary: Path,
    args: list[str],
    cwd: Path,
    extra_env: dict[str, str] | None = None,
) -> tuple[subprocess.Popen[str], str]:
    """Démarre le binaire GUI en mode `--serve` et attend la ligne `LISTENING http://...`."""
    env = os.environ.copy()
    if extra_env:
        env.update(extra_env)

    proc = subprocess.Popen(
        [str(gui_binary), *args],
        cwd=cwd,
        env=env,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        text=True,
        encoding="utf-8",
    )

    url = None
    deadline = time.time() + 20.0
    assert proc.stdout is not None
    while time.time() < deadline:
        line = proc.stdout.readline()
        if not line:
            if proc.poll() is not None:
                break
            time.sleep(0.05)
            continue
        match = re.search(r"LISTENING\s+(http://\S+)", line)
        if match:
            url = match.group(1)
            break

    if not url:
        stderr_out = proc.stderr.read() if proc.stderr else ""
        proc.kill()
        pytest.fail(f"Le serveur GUI n'a pas démarré à temps. stderr={stderr_out}")

    return proc, url


def _stop_gui_server(proc: subprocess.Popen[str]) -> None:
    """Arrête proprement le serveur GUI (SIGTERM pour flusher GOCOVERDIR)."""
    proc.terminate()
    try:
        proc.wait(timeout=5)
    except subprocess.TimeoutExpired:
        proc.kill()


def _switch_repo_in_ui(pg, repo_dir: Path, *, expect_git: bool = True) -> None:
    """Change le dépôt cible dans la barre supérieure et attend la fin réelle du rafraîchissement."""
    pg.locator("#target-repo-input").fill(str(repo_dir))
    with pg.expect_response(
        lambda r: "/api/call/SetTargetRepo" in r.url and r.request.method == "POST",
        timeout=30000,
    ) as response_info:
        pg.locator("#btn-apply-repo").click()
    response = response_info.value
    assert response.ok, f"SetTargetRepo a répondu HTTP {response.status} : {response.text()}"
    if expect_git:
        pg.wait_for_function(
            "(expected) => (document.getElementById('sidebar-repo-name')?.textContent || '').includes(expected)",
            arg=repo_dir.name,
            timeout=30000,
        )
    else:
        pg.wait_for_timeout(500)


@pytest.fixture(scope="session")
def gui_binary(tmp_path_factory: pytest.TempPathFactory) -> Path:
    """Compile le binaire Go `gitelligence-gui` une seule fois pour la session E2E."""
    if shutil.which("go") is None:
        pytest.skip("Compilateur Go absent : tests E2E GUI Playwright ignorés.")

    bin_dir = tmp_path_factory.mktemp("gui_bin")
    bin_path = bin_dir / ("gitelligence-gui.exe" if os.name == "nt" else "gitelligence-gui")
    build_cmd = ["go", "build", "-tags", "headless"]
    go_cover_dir = os.environ.get("GOCOVERDIR", "").strip()
    if go_cover_dir:
        Path(go_cover_dir).mkdir(parents=True, exist_ok=True)
        build_cmd.extend(["-cover", "-coverpkg=gitelligence-gui/...,gitelligence-bridge/..."])
    build_cmd.extend(["-o", str(bin_path), "."])

    proc = subprocess.run(
        build_cmd,
        cwd=GUI_SRC_DIR,
        capture_output=True,
        text=True,
        encoding="utf-8",
        check=False,
    )
    assert proc.returncode == 0, f"Échec compilation GUI Go : {proc.stderr}"
    return bin_path


@pytest.fixture(scope="session")
def playwright_browser():
    """Ouvre un navigateur Chromium Playwright pour la session."""
    playwright_sync = pytest.importorskip("playwright.sync_api")
    with playwright_sync.sync_playwright() as p:
        try:
            browser = p.chromium.launch(headless=True)
        except Exception as exc:
            pytest.skip(f"Navigateur Chromium Playwright indisponible : {exc}")
        yield browser
        browser.close()


@pytest.fixture(scope="session")
def mock_gui_server(
    gui_binary: Path, tmp_path_factory: pytest.TempPathFactory
) -> Iterator[tuple[str, Path, Path]]:
    """Serveur GUI en mode `--dev --mockInterface` pour tester Docker simulé, chips et RPC."""
    base = tmp_path_factory.mktemp("gui_mock_srv")
    isolated_app = _make_isolated_app_dir(base, mock_interface=True)
    isolated_repo = base / "mock_repo"
    isolated_repo.mkdir()

    proc, url = _start_gui_server(
        gui_binary,
        [
            "--dev",
            "--mockInterface",
            "--app-dir",
            str(isolated_app),
            "--repo",
            str(isolated_repo),
            "--serve",
            "127.0.0.1:0",
        ],
        cwd=PROJECT_ROOT,
    )
    try:
        yield url, isolated_app, isolated_repo
    finally:
        _stop_gui_server(proc)


@pytest.fixture(scope="session")
def real_gui_server(
    gui_binary: Path, tmp_path_factory: pytest.TempPathFactory
) -> Iterator[tuple[str, Path, Path]]:
    """Serveur GUI en mode réel (`--dev --mockIA`) relié au vrai backend Python et à de vrais dépôts Git."""
    base = tmp_path_factory.mktemp("gui_real_srv")
    isolated_app = _make_isolated_app_dir(base, mock_interface=False)
    default_repo = init_git_repo(base / "initial_repo")

    proc, url = _start_gui_server(
        gui_binary,
        [
            "--dev",
            "--mockIA",
            "--app-dir",
            str(isolated_app),
            "--repo",
            str(default_repo.working_dir),
            "--python-bin",
            sys.executable,
            "--serve",
            "127.0.0.1:0",
        ],
        cwd=PROJECT_ROOT,
        extra_env={"MOCK_INTERFACE": "false", "MOCK_AI": "true"},
    )
    try:
        yield url, isolated_app, Path(str(default_repo.working_dir))
    finally:
        _stop_gui_server(proc)


def _open_page(playwright_browser, url: str):
    """Ouvre une page Chromium fraîche sur `url`, collecte les erreurs JS et (si JSCOV_DIR est actif) la couverture V8."""
    context = playwright_browser.new_context(viewport={"width": 1440, "height": 900})
    pg = context.new_page()
    errors: list[str] = []
    pg.on("pageerror", lambda err: errors.append(str(err)))

    cdp = None
    jscov_dir = os.environ.get("JSCOV_DIR", "").strip()
    if jscov_dir:
        Path(jscov_dir).mkdir(parents=True, exist_ok=True)
        cdp = context.new_cdp_session(pg)
        cdp.send("Profiler.enable")
        cdp.send("Profiler.startPreciseCoverage", {"callCount": True, "detailed": True})

    pg.goto(url, wait_until="networkidle")
    pg.locator("body[data-app-ready='true']").wait_for(timeout=10000)
    return context, pg, errors, cdp


def _close_page(context, cdp) -> None:
    """Flushe la trace V8 dans JSCOV_DIR si active puis ferme le contexte navigateur."""
    jscov_dir = os.environ.get("JSCOV_DIR", "").strip()
    if cdp is not None and jscov_dir:
        try:
            cov = cdp.send("Profiler.takePreciseCoverage")
            cdp.send("Profiler.stopPreciseCoverage")
            cdp.send("Profiler.disable")
            entries = [
                e for e in cov.get("result", [])
                if "/assets/" in (e.get("url") or "") and (e.get("url") or "").endswith(".js")
            ]
            if entries:
                out_file = Path(jscov_dir) / f"v8-{uuid.uuid4().hex}.json"
                out_file.write_text(json.dumps({"result": entries}), encoding="utf-8")
        except Exception:
            pass
    context.close()


@pytest.fixture()
def mock_page(playwright_browser, mock_gui_server: tuple[str, Path, Path]):
    url, _, _ = mock_gui_server
    context, pg, errors, cdp = _open_page(playwright_browser, url)
    try:
        yield pg, errors
    finally:
        _close_page(context, cdp)


@pytest.fixture()
def real_page(playwright_browser, real_gui_server: tuple[str, Path, Path]):
    url, _, _ = real_gui_server
    context, pg, errors, cdp = _open_page(playwright_browser, url)
    try:
        yield pg, errors
    finally:
        _close_page(context, cdp)


# ==========================================================================
# 1. GARDE-FOU CLI / FLAGS
# ==========================================================================
@pytest.mark.parametrize("flag", ["--mockInterface", "--mockIA"])
def test_gui_cli_refuses_mock_without_dev(gui_binary: Path, flag: str) -> None:
    """Vérifie que le binaire GUI refuse `--mockInterface` et `--mockIA` sans `--dev`."""
    proc = subprocess.run(
        [str(gui_binary), flag],
        cwd=PROJECT_ROOT,
        capture_output=True,
        text=True,
        encoding="utf-8",
        check=False,
    )
    assert proc.returncode == 1
    assert "--dev" in proc.stderr


# ==========================================================================
# 2. DASHBOARD, NAVIGATION, RACCOURCIS CLAVIER, THÈME ET ACCENTS
# ==========================================================================
def test_gui_dashboard_navigation_shortcuts_theme_and_accents(
    real_page, tmp_path: Path
) -> None:
    """Valide le Dashboard réel, les raccourcis Ctrl+1..5, la persistance thème et les 5 accents."""
    pg, errors = real_page
    repo_dir = create_text_repo(tmp_path / "dash_repo", staged=False)
    pg.evaluate(
        """() => {
            const originalFetch = window.fetch.bind(window);
            let delayed = false;
            let release;
            const waitForRelease = new Promise(resolve => { release = resolve; });
            window.__releaseStaleDashboardStatus = release;
            window.__originalFetch = originalFetch;
            window.fetch = async (input, init) => {
                const response = await originalFetch(input, init);
                if (!delayed && String(input).includes('/api/call/GetRepoStatus')) {
                    delayed = true;
                    window.__staleDashboardStatusStarted = true;
                    await waitForRelease;
                    window.__staleDashboardStatusReturned = true;
                }
                return response;
            };
            document.getElementById('btn-global-refresh').click();
        }"""
    )
    pg.wait_for_function("() => window.__staleDashboardStatusStarted === true")
    try:
        _switch_repo_in_ui(pg, repo_dir)
    finally:
        pg.evaluate("window.__releaseStaleDashboardStatus()")
        pg.wait_for_function("() => window.__staleDashboardStatusReturned === true")
        pg.wait_for_timeout(100)
        pg.evaluate("window.fetch = window.__originalFetch")
    assert repo_dir.name in pg.locator("#sidebar-repo-name").inner_text()

    assert pg.locator("#view-dashboard").is_visible()
    assert pg.locator("#kpi-branch").inner_text().strip() != ""
    pg.wait_for_function(
        "() => parseInt(document.getElementById('kpi-modified-count')?.textContent || '0', 10) >= 1",
        timeout=10000,
    )
    assert "non-indexé" in pg.locator("#kpi-staged-unstaged").inner_text().lower()
    assert pg.locator("#spec-go").inner_text().strip().startswith("go")

    # Bascule thème sombre -> clair -> vérifie la classe CSS et la persistance localStorage
    pg.locator("#theme-toggle").click()
    assert "theme-light" in (pg.locator("body").get_attribute("class") or "")
    assert pg.evaluate("() => localStorage.getItem('gitelligence_theme')") == "light"
    pg.locator("#theme-toggle").click()
    assert "theme-dark" in (pg.locator("body").get_attribute("class") or "")

    # Le sélecteur de couleurs d'accentuation a été retiré (issue #164)
    assert pg.locator(".accent-btn").count() == 0

    # Navigation via raccourcis clavier Ctrl+1 .. Ctrl+9 (alignée sur l'ordre CLI)
    expected_tabs = ("dashboard", "commit", "release-notes", "conflicts", "merge", "sprint-report", "pr", "pr-review", "config")
    for idx, tab in enumerate(expected_tabs, start=1):
        pg.keyboard.press(f"Control+{idx}")
        assert pg.locator(f"#view-{tab}").is_visible(), f"Ctrl+{idx} n'a pas ouvert #view-{tab}"

    # Boutons rapides du Dashboard -> vue unifiée Diffs & Commits
    pg.locator(".nav-item[data-tab='dashboard']").click()
    pg.locator("#btn-global-refresh").click()
    pg.locator("#dash-refresh-commits").click()
    pg.locator("#dash-btn-view-diff").click()
    assert pg.locator("#view-commit").is_visible()

    # Logo unifié présent dans la sidebar
    logo_src = pg.locator(".brand-icon-img").get_attribute("src") or ""
    assert "appicon.png" in logo_src

    assert errors == [], f"Erreurs JS inattendues : {errors}"


# ==========================================================================
# 3. VUE UNIFIÉE DIFFS & COMMITS SUR VRAI DÉPÔT (SECRETS, AUTO-STAGE, FEEDBACK, TYPE FORCÉ)
# ==========================================================================
def test_gui_real_diff_secrets_auto_stage_feedback_forced_type_and_commit(
    real_page, tmp_path: Path
) -> None:
    """Parcours complet sur un vrai dépôt `create_text_repo(staged=False)` avec vérifications Git réelles."""
    pg, errors = real_page
    repo_dir = create_text_repo(tmp_path / "text_repo", staged=False)
    repo = Repo(repo_dir)
    initial_commits = len(list(repo.iter_commits()))
    _switch_repo_in_ui(pg, repo_dir)

    # Ouvre la vue unifiée Diffs & Commits
    pg.locator(".nav-item[data-tab='commit']").click()
    pg.wait_for_timeout(600)

    # Indexe tout via Stage All dans la vue Diffs & Commits pour inspecter les diffs indexés
    pg.locator("#diff-stage-all-btn").click()
    pg.locator("#view-commit .diff-file-item").first.wait_for(state="visible", timeout=15000)

    items = pg.locator("#view-commit .diff-file-item")
    assert items.count() >= 3, "Les fichiers modifiés du vrai dépôt doivent être listés"

    # Clique sur secrets_config.py et vérifie le masquage strict des secrets + badge
    secret_item = pg.locator("#view-commit .diff-file-item", has_text="secrets_config.py")
    assert secret_item.count() == 1
    secret_item.click()
    pg.wait_for_timeout(300)
    assert pg.locator("#diff-secret-badge").is_visible()
    patch_text = pg.locator("#diff-patch-content").inner_text()
    assert FAKE_GITHUB_TOKEN not in patch_text, "Le token GitHub aurait dû être masqué dans la GUI"
    assert FAKE_JWT_TOKEN not in patch_text, "Le JWT aurait dû être masqué dans la GUI"

    # Génération initiale du commit IA (dans la même vue)
    pg.locator("#commit-generate-btn").click()
    pg.locator("#commit-proposal-area").wait_for(state="visible", timeout=15000)
    initial_msg = pg.locator("#commit-full-message").input_value().strip()
    assert initial_msg != ""
    assert pg.locator("#commit-type-badge").inner_text().strip() != ""

    # Raffinement par feedback [R]
    assert pg.locator("#commit-feedback-area").is_visible()
    pg.locator("#commit-feedback-input").fill("Précise le masquage des secrets dans secrets_config.py")
    pg.locator("#commit-refine-btn").click()
    pg.locator("#commit-proposal-area").wait_for(state="visible", timeout=15000)

    # Imposition de type Conventional Commit [T] -> 'fix'
    fix_chip = pg.locator("#commit-forced-type-area button.type-chip[data-type='fix']")
    assert fix_chip.is_visible()
    fix_chip.click()
    pg.locator("#commit-proposal-area").wait_for(state="visible", timeout=15000)
    assert pg.locator("#commit-type-badge").inner_text().strip().lower() == "fix"

    # Édition manuelle puis application réelle du commit Git
    final_msg = "fix(security): masque les secrets et nettoie les fichiers obsolètes"
    pg.locator("#commit-full-message").fill(final_msg)
    pg.locator("#commit-apply-btn").click()
    pg.locator("#post-commit-push-prompt").wait_for(state="visible", timeout=25000)

    # Vérification réelle dans le dépôt Git
    commits_after = list(repo.iter_commits())
    assert len(commits_after) == initial_commits + 1
    assert commits_after[0].message.strip() == final_msg

    # Ferme la proposition de push
    pg.locator("#btn-post-commit-dismiss").click()
    assert not pg.locator("#post-commit-push-prompt").is_visible()
    assert errors == [], f"Erreurs JS inattendues : {errors}"


# ==========================================================================
# 4. VRAI DÉPÔT MIXTE (CODE + SECRETS + GROS FICHIER + PDF + DOCX + PNG + ZIP)
# ==========================================================================
def test_gui_real_mixed_repo_pdf_docx_image_zip(real_page, tmp_path: Path) -> None:
    """Valide l'inspection diff (binaire .zip, PDF, DOCX, PNG) et le commit réel sur `create_mixed_repo`."""
    pg, errors = real_page
    repo_dir = create_mixed_repo(tmp_path / "mixed_repo", staged=True)
    repo = Repo(repo_dir)
    initial_commits = len(list(repo.iter_commits()))
    _switch_repo_in_ui(pg, repo_dir)

    pg.locator(".nav-item[data-tab='commit']").click()
    pg.locator("#view-commit .diff-file-item").first.wait_for(state="visible", timeout=15000)

    items = pg.locator("#view-commit .diff-file-item")
    assert items.count() >= 5

    # Vérifie que l'archive binaire .zip affiche bien le badge Fichier binaire
    zip_item = pg.locator("#view-commit .diff-file-item", has_text="bundle.zip")
    assert zip_item.count() == 1
    zip_item.click()
    pg.wait_for_timeout(300)
    assert pg.locator("#diff-binary-badge").is_visible()

    # Génère et applique le commit sur l'ensemble du dépôt mixte
    pg.locator("#commit-generate-btn").click()
    pg.locator("#commit-proposal-area").wait_for(state="visible", timeout=15000)
    pg.locator("#commit-apply-btn").click()
    pg.locator("#post-commit-push-prompt").wait_for(state="visible", timeout=25000)

    assert len(list(repo.iter_commits())) == initial_commits + 1
    assert errors == [], f"Erreurs JS inattendues : {errors}"


# ==========================================================================
# 5. CAS LIMITES : DÉPÔT PROPRE (0 MODIF), AUTO-STAGING ET DOSSIER NON-GIT
# ==========================================================================
def test_gui_real_empty_repo_error_and_non_git_dir(real_page, tmp_path: Path) -> None:
    """Vérifie les erreurs propres sur dépôt sans modification et sur dossier non-Git."""
    pg, errors = real_page
    clean_repo = init_git_repo(tmp_path / "clean_repo")
    _switch_repo_in_ui(pg, Path(str(clean_repo.working_dir)))

    pg.locator(".nav-item[data-tab='commit']").click()
    pg.locator("#commit-generate-btn").click()
    pg.locator("#commit-error-banner").wait_for(state="visible", timeout=10000)
    err_txt = pg.locator("#commit-error-text").inner_text().lower()
    assert "aucune modification" in err_txt or "vide" in err_txt

    # Dossier non-Git
    non_git = tmp_path / "not_a_git_repo"
    non_git.mkdir()
    _switch_repo_in_ui(pg, non_git, expect_git=False)
    assert errors == [], f"Erreurs JS inattendues : {errors}"


# ==========================================================================
# 6. RELEASE NOTES SUR VRAI HISTORIQUE TAGUÉ
# ==========================================================================
def test_gui_real_release_notes_presets_filters_preview_and_save(
    real_page, tmp_path: Path
) -> None:
    """Valide les presets, filtres, rendu Markdown et écriture sur disque sur `create_release_notes_repo`."""
    pg, errors = real_page
    repo_dir = create_release_notes_repo(tmp_path / "rn_repo", commit_count=8, with_tags=True)
    _switch_repo_in_ui(pg, repo_dir)

    pg.locator(".nav-item[data-tab='release-notes']").click()
    pg.wait_for_timeout(800)

    # Rafraîchit et vérifie la présence des vrais tags v0.1.0 / v0.2.0 / v0.3.0
    pg.locator("#rn-refresh-commits-btn").click()
    pg.wait_for_function(
        "() => (document.getElementById('rn-commits-list-start')?.innerText || '').includes('étape automatisée')",
        timeout=10000,
    )
    start_list_text = pg.locator("#rn-commits-list-start").inner_text()
    assert "v0.1.0" in start_list_text or "étape automatisée" in start_list_text

    # Presets et filtres de recherche
    for preset_id in ("#rn-preset-last-5", "#rn-preset-last-tag", "#rn-preset-all"):
        if pg.locator(preset_id).is_visible():
            pg.locator(preset_id).click()
            pg.wait_for_timeout(150)

    pg.locator("#rn-search-start").fill("étape")
    pg.locator("#rn-search-start").fill("")
    pg.locator("#rn-search-end").fill("feat")
    pg.locator("#rn-search-end").fill("")

    # Génération réelle des release notes
    pg.locator("#rn-generate-btn").click()
    pg.locator("#rn-result-area").wait_for(state="visible", timeout=15000)

    raw_md = pg.locator("#rn-raw-markdown").input_value().strip()
    assert raw_md != ""
    assert pg.locator("#rn-rendered-html").inner_text().strip() != ""

    # Bascule sous-onglets Preview / Raw
    pg.locator(".subtab-btn[data-subtab='rn-raw']").click()
    assert pg.locator("#rn-subtab-raw").is_visible()
    pg.locator(".subtab-btn[data-subtab='rn-preview']").click()
    assert pg.locator("#rn-subtab-preview").is_visible()

    # Sauvegarde réelle sur disque dans un sous-dossier
    pg.locator("#rn-filename-input").fill("release-notes/E2E_RELEASE_NOTES.md")
    pg.locator("#rn-save-file-btn").click()
    pg.wait_for_timeout(600)
    saved_file = repo_dir / "release-notes" / "E2E_RELEASE_NOTES.md"
    assert saved_file.exists(), "Le fichier Release Notes aurait dû être écrit sur disque"
    assert saved_file.read_text(encoding="utf-8").strip() == raw_md

    assert errors == [], f"Erreurs JS inattendues : {errors}"


# ==========================================================================
# 7. VRAI CONFLIT DE MERGE : VISIONNEUSE VS CODE + RÉSOLUTION IA + APPLY
# ==========================================================================
def test_gui_real_conflict_vscode_preview_and_ai_resolution(
    real_page, tmp_path: Path
) -> None:
    """Valide l'aperçu VS Code, la proposition IA et l'application réelle sur `create_conflict_repo('merge')`."""
    pg, errors = real_page
    repo_dir = create_conflict_repo(tmp_path / "conflict_ai_repo", style="merge")
    _switch_repo_in_ui(pg, repo_dir)

    pg.locator(".nav-item[data-tab='conflicts']").click()
    pg.wait_for_function(
        "() => (document.getElementById('conflicts-operation-badge')?.innerText || '').toLowerCase().includes('merge')",
        timeout=15000,
    )

    assert "merge" in pg.locator("#conflicts-operation-badge").inner_text().lower()
    assert pg.locator("#conflicts-file-count").inner_text().strip() == "1"
    assert pg.locator("#conflicts-abort-btn").is_visible()

    # Visionneuse VS Code affichée automatiquement dès sélection
    pg.locator("#conflicts-vscode-preview").wait_for(state="visible", timeout=5000)
    assert pg.locator("#conflicts-vscode-body .vscode-conflict-block").count() == 1
    assert pg.locator("#conflicts-vscode-body .vscode-ours-line").count() >= 1
    assert pg.locator("#conflicts-vscode-body .vscode-theirs-line").count() >= 1
    assert pg.locator("#conflicts-vscode-body .vscode-codelens-btn").count() == 3

    # Proposition IA réelle (MockLLM)
    pg.locator("#conflicts-resolve-btn").click()
    pg.locator("#conflicts-resolution-area").wait_for(state="visible", timeout=15000)
    resolved_text = pg.locator("#conflicts-resolved-editor").input_value()
    assert "<<<<<<<" not in resolved_text and ">>>>>>>" not in resolved_text
    assert resolved_text.strip() != ""

    # Application réelle (`git add`) et vérification dans Git
    pg.locator("#conflicts-apply-btn").click()
    pg.wait_for_timeout(900)
    unmerged = subprocess.run(
        ["git", "diff", "--name-only", "--diff-filter=U"],
        cwd=repo_dir,
        capture_output=True,
        text=True,
        check=True,
    ).stdout.strip()
    assert unmerged == "", f"Il reste des fichiers non résolus : {unmerged}"
    assert errors == [], f"Erreurs JS inattendues : {errors}"


# ==========================================================================
# 8. VRAI CONFLIT DIFF3 + RÉSOLUTION MANUELLE VIA CODELENS VS CODE
# ==========================================================================
def test_gui_real_conflict_diff3_and_vscode_codelens_resolution(
    real_page, tmp_path: Path
) -> None:
    """Valide l'affichage diff3 (`|||||||`) et la résolution manuelle via CodeLens 'Accepter entrant'."""
    pg, errors = real_page
    repo_dir = create_conflict_repo(tmp_path / "conflict_diff3_repo", style="diff3")
    _switch_repo_in_ui(pg, repo_dir)

    pg.locator(".nav-item[data-tab='conflicts']").click()
    pg.wait_for_function(
        "() => document.querySelectorAll('#conflicts-vscode-body .vscode-base-line').length >= 1",
        timeout=15000,
    )
    pg.locator("#conflicts-vscode-preview").wait_for(state="visible", timeout=5000)

    # Le bloc diff3 doit afficher la section base commune
    assert pg.locator("#conflicts-vscode-body .vscode-base-line").count() >= 1

    # Clique sur CodeLens "Accepter entrant (Theirs)" sans appeler l'IA
    pg.locator(".vscode-codelens-btn[data-choice='theirs']").click()
    pg.wait_for_timeout(300)

    # Plus aucun bloc de conflit dans l'aperçu VS Code, éditeur rempli avec la branche entrante
    assert pg.locator("#conflicts-vscode-body .vscode-conflict-block").count() == 0
    assert pg.locator("#conflicts-resolution-area").is_visible()
    assert "return x * 10" in pg.locator("#conflicts-resolved-editor").input_value()

    # Applique sur disque et vérifie le vrai fichier calcul.py
    with pg.expect_response(
        lambda r: "/api/call/ApplyConflictResolution" in r.url and r.request.method == "POST",
        timeout=15000,
    ) as apply_response:
        pg.locator("#conflicts-apply-btn").click()
    assert apply_response.value.ok
    assert "return x * 10" in (repo_dir / "calcul.py").read_text(encoding="utf-8")
    assert "<<<<<<<" not in (repo_dir / "calcul.py").read_text(encoding="utf-8")
    assert errors == [], f"Erreurs JS inattendues : {errors}"


# ==========================================================================
# 9. VRAI CONFLIT BINAIRE : APERÇU BINAIRE + GARDER THEIRS
# ==========================================================================
def test_gui_real_conflict_binary_take_theirs(real_page, tmp_path: Path) -> None:
    """Valide qu'un conflit binaire désactive l'IA, affiche l'état binaire et se résout via Garder Theirs."""
    pg, errors = real_page
    repo_dir = create_conflict_repo(tmp_path / "conflict_bin_repo", style="binary")
    _switch_repo_in_ui(pg, repo_dir)

    pg.locator(".nav-item[data-tab='conflicts']").click()
    pg.wait_for_function(
        "() => (document.getElementById('conflicts-selected-path')?.textContent || '').includes('banner.png')",
        timeout=15000,
    )
    pg.locator("#conflicts-vscode-preview").wait_for(state="visible", timeout=5000)

    assert pg.locator("#conflicts-resolve-btn").is_disabled()
    assert "binaire" in pg.locator("#conflicts-vscode-summary").inner_text().lower()

    # Résolution via Garder Theirs (pixel rouge 255,0,0 dans repo_factory)
    pg.locator("#conflicts-take-theirs-btn").click()
    pg.wait_for_function(
        "() => (document.getElementById('conflicts-file-count')?.textContent || '').trim() === '0'",
        timeout=15000,
    )
    assert (repo_dir / "assets/banner.png").read_bytes() == build_minimal_png(4, 4, (255, 0, 0))
    assert pg.locator("#conflicts-file-count").inner_text().strip() == "0"
    assert errors == [], f"Erreurs JS inattendues : {errors}"


# ==========================================================================
# 10. VRAI CONFLIT DE MERGE : ANNULATION DE L'OPÉRATION (ABORT)
# ==========================================================================
def test_gui_real_conflict_abort_operation(real_page, tmp_path: Path) -> None:
    """Valide l'annulation réelle d'un merge en conflit via `#conflicts-abort-btn`."""
    pg, errors = real_page
    repo_dir = create_conflict_repo(tmp_path / "conflict_abort_repo", style="merge")
    assert (repo_dir / ".git" / "MERGE_HEAD").exists()
    _switch_repo_in_ui(pg, repo_dir)

    pg.locator(".nav-item[data-tab='conflicts']").click()
    pg.locator("#conflicts-abort-btn").wait_for(state="visible", timeout=15000)
    assert pg.locator("#conflicts-abort-btn").is_visible()

    pg.locator("#conflicts-abort-btn").click()
    pg.wait_for_function(
        "() => (document.getElementById('conflicts-operation-badge')?.innerText || '').toLowerCase().includes('aucune fusion')",
        timeout=15000,
    )
    assert not (repo_dir / ".git" / "MERGE_HEAD").exists(), "MERGE_HEAD aurait dû être supprimé"
    assert "aucune fusion" in pg.locator("#conflicts-operation-badge").inner_text().lower()
    assert errors == [], f"Erreurs JS inattendues : {errors}"


# ==========================================================================
# 11. CONFIGURATION : LISTE DÉROULANTE MODÈLES, SAISIE MANUELLE, PYTHON & PERSISTANCE .ENV
# ==========================================================================
def test_gui_real_config_dropdown_custom_model_python_and_env_persistence(
    real_page, real_gui_server: tuple[str, Path, Path]
) -> None:
    """Valide la liste déroulante `#cfg-model`, l'option `__custom__`, Python et la persistance `.env`."""
    pg, errors = real_page
    _, isolated_app, _ = real_gui_server

    pg.locator(".nav-item[data-tab='config']").click()
    pg.wait_for_timeout(500)
    # Attend la fin du rafraîchissement initial des modèles Ollama pour éviter toute course
    pg.wait_for_function(
        "() => document.querySelectorAll('#cfg-model option').length >= 2 && !document.getElementById('cfg-refresh-models-btn')?.disabled",
        timeout=15000,
    )

    # Liste déroulante modèles : sélectionne l'option de saisie manuelle
    assert pg.locator("#cfg-model option").count() >= 2
    pg.locator("#cfg-model").select_option("__custom__")
    pg.locator("#cfg-model-custom").wait_for(state="visible", timeout=5000)
    pg.locator("#cfg-model-custom").fill("qwen3:8b")

    # Timeout + notifications -> sauvegarde automatique dans le .env isolé (plus de bouton #config-save-btn)
    assert pg.locator("#config-save-btn").count() == 0
    pg.locator("#cfg-timeout").fill("45")
    pg.locator("#cfg-notifications").evaluate("el => el.click()")
    deadline = time.time() + 10.0
    env_content = ""
    while time.time() < deadline:
        env_content = (isolated_app / ".env").read_text(encoding="utf-8")
        if (
            "OLLAMA_MODEL=qwen3:8b" in env_content
            and ("OLLAMA_TIMEOUT=45" in env_content or "OLLAMA_TIMEOUT_S=45" in env_content)
            and "ENABLE_NOTIFICATIONS=true" in env_content
        ):
            break
        pg.wait_for_timeout(200)
    assert "OLLAMA_MODEL=qwen3:8b" in env_content
    assert "OLLAMA_TIMEOUT=45" in env_content or "OLLAMA_TIMEOUT_S=45" in env_content
    assert "ENABLE_NOTIFICATIONS=true" in env_content

    # Diagnostic et validation de l'environnement Python
    pg.locator("#cfg-py-diagnose-btn").click()
    pg.wait_for_timeout(700)
    pg.locator("#cfg-py-quick-auto").click()
    pg.locator("#cfg-py-test-candidate").click()
    pg.wait_for_timeout(600)
    pg.locator("#cfg-py-save-btn").click()
    pg.wait_for_timeout(600)

    # Remet le modèle par défaut pour les tests suivants (sauvegarde automatique avec debounce)
    pg.locator("#cfg-model").select_option("__custom__")
    pg.locator("#cfg-model-custom").fill("gemma4:12b")
    reset_deadline = time.time() + 10.0
    while time.time() < reset_deadline:
        if "OLLAMA_MODEL=gemma4:12b" in (isolated_app / ".env").read_text(encoding="utf-8"):
            break
        pg.wait_for_timeout(200)
    assert "OLLAMA_MODEL=gemma4:12b" in (isolated_app / ".env").read_text(encoding="utf-8")

    assert errors == [], f"Erreurs JS inattendues : {errors}"


# ==========================================================================
# 12. GESTION D'ERREURS LLM (MOCK_AI_SCENARIO=unreachable)
# ==========================================================================
def test_gui_real_llm_unreachable_shows_error_banners(
    gui_binary: Path, playwright_browser, tmp_path: Path
) -> None:
    """Vérifie que les bannières d'erreur UI s'affichent proprement si Ollama est injoignable."""
    isolated_app = _make_isolated_app_dir(tmp_path / "err_srv", mock_interface=False)
    text_repo = create_text_repo(tmp_path / "err_text_repo", staged=True)
    conflict_repo = create_conflict_repo(tmp_path / "err_conflict_repo", style="merge")

    proc, url = _start_gui_server(
        gui_binary,
        [
            "--dev",
            "--mockIA",
            "--app-dir",
            str(isolated_app),
            "--repo",
            str(text_repo),
            "--python-bin",
            sys.executable,
            "--serve",
            "127.0.0.1:0",
        ],
        cwd=PROJECT_ROOT,
        extra_env={
            "MOCK_INTERFACE": "false",
            "MOCK_AI": "true",
            "MOCK_AI_SCENARIO": "unreachable",
        },
    )
    try:
        context, pg, errors, cdp = _open_page(playwright_browser, url)

        # Erreur sur génération de commit
        pg.locator(".nav-item[data-tab='commit']").click()
        pg.locator("#commit-generate-btn").click()
        pg.locator("#commit-error-banner").wait_for(state="visible", timeout=15000)
        assert pg.locator("#commit-error-text").inner_text().strip() != ""

        # Erreur sur résolution de conflit
        _switch_repo_in_ui(pg, conflict_repo)
        pg.locator(".nav-item[data-tab='conflicts']").click()
        pg.locator("#conflicts-vscode-preview").wait_for(state="visible", timeout=5000)
        pg.locator("#conflicts-resolve-btn").click()
        pg.locator("#conflicts-error-banner").wait_for(state="visible", timeout=15000)
        assert pg.locator("#conflicts-error-text").inner_text().strip() != ""

        assert errors == [], f"Erreurs JS inattendues : {errors}"
        _close_page(context, cdp)
    finally:
        _stop_gui_server(proc)


# ==========================================================================
# 13. MODE MOCK : DOCKER OLLAMA, LOGS, PING CHIPS ET CONFLITS SIMULÉS
# ==========================================================================
def test_gui_mock_docker_logs_ping_chips_and_conflicts_flow(mock_page) -> None:
    """Couvre Docker (start/logs/restart/clear/stop), Ping Ollama + chips cliquables et conflits mock."""
    pg, errors = mock_page

    # Conflits mock : aperçu VS Code + TakeSide(ours) + AbortOperation
    pg.locator(".nav-item[data-tab='conflicts']").click()
    pg.locator("#conflicts-refresh-btn").click()
    pg.locator("#conflicts-vscode-preview").wait_for(state="visible", timeout=5000)
    assert pg.locator("#conflicts-vscode-body .vscode-conflict-block").count() >= 1
    if pg.locator("#conflicts-take-ours-btn").is_enabled():
        pg.locator("#conflicts-take-ours-btn").click()
        pg.wait_for_timeout(400)
    if pg.locator("#conflicts-abort-btn").is_visible():
        pg.locator("#conflicts-abort-btn").click()
        pg.wait_for_timeout(400)

    # Configuration : Ping Ollama + chips cliquables synchronisés avec la liste déroulante
    pg.locator(".nav-item[data-tab='config']").click()
    pg.locator("#cfg-refresh-models-btn").click()
    pg.wait_for_timeout(700)
    assert pg.locator("#cfg-model option").count() >= 4

    pg.locator("#cfg-ping-btn").click()
    pg.wait_for_timeout(700)
    chips = pg.locator("#cfg-installed-models-list .model-chip")
    assert chips.count() >= 2
    target_model = chips.nth(1).get_attribute("data-model") or ""
    chips.nth(1).click()
    assert pg.locator("#cfg-model").input_value() == target_model

    # Contrôles Docker complets (status, start, logs, restart, clear, stop)
    pg.locator("#cfg-docker-refresh-status-btn").click()
    pg.wait_for_timeout(250)
    pg.locator("#cfg-docker-start").click()
    pg.wait_for_timeout(350)
    pg.locator("#cfg-docker-log-refresh").click()
    pg.wait_for_timeout(300)
    logs_text = pg.locator("#cfg-docker-logs-terminal").inner_text()
    assert "ollama" in logs_text.lower() or "entrypoint" in logs_text.lower()
    pg.locator("#cfg-docker-restart").click()
    pg.wait_for_timeout(250)
    pg.locator("#cfg-docker-log-clear").click()
    pg.locator("#cfg-docker-stop").click()
    pg.wait_for_timeout(250)

    assert errors == [], f"Erreurs JS inattendues : {errors}"


# ==========================================================================
# 14. PROGRESSION TEMPS RÉEL SSE + ROUTES HTTP RPC & SÉCURITÉ
# ==========================================================================
def test_gui_sse_progress_and_http_rpc_all_methods_and_security(
    mock_page, mock_gui_server: tuple[str, Path, Path]
) -> None:
    """Exerce toutes les routes HTTP RPC, la progression temps réel et les protections d'erreur."""
    pg, errors = mock_page
    url, _, isolated_repo = mock_gui_server

    # Déclenche une génération commit pour alimenter la progression temps réel (SSE + GetGenerationProgress)
    pg.locator(".nav-item[data-tab='commit']").click()
    pg.locator("#commit-generate-btn").click()
    pg.locator("#commit-proposal-area").wait_for(state="visible", timeout=10000)

    prog_resp = pg.request.post(f"{url}/api/call/GetGenerationProgress", data={"args": []})
    assert prog_resp.status == 200
    prog_payload = prog_resp.json().get("result")
    assert prog_payload is not None and prog_payload.get("kind") == "commit"

    # Chemins d'erreur HTTP (405, 404, 400, 500)
    assert pg.request.get(f"{url}/api/call/GetTargetRepo").status == 405
    assert pg.request.post(f"{url}/api/call/", data={"args": []}).status in (400, 404)
    assert pg.request.post(
        f"{url}/api/call/GetTargetRepo",
        data="{not-json",
        headers={"Content-Type": "application/json"},
    ).status == 400
    assert pg.request.post(f"{url}/api/call/UnknownMethodXYZ", data={"args": []}).status in (400, 500)
    assert pg.request.post(f"{url}/api/call/GetRecentCommits", data={"args": ["not-an-int"]}).status in (400, 500)
    assert pg.request.post(f"{url}/api/call/SetTargetRepo", data={"args": [""]}).status in (400, 500)

    # Appels valides de tous les endpoints RPC clés
    rpc_calls = [
        ("GetTargetRepo", []),
        ("GetAppRoot", []),
        ("IsDevMode", []),
        ("GetSystemSpecs", []),
        ("GetRepoStatus", []),
        ("GetDiff", []),
        ("StageAll", []),
        ("ListConflicts", []),
        ("GetConflictFilePreview", ["src/auth/login.py"]),
        ("GetConflictFilePreview", ["assets/logo.png"]),
        ("GetConfig", []),
        ("SaveNotifications", [True]),
        ("SaveConfig", ["http://localhost:11434", "gemma4:12b", 30, True, False, True]),
        ("VerifyPythonEnvironment", []),
        ("VerifyPythonCandidate", [sys.executable, False]),
        ("SavePythonBin", [sys.executable, False]),
        ("PingOllama", []),
        ("DockerOllamaStatus", []),
        ("StartDockerOllama", []),
        ("RestartDockerOllama", []),
        ("GetDockerLogs", [50]),
        ("StopDockerOllama", []),
        ("SetTargetRepo", [str(isolated_repo)]),
        ("Push", []),
        ("GetRecentCommits", [5]),
        ("SaveReleaseNotesMarkdown", ["RPC_NOTES.md", "# Notes\n"]),
    ]
    for method, args in rpc_calls:
        resp = pg.request.post(f"{url}/api/call/{method}", data={"args": args})
        assert resp.status == 200, f"RPC {method} a échoué ({resp.status}): {resp.text()}"

    # Endpoints dépendants de l'état de conflit ou fenêtre native
    for method, args in (
        ("ResolveConflict", ["src/auth/login.py"]),
        ("ApplyConflictResolution", ["src/auth/login.py", "resolved\n"]),
        ("TakeSide", ["assets/logo.png", "ours"]),
        ("AbortOperation", []),
        ("ChooseDirectory", []),
    ):
        resp = pg.request.post(f"{url}/api/call/{method}", data={"args": args})
        assert resp.status in (200, 400, 500)

    assert errors == [], f"Erreurs JS inattendues : {errors}"


def test_gui_real_conflict_preview_blocks_path_traversal(
    real_page, real_gui_server: tuple[str, Path, Path]
) -> None:
    """Vérifie que `GetConflictFilePreview` refuse tout chemin hors du dépôt cible (`../`)."""
    pg, _ = real_page
    url, _, _ = real_gui_server
    resp = pg.request.post(
        f"{url}/api/call/GetConflictFilePreview",
        data={"args": ["../../../etc/passwd"]},
    )
    assert resp.status == 500
    assert "hors du dépôt" in resp.text().lower()


# ==========================================================================
# 16. MODE STANDALONE (setupFallbackApi) + BOUTONS COPIE, PUSH, DOCKER PING & POLLING
# ==========================================================================
def test_gui_standalone_fallback_api_and_toolbar_actions(
    playwright_browser, mock_gui_server: tuple[str, Path, Path]
) -> None:
    """Force le mode autonome (`setupFallbackApi`) et exerce toutes ses méthodes, copies, push et polling."""
    url, _, _ = mock_gui_server
    context = playwright_browser.new_context(
        viewport={"width": 1440, "height": 900},
        permissions=["clipboard-read", "clipboard-write"],
    )
    pg = context.new_page()
    errors: list[str] = []
    pg.on("pageerror", lambda err: errors.append(str(err)))

    # Active la collecte V8 si JSCOV_DIR est défini
    cdp = None
    jscov_dir = os.environ.get("JSCOV_DIR", "").strip()
    if jscov_dir:
        Path(jscov_dir).mkdir(parents=True, exist_ok=True)
        cdp = context.new_cdp_session(pg)
        cdp.send("Profiler.enable")
        cdp.send("Profiler.startPreciseCoverage", {"callCount": True, "detailed": True})

    # Coupe /api/health pour forcer le basculement sur setupFallbackApi()
    pg.route("**/api/health", lambda route: route.abort())
    pg.goto(url, wait_until="domcontentloaded")
    pg.locator("body[data-app-ready='true']").wait_for(timeout=10000)

    try:
        # Dashboard : Parcourir, Stage All, Push, Générer un commit
        pg.locator("#btn-browse-repo").click()
        pg.wait_for_timeout(200)
        pg.locator("#dash-btn-stage-all").click()
        pg.locator("#dash-btn-push").click()
        pg.locator("#dash-btn-gen-commit").click()
        pg.locator("#commit-proposal-area").wait_for(state="visible", timeout=10000)

        # Diffs & Commits : copie patch, copie commit, type imposé, feedback, apply, post-commit push
        pg.locator("#diff-copy-patch-btn").click()
        pg.locator("#commit-copy-btn").click()
        pg.locator("#commit-feedback-input").fill("plus court")
        pg.locator("#commit-refine-btn").click()
        pg.locator("#commit-proposal-area").wait_for(state="visible", timeout=10000)
        pg.locator("#commit-forced-type-area button.type-chip[data-type='docs']").click()
        pg.locator("#commit-proposal-area").wait_for(state="visible", timeout=10000)
        pg.locator("#commit-apply-btn").click()
        pg.locator("#post-commit-push-prompt").wait_for(state="visible", timeout=5000)
        pg.locator("#btn-post-commit-push").click()
        pg.locator("#commit-push-btn").click()

        # Release Notes : preset 10 commits, dernier tag, génération, copie, sauvegarde
        pg.locator(".nav-item[data-tab='release-notes']").click()
        pg.wait_for_timeout(300)
        pg.locator("#rn-preset-last-10").click()
        pg.locator("#rn-preset-last-tag").click()
        pg.locator("#rn-generate-btn").click()
        pg.locator("#rn-result-area").wait_for(state="visible", timeout=10000)
        pg.locator("#rn-copy-btn").click()
        pg.locator("#rn-save-file-btn").click()

        # Conflits (mode fallback)
        pg.locator(".nav-item[data-tab='conflicts']").click()
        pg.locator("#conflicts-refresh-btn").click()

        # Type imposé sans commentaire en mode fallback (couvre ImposeCommitType(type, ""))
        pg.locator(".nav-item[data-tab='commit']").click()
        pg.locator("#commit-feedback-input").fill("")
        pg.locator("#commit-forced-type-area button.type-chip[data-type='fix']").click()
        pg.locator("#commit-proposal-area").wait_for(state="visible", timeout=10000)

        # Configuration : Ping Ollama, Docker ping, start/restart/stop/logs/lines/copy/autorefresh, Python
        pg.locator(".nav-item[data-tab='config']").click()
        pg.wait_for_timeout(400)
        pg.locator("#cfg-ping-btn").click()
        pg.locator("#cfg-docker-ping-btn").click()
        pg.locator("#cfg-docker-start").click()
        pg.locator("#cfg-docker-restart").click()
        pg.locator("#cfg-docker-log-lines").select_option("50")
        pg.locator("#cfg-docker-log-refresh").click()
        pg.locator("#cfg-docker-log-copy").click()
        pg.locator("#cfg-docker-log-autorefresh").evaluate("el => el.click()")
        pg.locator("#cfg-docker-log-autorefresh").evaluate("el => el.click()")
        pg.locator("#cfg-docker-stop").click()
        pg.locator("#cfg-py-quick-monenv").click()
        pg.locator("#cfg-py-test-candidate").click()
        pg.locator("#cfg-py-save-btn").click()
        pg.locator("#cfg-py-diagnose-btn").click()
        pg.locator("#cfg-notifications").evaluate("el => el.click()")
        pg.wait_for_timeout(300)

        assert errors == [], f"Erreurs JS inattendues en mode fallback : {errors}"
    finally:
        _close_page(context, cdp)


# ==========================================================================
# 17. BRANCHES D'ERREUR UI, ÉTATS DOCKER (PULLING / READY) ET CODELENS OURS/BOTH
# ==========================================================================
def test_gui_ui_error_branches_docker_states_and_codelens_ours_both(
    playwright_browser, mock_gui_server: tuple[str, Path, Path]
) -> None:
    """Couvre les branches d'erreur Python/Docker/Ollama/Commit et les choix CodeLens Ours & Both."""
    url, _, _ = mock_gui_server
    context, pg, errors, cdp = _open_page(playwright_browser, url)

    try:
        # 1. Simule une erreur d'environnement Python (dépendances manquantes -> bannière + bouton Fix)
        pg.route(
            "**/api/call/VerifyPythonEnvironment",
            lambda route: route.fulfill(
                status=200,
                content_type="application/json",
                body=json.dumps({
                    "result": {
                        "success": False,
                        "executable": "/usr/bin/python3",
                        "version": "3.12.0",
                        "missing_deps": ["GitPython", "PyYAML"],
                        "app_load_error": "ModuleNotFoundError: git",
                    }
                }),
            ),
        )
        pg.locator("#btn-global-refresh").click()
        pg.evaluate("() => window.go || true")
        # Déclenche checkPythonStatus + diagnostic en ouvrant Config
        pg.locator(".nav-item[data-tab='config']").click()
        pg.locator("#cfg-py-diagnose-btn").click()
        pg.wait_for_function(
            "() => (document.getElementById('cfg-py-report-card')?.innerText || '').toLowerCase().includes('non conforme')",
            timeout=5000,
        )
        assert "non conforme" in pg.locator("#cfg-py-report-card").inner_text().lower()
        pg.unroute("**/api/call/VerifyPythonEnvironment")

        # 2. Simule Docker en état is_pulling puis is_ready + Docker ping injoignable
        pg.route(
            "**/api/call/DockerOllamaStatus",
            lambda route: route.fulfill(
                status=200,
                content_type="application/json",
                body=json.dumps({
                    "result": {
                        "success": True,
                        "running": True,
                        "is_pulling": True,
                        "pull_info": "pulling manifest 42%",
                        "state": "running",
                    }
                }),
            ),
        )
        pg.locator("#cfg-docker-refresh-status-btn").click()
        pg.wait_for_timeout(300)
        assert "téléchargement" in pg.locator("#cfg-docker-badge").inner_text().lower()
        pg.unroute("**/api/call/DockerOllamaStatus")

        pg.route(
            "**/api/call/DockerOllamaStatus",
            lambda route: route.fulfill(
                status=200,
                content_type="application/json",
                body=json.dumps({
                    "result": {
                        "success": True,
                        "running": True,
                        "is_ready": True,
                        "state": "running",
                    }
                }),
            ),
        )
        pg.locator("#cfg-docker-refresh-status-btn").click()
        pg.wait_for_timeout(300)
        assert "prêt" in pg.locator("#cfg-docker-badge").inner_text().lower()
        pg.unroute("**/api/call/DockerOllamaStatus")

        # 3. Ping Ollama injoignable + sauvegarde config avec modèle personnalisé vide
        pg.route(
            "**/api/call/PingOllama",
            lambda route: route.fulfill(
                status=200,
                content_type="application/json",
                body=json.dumps({
                    "result": {"success": True, "reachable": False, "error": "connection refused"}
                }),
            ),
        )
        pg.locator("#cfg-ping-btn").click()
        pg.locator("#cfg-docker-ping-btn").click()
        pg.wait_for_timeout(300)
        assert "injoignable" in pg.locator("#cfg-ping-result").inner_text().lower()
        pg.unroute("**/api/call/PingOllama")

        pg.locator("#cfg-model").select_option("__custom__")
        pg.locator("#cfg-model-custom").fill("")
        pg.wait_for_timeout(900)
        pg.wait_for_timeout(200)

        # 4. Push en échec + ApplyCommit avec message vide
        pg.route(
            "**/api/call/Push",
            lambda route: route.fulfill(
                status=200,
                content_type="application/json",
                body=json.dumps({"result": {"success": False, "error": "remote rejected"}}),
            ),
        )
        pg.locator(".nav-item[data-tab='commit']").click()
        pg.locator("#commit-generate-btn").click()
        pg.locator("#commit-proposal-area").wait_for(state="visible", timeout=10000)
        pg.locator("#commit-full-message").fill("")
        pg.locator("#commit-apply-btn").click()
        pg.locator("#commit-push-btn").click()
        pg.wait_for_timeout(250)
        pg.unroute("**/api/call/Push")

        # 5. Visionneuse VS Code Conflits : CodeLens "Accepter actuel (Ours)" et "Accepter les deux"
        pg.route(
            "**/api/call/ListConflicts",
            lambda route: route.fulfill(
                status=200,
                content_type="application/json",
                body=json.dumps({
                    "result": {
                        "success": True,
                        "operation": "merge",
                        "in_progress": True,
                        "conflicts": [
                            {
                                "path": "src/demo.py",
                                "conflict_type": "both_modified",
                                "resolution_supported": True,
                                "section_count": 2,
                            }
                        ],
                    }
                }),
            ),
        )
        pg.route(
            "**/api/call/GetConflictFilePreview",
            lambda route: route.fulfill(
                status=200,
                content_type="application/json",
                body=json.dumps({
                    "result": {
                        "success": True,
                        "file_path": "src/demo.py",
                        "content": (
                            "<<<<<<< HEAD\nA = 1\n=======\nA = 2\n>>>>>>> incoming\n\n"
                            "<<<<<<< HEAD\nB = 1\n=======\nB = 2\n>>>>>>> incoming\n"
                        ),
                        "is_binary": False,
                    }
                }),
            ),
        )
        pg.locator(".nav-item[data-tab='conflicts']").click()
        pg.locator("#conflicts-vscode-preview").wait_for(state="visible", timeout=5000)
        pg.wait_for_function(
            "() => document.querySelectorAll('#conflicts-vscode-body .vscode-conflict-block').length === 2",
            timeout=5000,
        )
        assert pg.locator("#conflicts-vscode-body .vscode-conflict-block").count() == 2

        # Résout le 1er bloc avec "Accepter actuel (Ours)" et le 2e avec "Accepter les deux"
        pg.locator(".vscode-codelens-btn[data-choice='ours']").first.click()
        pg.wait_for_timeout(200)
        assert pg.locator("#conflicts-vscode-body .vscode-conflict-block").count() == 1
        pg.locator(".vscode-codelens-btn[data-choice='both']").first.click()
        pg.wait_for_timeout(200)
        assert pg.locator("#conflicts-vscode-body .vscode-conflict-block").count() == 0
        resolved = pg.locator("#conflicts-resolved-editor").input_value()
        assert "A = 1" in resolved and "B = 1" in resolved and "B = 2" in resolved

        assert errors == [], f"Erreurs JS inattendues : {errors}"
    finally:
        _close_page(context, cdp)


# ==========================================================================
# 18. COUVERTURE EXHAUSTIVE DES ERREURS HTTP 500, ÉTATS LIMITES ET POLLING
# ==========================================================================
def test_gui_exhaustive_http_errors_empty_states_and_polling(
    playwright_browser, mock_gui_server: tuple[str, Path, Path]
) -> None:
    """Couvre méthodiquement les blocs catch (err), états vides, thèmes, Wails EventsOn et polling Docker."""
    url, _, _ = mock_gui_server

    def _fulfill_json(payload: dict, status: int = 200):
        return lambda route: route.fulfill(
            status=status,
            content_type="application/json",
            body=json.dumps(payload),
        )

    def _fulfill_500(msg: str = "erreur simulée"):
        return _fulfill_json({"error": msg}, status=500)

    # ------------------------------------------------------------------
    # Phase A : démarrage thème clair + erreurs d'initialisation + EventsOn
    # ------------------------------------------------------------------
    ctx_a = playwright_browser.new_context(viewport={"width": 1440, "height": 900})
    pg_a = ctx_a.new_page()
    errors_a: list[str] = []
    pg_a.on("pageerror", lambda err: errors_a.append(str(err)))
    cdp_a = None
    jscov_dir = os.environ.get("JSCOV_DIR", "").strip()
    if jscov_dir:
        Path(jscov_dir).mkdir(parents=True, exist_ok=True)
        cdp_a = ctx_a.new_cdp_session(pg_a)
        cdp_a.send("Profiler.enable")
        cdp_a.send("Profiler.startPreciseCoverage", {"callCount": True, "detailed": True})

    pg_a.add_init_script("""
        localStorage.setItem('gitelligence_theme', 'light');
        window.runtime = {
            EventsOn: (ev, cb) => {
                window.__wailsEvents = window.__wailsEvents || {};
                window.__wailsEvents[ev] = cb;
            }
        };
    """)
    for method in (
        "IsDevMode",
        "GetTargetRepo",
        "GetRepoStatus",
        "GetSystemSpecs",
        "GetConfig",
        "VerifyPythonEnvironment",
        "DockerOllamaStatus",
        "PingOllama",
    ):
        pg_a.route(f"**/api/call/{method}", _fulfill_500(f"échec init {method}"))
    pg_a.route("**/api/call/GetRecentCommits", _fulfill_json({"result": {"success": True, "commits": []}}))

    try:
        pg_a.goto(url, wait_until="domcontentloaded")
        pg_a.locator("body[data-app-ready='true']").wait_for(timeout=10000)
        pg_a.wait_for_timeout(350)

        # Déclenche manuellement le callback EventsOn enregistré
        pg_a.evaluate("() => window.__wailsEvents?.['generation:progress']?.({kind:'commit', phase:'generating', total_tokens:5})")
        # Clic sur le bouton Fix de la bannière Python -> redirige vers Config
        if pg_a.locator("#btn-fix-python").is_visible():
            pg_a.locator("#btn-fix-python").click()
            pg_a.wait_for_timeout(200)

        # Test SaveConfig hors devMode (isDevMode=false) + erreur SaveNotifications + SaveConfig success=false
        pg_a.unroute("**/api/call/GetConfig")
        pg_a.unroute("**/api/call/PingOllama")
        pg_a.locator(".nav-item[data-tab='config']").click()
        pg_a.wait_for_function(
            "() => (document.getElementById('cfg-model')?.options?.length || 0) >= 2",
            timeout=5000,
        )
        pg_a.route("**/api/call/SaveNotifications", _fulfill_500("échec notif"))
        pg_a.route("**/api/call/SaveConfig", _fulfill_json({"result": {"success": False, "error": "échec save"}}))
        pg_a.locator("#cfg-model").select_option("__custom__")
        pg_a.locator("#cfg-model-custom").fill("qwen2.5:7b")
        pg_a.wait_for_timeout(900)

        # Test SavePythonBin retournant success=false (section masquée hors --dev)
        assert not pg_a.locator("#cfg-python-section").is_visible()
        pg_a.route("**/api/call/SavePythonBin", _fulfill_json({"result": {"success": False, "error": "binaire invalide"}}))
        pg_a.locator("#cfg-py-save-btn").evaluate("el => el.click()")
        pg_a.wait_for_timeout(200)

        assert errors_a == [], f"Erreurs JS phase A : {errors_a}"
    finally:
        _close_page(ctx_a, cdp_a)

    # ------------------------------------------------------------------
    # Phase B : couverture des erreurs sur tous les onglets + polling Docker
    # ------------------------------------------------------------------
    context, pg, errors, cdp = _open_page(playwright_browser, url)
    try:
        # 1. Dashboard : ChooseDirectory & SetTargetRepo en erreur, Docker inactif, Ollama hors ligne
        pg.route("**/api/call/ChooseDirectory", _fulfill_500("sélection annulée"))
        pg.locator("#btn-browse-repo").click()
        pg.wait_for_timeout(150)
        pg.unroute("**/api/call/ChooseDirectory")

        pg.route("**/api/call/SetTargetRepo", _fulfill_500("dépôt invalide"))
        pg.locator("#target-repo-input").fill("/chemin/invalide")
        pg.locator("#btn-apply-repo").click()
        pg.wait_for_timeout(200)
        pg.unroute("**/api/call/SetTargetRepo")

        pg.route("**/api/call/DockerOllamaStatus", _fulfill_json({"result": {"success": True, "running": False}}))
        pg.route("**/api/call/PingOllama", _fulfill_json({"result": {"success": True, "reachable": False}}))
        pg.locator("#btn-global-refresh").click()
        pg.wait_for_timeout(300)
        pg.unroute("**/api/call/DockerOllamaStatus")
        pg.unroute("**/api/call/PingOllama")

        # 2. Diffs & Commits : StageAll / Push / GenerateCommit / ApplyCommit (success=false + HTTP 500)
        pg.locator(".nav-item[data-tab='commit']").click()

        pg.route("**/api/call/StageAll", _fulfill_json({"result": {"success": False, "error": "stage refusé"}}))
        pg.locator("#diff-stage-all-btn").click()
        pg.wait_for_timeout(150)
        pg.unroute("**/api/call/StageAll")
        pg.route("**/api/call/StageAll", _fulfill_500("stage 500"))
        pg.locator("#diff-stage-all-btn").click()
        pg.wait_for_timeout(150)
        pg.unroute("**/api/call/StageAll")

        pg.route("**/api/call/GenerateCommit", _fulfill_json({"result": {"success": False, "error": "IA KO"}}))
        pg.locator("#commit-generate-btn").click()
        pg.wait_for_timeout(200)
        pg.unroute("**/api/call/GenerateCommit")
        pg.route("**/api/call/GenerateCommit", _fulfill_500("generate 500"))
        pg.locator("#commit-generate-btn").click()
        pg.wait_for_timeout(200)
        pg.unroute("**/api/call/GenerateCommit")

        # Génère un vrai commit mock pour rendre visibles ApplyCommit et Push
        pg.locator("#commit-generate-btn").click()
        pg.locator("#commit-proposal-area").wait_for(state="visible", timeout=10000)

        pg.route("**/api/call/Push", _fulfill_500("push 500"))
        pg.locator("#commit-push-btn").click()
        pg.wait_for_timeout(150)
        pg.unroute("**/api/call/Push")

        pg.route("**/api/call/ApplyCommit", _fulfill_json({"result": {"success": False, "error": "commit refusé"}}))
        pg.locator("#commit-apply-btn").click()
        pg.wait_for_timeout(150)
        pg.unroute("**/api/call/ApplyCommit")
        pg.route("**/api/call/ApplyCommit", _fulfill_500("apply 500"))
        pg.locator("#commit-apply-btn").click()
        pg.wait_for_timeout(150)
        pg.unroute("**/api/call/ApplyCommit")

        # 3. Release Notes : vide, 500, >=6 commits (tag sur HEAD, sans tag), filtres vides, clics items, erreurs RN & Save
        pg.route("**/api/call/GetRecentCommits", _fulfill_json({"result": {"success": True, "commits": []}}))
        pg.locator(".nav-item[data-tab='release-notes']").click()
        pg.wait_for_timeout(250)
        pg.locator("#rn-generate-btn").click()
        pg.wait_for_timeout(150)
        pg.unroute("**/api/call/GetRecentCommits")

        pg.route("**/api/call/GetRecentCommits", _fulfill_500("commits 500"))
        pg.locator("#rn-refresh-commits-btn").click()
        pg.wait_for_timeout(200)
        pg.unroute("**/api/call/GetRecentCommits")

        # Historique de 6 commits avec tag sur HEAD uniquement, puis sans aucun tag
        commits_head_tag = [
            {"sha": f"abc000{i}123456", "message": f"feat: commit {i}", "author": "Maxence", "date": "2026-12-10", "tag": "v2.0.0" if i == 0 else ""}
            for i in range(6)
        ]
        pg.route("**/api/call/GetRecentCommits", _fulfill_json({"result": {"success": True, "commits": commits_head_tag}}))
        pg.locator("#rn-refresh-commits-btn").click()
        pg.wait_for_timeout(250)
        pg.locator("#rn-preset-last-tag").click()
        pg.wait_for_timeout(150)
        # Filtres sans résultat
        pg.locator("#rn-search-start").fill("zzzz-inexistant")
        pg.locator("#rn-search-end").fill("zzzz-inexistant")
        pg.wait_for_timeout(150)
        pg.locator("#rn-search-start").fill("")
        pg.locator("#rn-search-end").fill("")
        pg.wait_for_timeout(150)
        # Clic manuel sur un commit de départ et un commit d'arrivée
        pg.locator("#rn-commits-list-start .picker-commit-item").nth(2).click()
        pg.locator("#rn-commits-list-end .picker-commit-item").nth(1).click()
        pg.unroute("**/api/call/GetRecentCommits")

        commits_no_tag = [
            {"sha": f"def000{i}123456", "message": f"fix: commit {i}", "author": "Maxence", "date": "2026-12-10", "tag": ""}
            for i in range(3)
        ]
        pg.route("**/api/call/GetRecentCommits", _fulfill_json({"result": {"success": True, "commits": commits_no_tag}}))
        pg.locator("#rn-refresh-commits-btn").click()
        pg.wait_for_timeout(200)
        pg.locator("#rn-preset-last-tag").click()
        pg.unroute("**/api/call/GetRecentCommits")

        # Erreurs GetReleaseNotes (success=false + 500) + Markdown avec #### + Save vide + Save 500
        pg.route("**/api/call/GetReleaseNotes", _fulfill_json({"result": {"success": False, "error": "plage invalide"}}))
        pg.locator("#rn-generate-btn").click()
        pg.wait_for_timeout(200)
        pg.unroute("**/api/call/GetReleaseNotes")
        pg.route("**/api/call/GetReleaseNotes", _fulfill_500("rn 500"))
        pg.locator("#rn-generate-btn").click()
        pg.wait_for_timeout(200)
        pg.unroute("**/api/call/GetReleaseNotes")

        pg.route(
            "**/api/call/GetReleaseNotes",
            _fulfill_json({"result": {"success": True, "content": "# Release\n#### Détails techniques\n- item 1"}}),
        )
        pg.locator("#rn-generate-btn").click()
        pg.locator("#rn-result-area").wait_for(state="visible", timeout=5000)
        pg.unroute("**/api/call/GetReleaseNotes")

        pg.locator(".subtab-btn[data-subtab='rn-raw']").click()
        pg.locator("#rn-raw-markdown").fill("")
        pg.locator("#rn-save-file-btn").click()
        pg.wait_for_timeout(150)
        pg.locator("#rn-raw-markdown").fill("# Notes")
        pg.route("**/api/call/SaveReleaseNotesMarkdown", _fulfill_500("save rn 500"))
        pg.locator("#rn-save-file-btn").click()
        pg.wait_for_timeout(150)
        pg.unroute("**/api/call/SaveReleaseNotesMarkdown")

        # 4. Conflits : 2 fichiers (clic sur le 2e), erreurs preview/resolve/apply/take-side/abort
        pg.route(
            "**/api/call/ListConflicts",
            _fulfill_json({
                "result": {
                    "success": True,
                    "operation": "merge",
                    "in_progress": True,
                    "conflicts": [
                        {"path": "a.py", "conflict_type": "both_modified", "resolution_supported": True, "section_count": 1},
                        {"path": "b.py", "conflict_type": "both_modified", "resolution_supported": True, "section_count": 1},
                    ],
                }
            }),
        )
        pg.route("**/api/call/GetConflictFilePreview", _fulfill_json({"result": {"success": False, "error": "illisible"}}))
        pg.locator(".nav-item[data-tab='conflicts']").click()
        pg.wait_for_timeout(250)
        pg.unroute("**/api/call/GetConflictFilePreview")
        pg.route("**/api/call/GetConflictFilePreview", _fulfill_500("preview 500"))
        pg.locator("#conflicts-files-container [data-conflict-path]").nth(1).click()
        pg.wait_for_timeout(250)
        pg.unroute("**/api/call/GetConflictFilePreview")

        pg.route("**/api/call/ResolveConflict", _fulfill_json({"result": {"success": False, "error": "resolve ko"}}))
        pg.locator("#conflicts-resolve-btn").click()
        pg.wait_for_timeout(200)
        pg.unroute("**/api/call/ResolveConflict")

        # Ouvre l'éditeur de résolution pour tester ApplyConflictResolution en échec + 500
        pg.route(
            "**/api/call/ResolveConflict",
            _fulfill_json({"result": {"success": True, "file_path": "b.py", "resolved_full_content": "x = 1\n", "sections": []}}),
        )
        pg.locator("#conflicts-resolve-btn").click()
        pg.locator("#conflicts-apply-btn").wait_for(state="visible", timeout=5000)
        pg.unroute("**/api/call/ResolveConflict")

        pg.route("**/api/call/ApplyConflictResolution", _fulfill_json({"result": {"success": False, "error": "apply ko"}}))
        pg.locator("#conflicts-apply-btn").click()
        pg.wait_for_timeout(150)
        pg.unroute("**/api/call/ApplyConflictResolution")
        pg.route("**/api/call/ApplyConflictResolution", _fulfill_500("apply 500"))
        pg.locator("#conflicts-apply-btn").click()
        pg.wait_for_timeout(150)
        pg.unroute("**/api/call/ApplyConflictResolution")

        pg.route("**/api/call/TakeSide", _fulfill_json({"result": {"success": False, "error": "take ko"}}))
        pg.locator("#conflicts-take-ours-btn").click()
        pg.wait_for_timeout(150)
        pg.unroute("**/api/call/TakeSide")
        pg.route("**/api/call/TakeSide", _fulfill_500("take 500"))
        pg.locator("#conflicts-take-theirs-btn").click()
        pg.wait_for_timeout(150)
        pg.unroute("**/api/call/TakeSide")

        pg.route("**/api/call/AbortOperation", _fulfill_json({"result": {"success": False, "error": "abort ko"}}))
        pg.locator("#conflicts-abort-btn").click()
        pg.wait_for_timeout(150)
        pg.unroute("**/api/call/AbortOperation")
        pg.route("**/api/call/AbortOperation", _fulfill_500("abort 500"))
        pg.locator("#conflicts-abort-btn").click()
        pg.wait_for_timeout(150)
        pg.unroute("**/api/call/AbortOperation")
        pg.unroute("**/api/call/ListConflicts")

        # 5. Configuration : erreurs PingOllama, VerifyPythonCandidate, Docker health/logs/start/stop/restart
        pg.locator(".nav-item[data-tab='config']").click()
        pg.wait_for_timeout(250)

        pg.route("**/api/call/PingOllama", _fulfill_500("ping 500"))
        pg.locator("#cfg-refresh-models-btn").click()
        pg.locator("#cfg-ping-btn").click()
        pg.locator("#cfg-docker-ping-btn").click()
        pg.wait_for_timeout(250)
        pg.unroute("**/api/call/PingOllama")

        pg.route("**/api/call/VerifyPythonCandidate", _fulfill_json({"result": {"success": False, "missing_deps": ["pydantic"], "app_load_error": "boom"}}))
        pg.locator("#cfg-py-test-candidate").click()
        pg.wait_for_timeout(200)
        pg.unroute("**/api/call/VerifyPythonCandidate")
        pg.route("**/api/call/VerifyPythonCandidate", _fulfill_500("verify 500"))
        pg.locator("#cfg-py-test-candidate").click()
        pg.wait_for_timeout(200)
        pg.unroute("**/api/call/VerifyPythonCandidate")

        # Docker health = starting, unhealthy, success=false, HTTP 500
        for docker_payload in (
            {"result": {"success": True, "running": True, "health": "starting", "state": "running"}},
            {"result": {"success": True, "running": True, "health": "unhealthy", "state": "running"}},
            {"result": {"success": False, "error": "docker absent"}},
        ):
            pg.route("**/api/call/DockerOllamaStatus", _fulfill_json(docker_payload))
            pg.locator("#cfg-docker-refresh-status-btn").click()
            pg.wait_for_timeout(150)
            pg.unroute("**/api/call/DockerOllamaStatus")

        pg.route("**/api/call/DockerOllamaStatus", _fulfill_500("docker 500"))
        pg.locator("#cfg-docker-refresh-status-btn").click()
        pg.wait_for_timeout(150)
        pg.unroute("**/api/call/DockerOllamaStatus")

        # Docker logs avec lignes pull/error, puis success=false, puis 500
        pg.route(
            "**/api/call/GetDockerLogs",
            _fulfill_json({"result": {"success": True, "logs": "pulling manifest 50%\nERROR: failed to bind\ninfo ready"}}),
        )
        pg.locator("#cfg-docker-log-refresh").click()
        pg.wait_for_timeout(150)
        pg.unroute("**/api/call/GetDockerLogs")
        pg.route("**/api/call/GetDockerLogs", _fulfill_json({"result": {"success": False, "error": "no logs"}}))
        pg.locator("#cfg-docker-log-refresh").click()
        pg.wait_for_timeout(150)
        pg.unroute("**/api/call/GetDockerLogs")
        pg.route("**/api/call/GetDockerLogs", _fulfill_500("logs 500"))
        pg.locator("#cfg-docker-log-refresh").click()
        pg.wait_for_timeout(150)
        pg.unroute("**/api/call/GetDockerLogs")

        # Start / Stop / Restart Docker (success=false puis 500)
        for btn_id, rpc_name in (
            ("#cfg-docker-start", "StartDockerOllama"),
            ("#cfg-docker-stop", "StopDockerOllama"),
            ("#cfg-docker-restart", "RestartDockerOllama"),
        ):
            pg.route(f"**/api/call/{rpc_name}", _fulfill_json({"result": {"success": False, "error": "docker ko"}}))
            pg.locator(btn_id).click()
            pg.wait_for_timeout(150)
            pg.unroute(f"**/api/call/{rpc_name}")
            pg.route(f"**/api/call/{rpc_name}", _fulfill_500("docker 500"))
            pg.locator(btn_id).click()
            pg.wait_for_timeout(150)
            pg.unroute(f"**/api/call/{rpc_name}")

        # 6. Polling Docker réel via horloge accélérée (startDockerPolling + startActiveDockerWatch)
        pg.clock.install()
        pg.locator("#cfg-docker-log-autorefresh").evaluate("el => { if (!el.checked) el.click(); }")
        pg.clock.run_for(5500)
        pg.locator("#cfg-docker-log-autorefresh").evaluate("el => { if (el.checked) el.click(); }")
        pg.clock.run_for(5500)
        pg.locator("#cfg-docker-start").click()
        pg.clock.run_for(3500)

        assert errors == [], f"Erreurs JS phase B : {errors}"
    finally:
        _close_page(context, cdp)


# ==========================================================================
# 20. ONGLET MERGE / REBASE : ANALYSE, STRATÉGIES, DIAGNOSTICS ET ACTIONS
# ==========================================================================
def test_gui_merge_rebase_flow_and_diagnostics(
    playwright_browser, mock_gui_server: tuple[str, Path, Path]
) -> None:
    """Couvre le parcours Merge / Rebase, les 11 diagnostics de blocage et les actions rapides."""
    url, _, _ = mock_gui_server
    context, pg, errors, cdp = _open_page(playwright_browser, url)

    try:
        # 1. Ouverture de l'onglet Merge / Rebase et chargement des branches mock
        pg.locator(".nav-item[data-tab='merge']").click()
        pg.wait_for_function(
            "() => document.querySelectorAll('#merge-branches-list .merge-branch-item').length > 0",
            timeout=5000,
        )
        assert pg.locator("#view-merge").is_visible()

        # 2. Sélection d'une branche, changement de stratégie et exécution
        pg.route(
            "**/api/call/AnalyzeIntegration",
            lambda route: route.fulfill(
                status=200,
                content_type="application/json",
                body=json.dumps({
                    "result": {
                        "success": True,
                        "current_branch": "feat/demo",
                        "target": "dev",
                        "ahead": 1,
                        "behind": 2,
                        "can_fast_forward": False,
                        "current_published": True,
                        "recommended": "merge",
                        "reason": "Branches divergentes",
                        "blockers": [],
                    }
                }),
            ),
        )
        pg.locator("#merge-branches-list .merge-branch-item").first.click()
        pg.wait_for_function(
            "() => document.getElementById('merge-strategy-card')?.style.display === 'block'",
            timeout=5000,
        )
        pg.locator(".merge-strategy-option[data-strategy='rebase']").click()
        pg.locator(".merge-strategy-option[data-strategy='merge-no-ff']").click()
        pg.locator(".merge-strategy-option[data-strategy='merge']").click()
        pg.route(
            "**/api/call/Integrate",
            lambda route: route.fulfill(
                status=200,
                content_type="application/json",
                body=json.dumps({
                    "result": {
                        "success": True,
                        "status": "ok",
                        "strategy": "merge",
                        "message": "Intégration réussie",
                        "sha": "abc1234",
                    }
                }),
            ),
        )
        pg.locator("#merge-execute-btn").click()
        pg.wait_for_function(
            "() => document.getElementById('merge-result-card')?.style.display === 'block'",
            timeout=5000,
        )
        pg.unroute("**/api/call/Integrate")
        pg.unroute("**/api/call/AnalyzeIntegration")
        pg.locator("#merge-result-reset-btn").click()
        pg.wait_for_function(
            "() => document.querySelectorAll('#merge-branches-list .merge-branch-item').length > 0",
            timeout=5000,
        )

        # 3. Parcours des cas de blocage (diagnoseMergeIssue + renderMergeDiagnosticCard)
        blocker_cases = [
            "would be overwritten by merge: untracked file",
            "local changes would be overwritten by merge",
            "CONFLICT (content): Merge conflict in app.py",
            "refusing to merge unrelated histories",
            "Not possible to fast-forward, aborting.",
            "MERGE_HEAD exists",
            "not something we can merge",
            "gpg failed to sign the data",
            "pre-merge-commit hook failed",
            "must be run in a work tree",
            "Merging is blocked",
            "erreur inconnue de fusion",
        ]
        for blocker in blocker_cases:
            def _make_handler(msg: str):
                def _handler(route):
                    route.fulfill(
                        status=200,
                        content_type="application/json",
                        body=json.dumps({
                            "result": {
                                "success": True,
                                "current_branch": "feat/demo",
                                "target": "dev",
                                "ahead": 1,
                                "behind": 2,
                                "can_fast_forward": False,
                                "current_published": False,
                                "recommended": "merge",
                                "reason": "Blocage simulé",
                                "blockers": [msg],
                            }
                        }),
                    )
                return _handler

            pg.route("**/api/call/AnalyzeIntegration", _make_handler(blocker))
            pg.locator("#merge-branches-list .merge-branch-item").first.click()
            pg.wait_for_function(
                "() => document.getElementById('merge-blockers-box')?.style.display === 'block'",
                timeout=5000,
            )
            assert "Pourquoi :" in pg.locator("#merge-blockers-box").inner_text()
            pg.unroute("**/api/call/AnalyzeIntegration")

        # 4. Clic sur les actions rapides (stash, commit, conflicts)
        pg.route(
            "**/api/call/AnalyzeIntegration",
            lambda route: route.fulfill(
                status=200,
                content_type="application/json",
                body=json.dumps({
                    "result": {
                        "success": True,
                        "current_branch": "feat/demo",
                        "target": "dev",
                        "ahead": 1,
                        "behind": 2,
                        "can_fast_forward": False,
                        "current_published": False,
                        "recommended": "merge",
                        "reason": "Modifications locales",
                        "blockers": ["local changes would be overwritten by merge"],
                    }
                }),
            ),
        )
        pg.locator("#merge-branches-list .merge-branch-item").first.click()
        pg.wait_for_selector(".merge-diag-action-btn[data-fix-action='stash']", timeout=5000)
        pg.locator(".merge-diag-action-btn[data-fix-action='stash']").click()
        pg.wait_for_timeout(300)
        pg.locator(".merge-diag-action-btn[data-fix-action='commit']").click()
        assert pg.locator("#view-commit").is_visible()
        pg.unroute("**/api/call/AnalyzeIntegration")

        assert errors == [], f"Erreurs JS dans Merge / Rebase : {errors}"
    finally:
        _close_page(context, cdp)


def test_gui_pr_review_flow_and_error_branches(mock_page) -> None:
    """Couvre l'onglet Review PR : cartes PR, verdict, checks, onglets Markdown, publication et erreurs."""
    pg, errors = mock_page
    if True:
        # 1. Chargement nominal avec une PR ouverte
        pg.route(
            "**/api/call/ListReviewTargets",
            lambda route: route.fulfill(
                status=200,
                content_type="application/json",
                body=json.dumps({
                    "result": {
                        "success": True,
                        "gh_available": True,
                        "gh_warning": "",
                        "current_branch": "feat/pr-review-gui-154",
                        "recommended_base": "dev",
                        "local_branches": ["dev", "main", "feat/pr-review-gui-154"],
                        "remote_branches": ["origin/dev", "origin/main"],
                        "prs": [
                            {
                                "number": 154,
                                "title": "feat(gui): ajouter la review de PR",
                                "author": "MaxenceLAURENCE",
                                "base_ref": "dev",
                                "head_ref": "feat/pr-review-gui-154",
                                "url": "https://github.com/example/repo/pull/154",
                            }
                        ],
                    }
                }),
            ),
        )
        pg.route(
            "**/api/call/GeneratePRReview",
            lambda route: route.fulfill(
                status=200,
                content_type="application/json",
                body=json.dumps({
                    "result": {
                        "success": True,
                        "pr_number": 154,
                        "base_ref": "dev",
                        "head_ref": "feat/pr-review-gui-154",
                        "commit_count": 3,
                        "summary": "Review complète sans bloquant.",
                        "blocking_issues": ["Manque un test de bord"],
                        "verdict": "approve",
                        "markdown": "## Résumé\n\nTout est propre.",
                        "check_summary": {
                            "command": "pytest",
                            "exit_code": 0,
                            "passed": True,
                            "output": "20 passed",
                        },
                    }
                }),
            ),
        )
        pg.route(
            "**/api/call/PublishPRReview",
            lambda route: route.fulfill(
                status=200,
                content_type="application/json",
                body=json.dumps({"result": {"success": True, "message": "Review publiée !"}}),
            ),
        )

        pg.locator(".nav-item[data-tab='pr-review']").click()
        assert pg.locator("#view-pr-review").is_visible()
        pg.wait_for_selector("#pr-review-prs-list .pr-review-pr-card", timeout=5000)
        assert "#154" in pg.locator("#pr-review-prs-list").inner_text()

        # Activation des vérifications (affiche le champ de commande)
        pg.evaluate("""() => {
            const cb = document.getElementById('pr-review-run-checks');
            cb.checked = true;
            cb.dispatchEvent(new Event('change', { bubbles: true }));
        }""")
        assert pg.locator("#pr-review-check-cmd-group").is_visible()
        pg.locator("#pr-review-check-cmd").fill("pytest -q")

        # Clic sur la carte PR -> lance immédiatement la review
        pg.locator("#pr-review-prs-list .pr-review-pr-card").first.click()
        pg.wait_for_function(
            "() => document.getElementById('pr-review-result-card')?.style.display === 'block'",
            timeout=5000,
        )
        assert "PR #154" in pg.locator("#pr-review-result-target").inner_text()
        assert pg.locator("#pr-review-verdict-badge").inner_text().strip() == "APPROVE"
        assert "Manque un test de bord" in pg.locator("#pr-review-blocking").inner_text()
        assert "SUCCÈS" in pg.locator("#pr-review-check-summary").inner_text()

        # Bascule Markdown Brut -> édition -> retour Rendu Formaté
        pg.locator("#view-pr-review .subtab-btn[data-subtab='pr-review-raw']").click()
        assert pg.locator("#pr-review-subtab-raw").is_visible()
        pg.locator("#pr-review-markdown-input").fill("## Edité\n\nContenu modifié.")
        pg.locator("#view-pr-review .subtab-btn[data-subtab='pr-review-preview']").click()
        assert "Contenu modifié." in pg.locator("#pr-review-rendered-html").inner_text()

        # Copie et publication sur GitHub
        pg.locator("#btn-pr-review-copy").click()
        pg.locator("#btn-pr-review-publish").click()
        pg.wait_for_function(
            "() => document.getElementById('pr-review-status-banner')?.textContent?.includes('Review publiée')",
            timeout=5000,
        )

        # Publication avec contenu vide -> erreur
        pg.locator("#view-pr-review .subtab-btn[data-subtab='pr-review-raw']").click()
        pg.locator("#pr-review-markdown-input").fill("   ")
        pg.locator("#btn-pr-review-publish").click()
        assert "ne peut pas être vide" in pg.locator("#pr-review-status-text").inner_text()

        # Reset -> retour au formulaire
        pg.locator("#btn-pr-review-reset").click()
        assert pg.locator("#pr-review-target-step").is_visible()

        # Publication sans PR sélectionnée -> erreur
        pg.evaluate("() => document.getElementById('btn-pr-review-publish')?.click()")

        # 2. Branches request_changes et comment + erreur de génération
        pg.unroute("**/api/call/GeneratePRReview")
        pg.route(
            "**/api/call/GeneratePRReview",
            lambda route: route.fulfill(
                status=200,
                content_type="application/json",
                body=json.dumps({
                    "result": {
                        "success": True,
                        "pr_number": 0,
                        "base_ref": "dev",
                        "head_ref": "main",
                        "summary": "Modifications requises.",
                        "blocking_issues": [],
                        "verdict": "request_changes",
                        "markdown": "## Changes",
                        "check_summary": {
                            "command": "pytest",
                            "exit_code": 1,
                            "passed": False,
                            "output": "1 failed",
                        },
                    }
                }),
            ),
        )
        pg.locator("#btn-pr-review-generate").click()
        pg.wait_for_function(
            "() => document.getElementById('pr-review-result-card')?.style.display === 'block'",
            timeout=5000,
        )
        assert pg.locator("#pr-review-verdict-badge").inner_text().strip() == "REQUEST_CHANGES"
        assert "ÉCHEC" in pg.locator("#pr-review-check-summary").inner_text()
        assert not pg.locator("#btn-pr-review-publish").is_visible()
        pg.locator("#btn-pr-review-reset").click()

        # 3. Erreur si base/head manquants
        pg.locator("#pr-review-base-select").select_option("")
        pg.locator("#btn-pr-review-generate").click()
        assert "sélectionner une branche" in pg.locator("#pr-review-status-text").inner_text()

        # 4. ListReviewTargets : gh indisponible + aucune PR
        pg.unroute("**/api/call/ListReviewTargets")
        pg.route(
            "**/api/call/ListReviewTargets",
            lambda route: route.fulfill(
                status=200,
                content_type="application/json",
                body=json.dumps({
                    "result": {
                        "success": True,
                        "gh_available": False,
                        "gh_warning": "gh absent",
                        "local_branches": ["dev", "main"],
                        "remote_branches": [],
                        "prs": [],
                    }
                }),
            ),
        )
        pg.locator("#btn-pr-review-refresh").click()
        pg.wait_for_function(
            "() => document.getElementById('pr-review-gh-warning')?.style.display === 'flex'",
            timeout=5000,
        )
        assert "Aucune Pull Request ouverte" in pg.locator("#pr-review-prs-list").inner_text()

        # 5. ListReviewTargets : échec backend et exception réseau
        pg.unroute("**/api/call/ListReviewTargets")
        pg.route(
            "**/api/call/ListReviewTargets",
            lambda route: route.fulfill(
                status=200,
                content_type="application/json",
                body=json.dumps({"result": {"success": False, "error": "refus backend"}}),
            ),
        )
        pg.locator("#btn-pr-review-refresh").click()
        pg.wait_for_function(
            "() => document.getElementById('pr-review-status-text')?.textContent?.includes('refus backend')",
            timeout=5000,
        )

        pg.unroute("**/api/call/ListReviewTargets")
        pg.route("**/api/call/ListReviewTargets", lambda route: route.abort())
        pg.locator("#btn-pr-review-refresh").click()
        pg.wait_for_function(
            "() => document.getElementById('pr-review-status-text')?.textContent?.includes('Erreur lors du chargement')",
            timeout=5000,
        )

        pg.unroute("**/api/call/ListReviewTargets")
        pg.unroute("**/api/call/GeneratePRReview")
        pg.unroute("**/api/call/PublishPRReview")
        assert errors == [], f"Erreurs JS dans Review PR : {errors}"


def test_gui_pr_creation_and_sprint_report_flows(mock_page) -> None:
    """Couvre les onglets Pull Request et Compte rendu de sprint pour la couverture JS."""
    pg, errors = mock_page
    if True:
        # --- Onglet Pull Request (#view-pr) ---
        pg.route(
            "**/api/call/ListPRBranches",
            lambda route: route.fulfill(
                status=200,
                content_type="application/json",
                body=json.dumps({
                    "result": {
                        "success": True,
                        "current_branch": "feat/demo",
                        "is_pushed": True,
                        "default_base": "dev",
                        "base_branches": ["dev", "main"],
                        "gh_available": True,
                        "gh_authenticated": True,
                    }
                }),
            ),
        )
        pg.route(
            "**/api/call/GeneratePR",
            lambda route: route.fulfill(
                status=200,
                content_type="application/json",
                body=json.dumps({
                    "result": {
                        "success": True,
                        "title": "feat: demo pr",
                        "body": "## Contexte\n\nDemo.",
                        "base_branch": "dev",
                        "head_branch": "feat/demo",
                        "commit_count": 2,
                    }
                }),
            ),
        )
        pg.route(
            "**/api/call/CreatePR",
            lambda route: route.fulfill(
                status=200,
                content_type="application/json",
                body=json.dumps({
                    "result": {
                        "success": True,
                        "url": "https://github.com/example/repo/pull/42",
                        "draft": False,
                        "message": "PR créée !",
                    }
                }),
            ),
        )
        pg.locator(".nav-item[data-tab='pr']").click()
        pg.wait_for_selector("#pr-branches-list .merge-branch-item", timeout=5000)
        pg.locator("#pr-branches-list .merge-branch-item").first.click()
        pg.wait_for_function(
            "() => document.getElementById('pr-review-card')?.style.display === 'block'",
            timeout=5000,
        )
        pg.locator("#pr-feedback").fill("Plus concis")
        pg.locator("#btn-pr-generate").click()
        pg.wait_for_timeout(150)
        pg.locator("#btn-pr-create").click()
        pg.wait_for_function(
            "() => document.getElementById('pr-status-banner')?.style.display !== 'none'",
            timeout=5000,
        )
        pg.locator("#btn-pr-reset").click()
        pg.unroute("**/api/call/ListPRBranches")
        pg.unroute("**/api/call/GeneratePR")
        pg.unroute("**/api/call/CreatePR")

        # --- Onglet Compte rendu de sprint (#view-sprint-report) ---
        pg.route(
            "**/api/call/GetSprintReport",
            lambda route: route.fulfill(
                status=200,
                content_type="application/json",
                body=json.dumps({
                    "result": {
                        "success": True,
                        "sprint_number": 3,
                        "since": "2026-12-01",
                        "until": "2026-12-08",
                        "commit_count": 4,
                        "markdown": "# Sprint 3\n\n- Tâche réalisée",
                    }
                }),
            ),
        )
        pg.route(
            "**/api/call/SaveSprintReportMarkdown",
            lambda route: route.fulfill(
                status=200,
                content_type="application/json",
                body=json.dumps({"result": None}),
            ),
        )
        pg.locator(".nav-item[data-tab='sprint-report']").click()
        assert pg.locator("#view-sprint-report").is_visible()
        pg.locator("#sr-number-input").fill("3")
        pg.locator("#sr-generate-btn").click()
        pg.wait_for_function(
            "() => document.getElementById('sr-raw-markdown')?.value?.includes('Sprint 3')",
            timeout=5000,
        )
        pg.locator("#view-sprint-report .subtab-btn[data-subtab='sr-raw']").click()
        assert pg.locator("#sr-subtab-raw").is_visible()
        pg.locator("#view-sprint-report .subtab-btn[data-subtab='sr-preview']").click()
        pg.evaluate("() => { Object.defineProperty(navigator, 'clipboard', { value: { writeText: async () => {} }, configurable: true }); }")
        pg.locator("#sr-copy-btn").click()
        pg.locator("#sr-save-file-btn").click()
        pg.unroute("**/api/call/GetSprintReport")
        pg.unroute("**/api/call/SaveSprintReportMarkdown")

        assert errors == [], f"Erreurs JS dans PR / Sprint Report : {errors}"

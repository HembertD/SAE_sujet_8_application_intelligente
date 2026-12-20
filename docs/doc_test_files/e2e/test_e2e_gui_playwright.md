# Tests E2E Playwright de l'interface graphique (`test/e2e/test_e2e_gui_playwright.py`)

Fichier source associé : `test/e2e/test_e2e_gui_playwright.py`

## Description

Suite de 19 tests end-to-end Playwright (`@pytest.mark.e2e`) compilant le binaire Go `gitelligence-gui` (avec instrumentation `GOCOVERDIR` lorsque actif), démarrant le serveur HTTP `--serve 127.0.0.1:0` et pilotant Chromium headless contre de **vrais dépôts Git générés via `test/e2e/repo_factory.py`** (et en mode mock pour Docker/RPC).

## Prérequis

La dépendance Python Playwright est déclarée dans `requirements-dev.txt`. Après avoir installé ces dépendances, téléchargez Chromium pour l'environnement courant :

```bash
.venv/bin/python -m playwright install chromium
```

Le navigateur Chromium n'est pas inclus dans le paquet Python et doit être installé séparément.

Le helper de changement de dépôt vérifie le succès de la réponse HTTP avant d'attendre jusqu'à 30 secondes la mise à jour du nom du dépôt dans l'interface, afin de tolérer le ralentissement des tests instrumentés par la couverture.

## Scénarios couverts

1. `test_gui_cli_refuses_mock_without_dev` (`--mockInterface`, `--mockIA`) : garde-fou `--dev`.
2. `test_gui_dashboard_navigation_shortcuts_theme_and_accents` : KPIs réels, thème sombre/clair + `localStorage`, 5 couleurs d'accentuation, raccourcis clavier `Ctrl+1` à `Ctrl+5`, logo unifié `/appicon.png`.
3. `test_gui_real_diff_secrets_auto_stage_feedback_forced_type_and_commit` (`create_text_repo`) : vue unifiée Diffs & Commits, masquage des secrets (`FAKE_GITHUB_TOKEN`, `FAKE_JWT_TOKEN`) et badge `🔒 Secrets masqués`, génération IA, feedback `[R]`, type imposé `[T]`, édition et création d'un vrai commit vérifié via `GitPython`.
4. `test_gui_real_mixed_repo_pdf_docx_image_zip` (`create_mixed_repo`) : dépôt mixte (Python, secrets, gros fichier, PDF, DOCX, PNG, archive `.zip` binaire) + commit réel.
5. `test_gui_real_empty_repo_error_and_non_git_dir` (`init_git_repo`) : bannière d'erreur `#commit-error-banner` sur dépôt propre et gestion d'un dossier non-Git.
6. `test_gui_real_release_notes_presets_filters_preview_and_save` (`create_release_notes_repo`) : vrais tags `v0.1.0`..`v0.3.0`, presets, recherche, Preview/Raw et écriture réelle de `release-notes/E2E_RELEASE_NOTES.md` sur disque.
7. `test_gui_real_conflict_vscode_preview_and_ai_resolution` (`create_conflict_repo('merge')`) : visionneuse VS Code, proposition IA et résolution réelle (`git diff --diff-filter=U` vide).
8. `test_gui_real_conflict_diff3_and_vscode_codelens_resolution` (`create_conflict_repo('diff3')`) : affichage section base `|||||||`, résolution manuelle via CodeLens *Accepter entrant (Theirs)* et vérification du fichier `calcul.py` sur disque.
9. `test_gui_real_conflict_binary_take_theirs` (`create_conflict_repo('binary')`) : désactivation IA sur binaire, aperçu binaire et résolution via *Garder Theirs* (vérification octets PNG).
10. `test_gui_real_conflict_abort_operation` (`create_conflict_repo('merge')`) : annulation réelle d'un merge (`MERGE_HEAD` supprimé).
11. `test_gui_real_config_dropdown_custom_model_python_and_env_persistence` : liste déroulante `#cfg-model`, saisie manuelle `__custom__`, diagnostic/sauvegarde Python et vérification complète de la persistance auto-save (`OLLAMA_MODEL`, `OLLAMA_TIMEOUT_S`, `ENABLE_NOTIFICATIONS` puis restauration de `gemma4:12b`) dans `.env` sur un `--app-dir` isolé.
12. `test_gui_real_llm_unreachable_shows_error_banners` (`MOCK_AI_SCENARIO=unreachable`) : bannières d'erreur UI en génération de commit et résolution de conflit.
13. `test_gui_mock_docker_logs_ping_chips_and_conflicts_flow` : contrôles Docker (start/logs/restart/clear/stop), Ping Ollama + chips cliquables synchronisés avec `#cfg-model`, conflits simulés.
14. `test_gui_sse_progress_and_http_rpc_all_methods_and_security` : progression temps réel (`GetGenerationProgress` + SSE), toutes les routes `/api/call/*` et codes d'erreur HTTP (400/404/405/500).
15. `test_gui_real_conflict_preview_blocks_path_traversal` : refus strict de toute traversée de chemin (`../../../etc/passwd`) sur `GetConflictFilePreview`.
16. `test_gui_standalone_fallback_api_and_toolbar_actions` : mode autonome (`setupFallbackApi`), boutons de copie presse-papier, push, Docker ping et polling auto-refresh.
17. `test_gui_ui_error_branches_docker_states_and_codelens_ours_both` : branches d'erreur Python/Docker/Ollama/Commit, états Docker `is_pulling` / `is_ready`, et résolution CodeLens *Accepter actuel (Ours)* + *Accepter les deux*.
18. `test_gui_exhaustive_http_errors_empty_states_and_polling` : couverture exhaustive des blocs `catch (err)` HTTP 500 et réponses `success: false` sur tous les onglets (Dashboard, Diffs & Commits, Release Notes, Conflits, Configuration/Python/Docker), démarrage en thème clair, callback `window.runtime.EventsOn`, états vides/filtres et ticks de polling Docker (`startDockerPolling` / `startActiveDockerWatch`).

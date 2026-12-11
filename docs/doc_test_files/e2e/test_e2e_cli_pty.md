# Tests E2E CLI PTY (`test_e2e_cli_pty.py`)

Fichier source associé : `test/e2e/test_e2e_cli_pty.py`

## Description

Compile le vrai binaire CLI Go (`git-generator` depuis `src/cli`) et le pilote dans un pseudo-terminal interactif (PTY) via `pexpect`, en appuyant sur les touches réelles des menus avec `MOCK_AI=true` et un `--app-dir` isolé.

Le module est marqué `e2e` et entièrement sauté lorsque `pexpect.spawn` est indisponible (Windows, pas de PTY POSIX) : ces tests s'exécutent en CI Linux. Les sorties de sous-processus sont décodées explicitement en UTF-8.

## Ce qui est testé

1. **`test_cli_refuses_mock_flags_without_dev`** : vérifie que `--mockIA` sans `--dev` échoue avec code `1`.
2. **`test_cli_pty_commit_full_interactions_unstaged_to_apply`** : parcourt `[1]` avec indexation auto (`o`), feedback (`R`), type forcé (`T`), édition manuelle (`M`), validation (`V`) et refus de push (`n`).
3. **`test_cli_pty_commit_mixed_pdf_docx_image_large_zip_and_cancel`** : vérifie l'analyse complète d'un dépôt mixte (PDF, DOCX, PNG, gros texte, ZIP, secret) puis annulation (`A`).
4. **`test_cli_pty_release_notes_select_commit_and_save_file`** : pilote `[2]` avec navigation clavier dans `SelectCommit` en mode raw `stty` et sauvegarde (`S`) dans `release-notes/*.md`.
5. **`test_cli_pty_config_ping_python_check_and_save_env`** : pilote `[4]` (`T` ping Ollama, `P` vérif Python, `M` modification et sauvegarde `.env` dans `--app-dir`).
6. **`test_cli_pty_config_choose_model_from_server_list`** : pilote `[4]` → `[L]` avec le vrai backend Python (transport `/api/tags` simulé par `MOCK_AI`). Vérifie la liste des modèles du serveur avec le modèle `(actuel)`, le refus d'un numéro hors liste, la saisie d'un nom sans `:latest` (`mistral` → `mistral:latest`), l'écriture de `OLLAMA_MODEL` dans le `.env` isolé avec les autres réglages conservés, et la trace : un `GET /api/tags`, aucun appel `/api/chat` (issue #111).
7. **`test_cli_pty_error_unreachable_and_retry_malformed_once`** : vérifie le comportement du TUI face à `MOCK_AI_SCENARIO=unreachable` et le retry transparent sur `malformed_once`.
8. **`test_cli_pty_chained_pdf_image_large_into_release_notes`** : enchaîne deux commits réels via le TUI (PDF puis image + gros texte) suivis de la génération et sauvegarde des release notes.
9. **`test_cli_refuses_mock_interface_and_bad_python_bin`** : valide le refus `--mockInterface` sans `--dev` et l'arrêt contrôlé sur un `--python-bin` introuvable.
10. **`test_cli_pty_select_commit_arrows_scroll_and_cancel`** : teste toutes les touches de navigation (`j`/`k`, flèches, `PageUp`/`PageDown`, `Home`/`End`, `g`/`G`, `q`) sur plus de 10 commits.
11. **`test_cli_pty_commit_with_real_push_and_mock_interface`** : exécute un vrai `git push` vers un dépôt bare local ainsi qu'une session `--dev --mockInterface`.
12. **`test_cli_pty_main_flags_signal_and_selector_step2_cancel`** : couvre `--mockIA`, `--docker-llm`, les sondes Python en échec au démarrage (`missing_deps` / `app_load_error`), l'annulation à l'étape 2 du sélecteur (`Échap`) et l'arrêt propre sur `SIGTERM`.
13. **`test_cli_pty_conflict_ai_resolution_then_merge_commit`** : sur un vrai merge en conflit (`create_conflict_repo`), pilote `[3]` → fichier `1` (menu « Fichiers et actions ») → proposition IA `[I]` (progression puis carte « Métriques IA » ; le fichier garde ses marqueurs tant qu'elle n'est pas validée) → `[V]` + `o` → `[F]` avec le message préparé par Git. Vérifie un vrai commit de merge à 2 parents (le premier est l'ancien `HEAD`), le message `Merge branch 'feature/incoming'`, la suppression de `MERGE_HEAD`, l'absence de marqueurs et un seul appel `/api/chat`.
14. **`test_cli_pty_conflict_blocks_commit_then_take_side_and_abort`** : `[1]` est bloqué pendant le conflit (carte « Conflits Non Résolus », pas de `git add -A`). `[3]` → `[T]` garde la version entrante, refusée une première fois (`n` : rien n'est modifié) puis acceptée (`o`), et `[X]` annule le merge, sélectionné au clavier (`Fin` puis `↑` puis `Entrée`) pour couvrir le sélecteur fléché dans un vrai pseudo-terminal. Vérifie que `HEAD` est inchangé, que `MERGE_HEAD` est supprimé et que le fichier est revenu à la version de la branche courante.
15. **`test_cli_pty_action_menu_arrows_shortcuts_and_invalid_key`** : navigue du menu principal à Configuration avec trois flèches Bas, revient avec `Fin` + Entrée, vérifie les raccourcis historiques et qu'une touche inconnue suivie d'Entrée ne valide pas l'action courante.

## Exécution

```bash
pytest -m e2e test/e2e/test_e2e_cli_pty.py -v
```

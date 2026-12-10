# Tests unitaires du point d'entrée Core

Fichier source associé : test/test_core.py

## Description

Ce fichier de test valide le comportement du module `git_commit_release_notes_generator.service.core`, garantissant la conformité avec le contrat d'échange JSON du front-end Go.

## Cas de tests couverts

1. **`test_action_status_on_valid_repo`** : vérifie la conformité de l'objet d'état sur un vrai dépôt Git (branche, compteurs staged / unstaged).
2. **`test_action_status_on_non_git_repo`** : vérifie la gestion propre des erreurs sur un dossier hors-Git (`is_git_repo = False`).
3. **`test_action_diff_structure`** : vérifie la structure de chaque fichier de diff (`path`, `status`, `binary`, `patch`, `has_secrets_masked`).
4. **`test_action_generate_commit_no_staged_files`** : vérifie le retour d'erreur lorsqu'aucun fichier n'est indexé.
5. **`test_action_generate_commit_success`** : simule une inférence LLM réussie avec serveur joignable et intégration du `feedback` utilisateur.
6. **`test_action_generate_commit_ollama_unreachable`** : vérifie l'échec immédiat et explicite si Ollama est injoignable (`check_ollama_reachable = False`), sans tenter l'appel de génération.
7. **`test_action_generate_commit_network_error_fails_fast`** : vérifie le comportement de bout en bout lorsqu'une erreur réseau urllib survient lors du ping.
8. **`test_action_apply_commit_validation`** : rejette les messages de commit vides.
9. **`test_action_apply_commit_success`** : simule l'application d'un commit Git et vérifie la présence du SHA.
10. **`test_action_push_no_remote`** : gère l'absence de remote Git configuré sans plantage.
11. **`test_action_release_notes_success`** : simule une génération LLM réussie (`generate_release_notes` patché) et vérifie le Markdown renvoyé.
12. **`test_action_release_notes_fails_honestly_when_llm_call_errors`** : vérifie qu'un échec de l'appel LLM (ping OK mais erreur réseau lors du chat) remonte comme `success=False` avec un message d'erreur explicite, **jamais** comme un succès silencieusement rempli par un formateur Regex local présenté comme une sortie du modèle (anomalie corrigée, cf. `bug_relase_note.md`).
13. **`test_action_release_notes_ollama_unreachable`** : vérifie que la génération des release notes échoue immédiatement si le serveur Ollama est injoignable au ping (`check_ollama_reachable = False`), à l'identique des commits.
14. **`test_action_release_notes_empty`** : vérifie la réponse lors d'un historique vide entre deux bornes identiques.
15. **`test_unknown_action_exits_zero_with_error_json`** : vérifie que le process sort avec le code 0 et renvoie une erreur JSON propre sur action inconnue.
16. **`test_action_save_config`** : vérifie la prise en compte de la notification de configuration.
17. **`test_action_ping_ollama_reachable`** : simule une réponse positive d'Ollama avec latence et modèles installés.
18. **`test_action_ping_ollama_unreachable`** : vérifie le retour propre en cas de défaillance réseau (`reachable = False`).
19. **`test_action_check_env`** : vérifie la conformité de l'action de diagnostic d'intégrité de l'environnement (`version`, `executable`, statut `"ready"`).
20. **`test_action_generate_commit_includes_image_description`** : vérifie qu'une image indexée (présente dans `get_staged_diff()` comme binaire, et dans `get_staged_image_changes()`) est décrite via `describe_image_change`, et que son entrée binaire est **remplacée** (pas dupliquée) par un `DiffFile` texte (`is_binary=False`, patch préfixé `[Analyse visuelle]`).
21. **`test_action_generate_commit_keeps_image_as_binary_on_description_failure`** : vérifie qu'une image dont la description échoue reste transmise au LLM comme entrée binaire (nom + statut), sans faire échouer la génération du commit.
22. **`test_action_generate_commit_accepts_opaque_binary_only`** : vérifie qu'un `.zip` seul (ni texte, ni image) produit quand même une proposition de commit, au lieu de l'erreur « aucune modification exploitable » qui bloquait l'utilisateur (review n°2 de Maxence).
23. **`test_action_generate_commit_includes_metrics`** : vérifie la présence du dictionnaire `metrics` (`duration_ms`, `prompt_tokens`, `completion_tokens`, `total_tokens`, `model`) dans la réponse de `action_generate_commit`.
24. **`test_core_stream_cli_emits_ndjson_progress_and_result`** : exécute `core.py --action generate-commit --stream` en sous-processus avec `MOCK_AI=true` et vérifie la séquence NDJSON (`progress` temps réel suivis du `result` final avec métriques).
25. **`test_stdout_is_utf8_even_when_piped`** : lance le vrai sous-processus avec une action accentuée et vérifie que `stdout` se décode en UTF-8. Sous Windows, un pipe est en cp1252 par défaut, et le client Go affichait `�` à la place des accents.

### Résolution des conflits de merge

Ces tests tournent sur de vrais dépôts Git temporaires, placés en plein merge avec un vrai conflit dans `calc.py`. Seuls le ping Ollama et `suggest_conflict_resolution` sont patchés.

26. **`test_action_list_conflicts_reports_conflicted_file`** : opération `merge` en cours, `calc.py` listé (`both_modified`, résolution supportée, 1 section).
27. **`test_action_list_conflicts_without_merge_is_empty`** : dépôt sans merge, liste vide et `success=True`.
28. **`test_action_resolve_conflict_proposes_without_writing`** : renvoie ours/theirs, la proposition et l'explication, plus le fichier complet reconstruit. Le fichier sur disque est **inchangé** (aucune écriture sans validation).
29. **`test_action_resolve_conflict_rejects_file_not_in_conflict`** : erreur explicite pour un fichier qui n'est pas en conflit.
30. **`test_action_resolve_conflict_requires_file`** : erreur explicite si `--file` est absent.
31. **`test_action_resolve_conflict_reports_llm_failure`** : une `ConflictResolutionError` remonte en JSON d'erreur, pas en crash.
32. **`test_action_resolve_conflict_ollama_unreachable`** : échec immédiat sans appel au résolveur.
33. **`test_action_resolve_conflict_streams_progress_and_returns_metrics`** : avec un `stream_callback`, une phase de progression « Section 1/1 de calc.py » est émise et la réponse contient `metrics` (durée, tokens), comme pour un commit.
34. **`test_action_resolve_conflict_failure_still_returns_metrics`** : un échec de génération renvoie quand même `metrics`, pour afficher les tokens consommés.
35. **`test_action_apply_conflict_writes_validated_content`** : le contenu validé est écrit à l'octet près et le conflit disparaît de `list-conflicts`.
36. **`test_action_apply_conflict_requires_parameters`** : erreurs explicites si `--file` ou `--resolved-content-file` manquent, ou si le fichier de contenu est introuvable.

### Fin de merge (vrai commit de merge, choix d'un côté, annulation, garde-fous)

Ces tests tournent sur de vrais dépôts Git en plein merge, sans aucun mock.

37. **`test_apply_commit_after_resolution_creates_real_merge_commit`** : après résolution, `apply-commit` crée un commit à **2 parents**, `MERGE_HEAD` disparaît et le dépôt est propre. Avant, le commit n'avait qu'un parent et `MERGE_HEAD` restait en place.
38. **`test_apply_commit_merge_keeping_our_version_unchanged`** : une résolution identique à `HEAD` (on garde sa version) termine quand même le merge. Avant, la commande était refusée avec « Aucune modification indexée ».
39. **`test_apply_commit_refused_while_conflicts_remain`** : le commit est refusé tant qu'il reste un conflit, avec la liste des fichiers.
40. **`test_stage_all_refused_during_conflict`** : `stage-all` est refusé pendant un conflit, et aucun marqueur n'est indexé. Avant, `git add -A` indexait les marqueurs, et Git considérait le conflit résolu.
41. **`test_status_reports_merge_in_progress`** / **`test_status_without_operation`** : `status` renvoie `operation`, `conflict_count` et `merge_message`, et `staged_count` exclut les fichiers en conflit. `list-conflicts` renvoie aussi `merge_message`.
42. **`test_take_side_keeps_chosen_version_then_merge_commits`** (`ours` et `theirs`) : le fichier prend exactement la version choisie, puis le merge se termine.
43. **`test_take_side_resolves_binary_conflict`** : un conflit binaire (`resolution_supported=False`) se résout en gardant une version.
44. **`test_take_side_on_deleted_side_removes_file`** : si le côté choisi a supprimé le fichier, celui-ci est supprimé, puis le merge se termine.
45. **`test_take_side_validates_parameters`** : erreurs explicites pour un fichier absent, un côté inconnu ou un fichier hors conflit.
46. **`test_abort_operation_restores_previous_state`** : `HEAD` est inchangé, plus de `MERGE_HEAD`, le dépôt est propre. Une deuxième annulation donne une erreur claire.
47. **`test_apply_commit_refused_during_rebase`** : pendant un rebase, le commit est refusé avec un renvoi à `git rebase --continue`.

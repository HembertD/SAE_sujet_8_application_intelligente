# Core du service (Point d'entrée du pont Go ↔ Python)

Fichier source associé : src/git_commit_release_notes_generator/service/core.py

## Description

Ce module constitue le point d'entrée exécutable sous forme de sous-processus par le pont Go (`src/bridge/python_client.go`). Il orchestre les fonctionnalités du back-end Python :
- interaction et extraction des statuts et diffs Git via `GitWrapper` ;
- filtrage des fichiers et masquage des secrets ;
- interrogation du LLM via `generate_commit_message`, enrichie par la description des images modifiées via `describe_image_change` (module de vision) ;
- synthèse des release notes au format Markdown via `generate_release_notes` ;
- résolution assistée des conflits de merge : détection via `GitWrapper.get_conflict_files()`, proposition via `suggest_conflict_resolution`, écriture uniquement après validation humaine ;
- review assistée de branche ou de Pull Request : collecte des commits et du diff, vérifications locales optionnelles et génération d'un rapport structuré ;
- diagnostic et joignabilité du serveur Ollama, incluant la validation que le modèle configuré y est bien installé.

## Contrat d'interface (Règle d'or Go / Python)

1. **Sortie JSON stricte sur `stdout`** : seul un objet JSON unique est imprimé sur la sortie standard, toujours encodé en UTF-8 (`sys.stdout.reconfigure(encoding="utf-8")`). Sans ça, sous Windows, un stdout redirigé vers un pipe est en cp1252 et le client Go affichait `�` à la place des accents.
2. **Logs et diagnostics sur `stderr`** : toutes les traces, messages d'information et erreurs passent exclusivement par le module `logging` sur `sys.stderr`.
3. **Résilience sans crash** : toutes les exceptions sont interceptées pour renvoyer un JSON d'erreur propre `{"success": false, "error": "..."}`.

## Les 24 actions gérées (`--action <NOM>`)

| `--action` | Arguments | Format de sortie JSON | Rôle et source des données |
|---|---|---|---|
| `status` | `--repo` | `{"is_git_repo", "repo_path", "branch", "staged_count", "unstaged_count", "operation", "conflict_count", "merge_message"}` | Détermine l'état du dépôt Git via `GitWrapper`. `operation` (`none`, `merge`, `rebase`, `cherry-pick`, `revert`) et `conflict_count` permettent à l'interface d'orienter vers la résolution des conflits plutôt que vers un commit classique. `staged_count` exclut les fichiers en conflit, qui ne sont pas prêts à être commités. `merge_message` est le message préparé par Git (ex : `Merge branch 'feature'`) |
| `diff` | `--repo` | `{"success", "files": [...], "staged_count"}` | Analyse et assainit les fichiers indexés (`GitWrapper._parse_diff`) |
| `stage-all` | `--repo` | `{"success", "message"}` | Indexe l'ensemble des fichiers modifiés (`git add -A`). **Refusé tant qu'il reste des conflits** : `git add -A` indexerait les fichiers avec leurs marqueurs `<<<<<<<`, et Git les considérerait comme résolus |
| `generate-commit` | `--repo`, `--feedback`, `--stream` (optionnel) | `{"success", "type", "scope", "subject", "body", "raw_formatted", "metrics"}` | Inférence du commit Conventional Commits avec support du feedback, vision et suivi tokens/durée (NDJSON temps réel si `--stream`) |
| `apply-commit` | `--repo`, `--message` | `{"success", "sha", "message"}` | Applique le commit sur la branche courante via `GitWrapper.commit()`. Pendant un merge, cherry-pick ou revert, il termine l'opération par un vrai commit (2 parents pour un merge, `MERGE_HEAD` nettoyé), y compris sans changement par rapport à `HEAD`. Il est refusé s'il reste des conflits, et pendant un rebase (qui se termine par `git rebase --continue`) |
| `push` | `--repo` | `{"success", "message"}` | Pousse vers le dépôt distant configuré via `git push` |
| `commits` | `--repo`, `--limit` | `{"success", "commits": [{"sha", "message", "author", "date", "tag"}]}` | Extrait l'historique complet ou récent des commits pour le sélecteur TUI |
| `release-notes` | `--repo`, `--from`, `--to`, `--stream` (optionnel) | `{"success", "from_tag", "to_tag", "markdown", "commit_count", "metrics"}` | Synthèse Markdown des commits entre deux révisions via le LLM avec métriques tokens/durée ; échec explicite (`success=False`) si l'appel échoue, aucun repli silencieux |
| `sprint-report` | `--repo`, `--sprint-number`, `--since`, `--until`, `--limit`, `--stream` (optionnel) | `{"success", "sprint_number", "since", "until", "markdown", "commit_count", "metrics"}` | Génère un compte-rendu de sprint structuré (objectifs, user stories, livrables/DoR&DoD, métriques) sur une plage de dates. `since`/`until` acceptent formats relatifs (`7 days ago`) ou ISO (`YYYY-MM-DD`). `sprint_number=0` (défaut) = auto. |
| `list-conflicts` | `--repo` | `{"success", "operation", "in_progress", "merge_message", "conflicts": [{"path", "conflict_type", "resolution_supported", "is_binary", "reason", "section_count"}]}` | Liste les fichiers en conflit (merge, rebase, cherry-pick, revert) via `GitWrapper.get_conflict_files()` |
| `resolve-conflict` | `--repo`, `--file` | `{"success", "file_path", "sections": [{"section_index", "start_line", "end_line", "base", "ours", "theirs", "resolved_code", "explanation"}], "resolved_full_content", "metrics"}` | Propose une résolution LLM par section (`suggest_conflict_resolution`) et le fichier complet reconstruit (`GitWrapper.build_resolved_file_content()`). Les appels sont suivis par `track_generation` : avec `--stream`, une phase de progression par section (« Section i/n de fichier ») est émise, et `metrics` (durée, tokens) est renvoyé en cas de succès comme d'échec. **N'écrit jamais sur disque.** Refuse un fichier binaire, non supporté ou trop volumineux (> 200 000 caractères par contenu, pour ne jamais résoudre une section tronquée) |
| `apply-conflict` | `--repo`, `--file`, `--resolved-content-file` | `{"success", "message"}` | Écrit le contenu **validé par l'utilisateur** et le marque résolu (`git add`) via `GitWrapper.apply_conflict_resolution()`. Le contenu est lu depuis un fichier, car un fichier source entier dépasserait la limite de longueur d'une ligne de commande Windows (~32 000 caractères) |
| `take-side` | `--repo`, `--file`, `--side ours\|theirs` | `{"success", "message", "result": "kept"\|"deleted"}` | Résout un conflit en gardant **entièrement** une version, celle de la branche courante (`ours`) ou la version entrante (`theirs`), via `GitWrapper.resolve_with_side()`. C'est la seule résolution possible pour un conflit binaire ou de suppression. Si la version choisie est une suppression, le fichier est supprimé. Refusé pendant un rebase, où Git inverse `ours` et `theirs`. À n'appeler qu'après confirmation |
| `abort-operation` | `--repo` | `{"success", "message", "operation"}` | Annule le merge, rebase, cherry-pick ou revert en cours (`git <op> --abort`) via `GitWrapper.abort_operation()`, et revient à l'état d'avant l'opération. À n'appeler qu'après confirmation |
| `branches` | `--repo` | `{"success", "current", "local", "remote"}` | Branche courante, branches locales et distantes (sans `origin/HEAD`) via `GitWrapper.list_branches()` (#135) |
| `analyze-integration` | `--repo`, `--target` | `{"success", "current_branch", "target", "ahead", "behind", "can_fast_forward", "current_published", "uses_merge_commits", "blockers", "recommended", "reason"}` | Analyse l'intégration de `target` dans la branche courante **sans rien modifier** : écarts de commits, pré-vérifications bloquantes et stratégie recommandée (`merge`, `rebase` ou `none`) avec sa raison, via `GitWrapper.analyze_integration()` |
| `integrate` | `--repo`, `--target`, `--strategy merge\|rebase` | `{"success", "strategy", "status": "up_to_date"\|"done"\|"conflicts", "sha", "fast_forward", "conflict_count", "message"}` | Lance `git merge --no-edit` ou `git rebase` après avoir refait les pré-vérifications. En cas de conflit, l'opération reste en cours pour l'écran de résolution des conflits. À n'appeler qu'après confirmation |
| `continue-rebase` | `--repo` | identique à `integrate` | Poursuit le rebase en cours (`git rebase --continue`) une fois les conflits de l'étape résolus ; renvoie `conflicts` si l'étape suivante est à son tour en conflit. Refusé s'il reste des conflits ou hors rebase |
| `list-review-targets` | `--repo` | `{"success", "gh_available", "gh_warning", "prs", "local_branches", "remote_branches", "current_branch", "recommended_base"}` | Liste les PR ouvertes avec `gh` si disponible ainsi que les branches locales/distantes ; recommande `dev`, puis `main` ou `master` comme base |
| `review-pr` | `--repo`, `--base`, `--head`, `--pr-number`, `--run-checks`, `--check-cmd`, `--[no-]use-worktree`, `--stream` | `{"success", "base_ref", "head_ref", "pr_number", "pr_title", "commit_count", "summary", "positives", "blocking_issues", "suggestions", "verdict", "markdown", "metrics", "check_summary?"}` | Analyse une comparaison de branches ou une PR GitHub, masque les secrets du diff, puis génère une review structurée par le LLM. Les vérifications sont optionnelles et s'exécutent par défaut dans une worktree temporaire détachée, nettoyée après usage |
| `publish-pr-review` | `--repo`, `--pr-number`, `--verdict`, `--body-file` ou `--message` | `{"success", "message"}` | Publie explicitement le corps fourni sur GitHub via `gh pr review`. Cette action n'est jamais déclenchée automatiquement par `review-pr` |
| `save-config` | `--base-url`, `--model`, `--timeout`, `--language` | `{"success", "message"}` | Notification de sauvegarde de configuration |
| `ping-ollama` | — | `{"success", "reachable", "latency_ms", "installed_models"}` | Vérification HTTP de joignabilité et des modèles disponibles sur Ollama |
| `check-env` | — | `{"success", "version", "executable", "status"}` | Vérification de l'intégrité de l'environnement Python et du module applicatif |

## Fonctions clés

- `action_status(repo_path)` : vérifie la validité du dépôt, gère les branches orphelines (detached HEAD) et dénombre les modifications.
- `action_sprint_report(repo_path, sprint_number, since, until, limit, stream_callback)` : génère un compte-rendu de sprint structuré sur une plage de dates. Récupère les commits via `GitWrapper.get_commits_since()`, vérifie la joignabilité Ollama, génère le Markdown via `ollama_client.sprint_report.generate_sprint_report()`, avec support du streaming de progression (NDJSON) via `stream_callback`.
- `action_diff(repo_path)` : expose chaque fichier avec son patch, ses compteurs `added`/`removed`, le drapeau `binary` et la détection `has_secrets_masked`.
- `action_generate_commit(repo_path, feedback)` : extrait le diff staged textuel (`get_staged_diff`) et les images modifiées (`get_staged_image_changes`), teste la joignabilité d'Ollama via `check_ollama_reachable(validate_model=True)` pour échouer rapidement en cas de problème réseau **ou si le modèle configuré n'est pas installé sur le serveur**, décrit chaque image modifiée via `describe_image_change()` (une image dont la description échoue est simplement ignorée, pas bloquante pour le reste), puis transmet l'ensemble (diffs textuels + descriptions d'images, sous forme de `DiffFile` uniformes) au module LLM avec la consigne optionnelle utilisateur (ou renvoie le commit statique si `MOCK_AI=True`). Échoue si ni diff textuel ni image n'est exploitable.
- `action_release_notes(repo_path, from_tag, to_tag)` : extrait l'historique, teste la joignabilité d'Ollama via `check_ollama_reachable(validate_model=True)` (échoue immédiatement avec `success=False` si injoignable **ou si le modèle n'est pas installé**, à l'identique de `action_generate_commit`) et délègue la génération à `ollama_client.release_notes.generate_release_notes()` (moteur unifié avec `action_generate_commit` : même socle `call_chat_json`, mêmes règles de retry/validation, mode `MOCK_AI` géré en interne par cette fonction). Si cet appel échoue (timeout, réponse invalide après retry), l'action renvoie `success=False` avec un message d'erreur explicite — **aucun repli silencieux** vers un formateur Regex qui simulerait une sortie LLM (cf. `bug_relase_note.md`, anomalie corrigée : avant ce fix, un échec était masqué par un Markdown généré localement renvoyé avec `success=True`).
- `action_list_review_targets(repo_path)` : retourne les PR ouvertes accessibles avec `gh`, les branches locales et distantes, la branche courante et une base recommandée. L'absence de `gh` ou d'authentification produit un avertissement non bloquant ; les branches restent disponibles.
- `action_review_pr(repo_path, base_ref, head_ref, pr_number, run_checks, check_cmd, use_worktree, stream_callback)` : résout les références (et les métadonnées via `gh pr view` si un numéro de PR est fourni), extrait les commits et le diff `base...head` en masquant les secrets, puis demande une review structurée au LLM après vérification de sa joignabilité. Si `run_checks` est activé sans commande explicite, `make test-unit` est utilisé ; par défaut, la commande est exécutée dans une worktree détachée temporaire. `--no-use-worktree` exécute la commande dans le dépôt courant. La commande personnalisée est interprétée par un shell et doit donc provenir d'une source de confiance. La review renvoie `summary`, `positives`, `blocking_issues`, `suggestions`, `verdict` (`approve`, `request-changes` ou `comment`) et `markdown`, avec les métriques et le résultat des vérifications lorsqu'ils sont disponibles.
- `action_publish_pr_review(repo_path, pr_number, verdict, body_file, message)` : publie le rapport sur GitHub uniquement lorsque cette action est explicitement appelée. `body_file`, s'il est fourni, est prioritaire sur `message`. Les verdicts acceptés sont `approve`, `request-changes` et `comment`.
- `action_ping_ollama()` : teste la joignabilité, mesure la latence et liste les modèles installés en déléguant à la fonction unifiée `check_ollama_reachable(fetch_models=True)`.

## Détails déplacés du code source

- Exécution en sous-processus : `python -m git_commit_release_notes_generator.service.core --action <NOM> [args]`, appelé par `src/bridge/python_client.go`. Le processus sort toujours en code 0, même pour une action inconnue, car le client Go ignore entièrement `stdout` si le code de sortie est non nul.
- `action_status` : la branche courante gère le `detached HEAD` et le commit initial (repli sur les 7 premiers caractères du SHA, sinon `"HEAD"`). `staged_count` compte les lignes non vides de `git diff --cached --name-only`, `unstaged_count` additionne `git diff --name-only` et `untracked_files`.
- `action_diff` : chaque fichier expose `has_secrets_masked` (vrai si le `patch` contient `[REDACTED_SECRET]`).
- `action_generate_commit` / `action_release_notes` : `validate_model=True` fait échouer `check_ollama_reachable()` *avant* toute tentative de génération si `OLLAMA_MODEL` n'est pas dans la liste des modèles installés sur le serveur — au lieu de découvrir l'absence du modèle après coup via l'erreur HTTP 404 réactive de `call_chat_json()` (qui reste en place comme filet de sécurité si la liste n'a pas pu être récupérée).
- `action_generate_commit` : chaque image décrite avec succès devient un `DiffFile` texte (`is_binary=False`, `added=0`, `removed=0`, `patch="[Analyse visuelle] <description>"`) ajouté à la liste transmise à `generate_commit_message()`, au même titre qu'un fichier texte ou document modifié.
- `action_release_notes` : valeurs par défaut `from_tag="v0.1.0"`, `to_tag="HEAD"`. Vérification stricte de joignabilité avant toute génération (échec immédiat si injoignable), puis tentative d'inférence LLM via `generate_release_notes()` (module `ollama_client`, plus de second appel HTTP Ollama dupliqué localement). Toute exception levée par cet appel (timeout, retry épuisé, etc.) produit un retour `success=False` avec `markdown=""` et un message d'erreur explicite ; il n'existe plus de formateur de repli local (`_format_release_notes_fallback` a été supprimé) qui aurait masqué l'échec sous un `success=True` trompeur.
- `action_save_config` : simple notification, renvoie toujours un succès sans écrire de fichier.

## Commentaires de fonction (dupliqués du code source)

- `action_status()` : Calcule l'état courant du dépôt Git.
- `action_diff()` : Expose les fichiers stagés avec patchs assainis.
- `action_stage_all()` : Indexe toutes les modifications du dépôt.
- `action_generate_commit()` : Génère un message de commit depuis le diff stagé.
- `action_apply_commit()` : Applique le message de commit validé au dépôt.
- `action_push()` : Pousse les commits locaux vers le dépôt distant.
- `action_release_notes()` : Génère les release notes Markdown entre deux révisions.
- `action_save_config()` : Notifie la prise en compte de la configuration.
- `action_list_review_targets()` : Liste les PR ouvertes et les branches disponibles pour la review.
- `action_review_pr()` : Génère une review structurée d'une PR ou d'une comparaison de branches.
- `action_publish_pr_review()` : Publie explicitement une review sur GitHub.
- `action_ping_ollama()` : Diagnostique la joignabilité d'Ollama avec modèles installés.
- `main()` : Exécute l'action demandée et affiche le JSON résultat.

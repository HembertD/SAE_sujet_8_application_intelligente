# `src/git_commit_release_notes_generator/service/pr_review.py`

## Rôle
Service métier orchestrant la review assistée de branche ou de Pull Request par IA (issue #121).

## Fonctions principales
- `list_open_prs(repo_path)` : interroge `gh pr list --state open --json ...` avec dégradation gracieuse si `gh` est absent ou non authentifié.
- `list_branches(repo_path)` et `recommend_base_branch(...)` : liste les branches locales/distantes et recommande `dev` (ou `main`/`master`).
- `list_review_targets(repo_path)` : agrège PRs ouvertes, branches et base recommandée pour le CLI Go.
- `isolated_worktree(repo_path, ref)` : gestionnaire de contexte créant une worktree Git temporaire détachée (`git worktree add --detach`) avec suppression garantie (`git worktree remove --force`) dans `finally`, sans jamais modifier la branche courante.
- `run_verification_command(work_dir, command, timeout)` : exécute une commande de vérification (tests/lint) et capture le code retour ainsi qu'une sortie tronquée et assainie.
- `extract_review_context(repo_path, base_ref, head_ref)` : extrait la liste des commits et le diff `<base>...<head>` avec masquage des secrets.
- `review_pr(...)` : orchestre la résolution des métadonnées PR, l'exécution isolée optionnelle d'une commande de vérification fournie explicitement (commande vide = aucune vérification) et l'appel à `generate_pr_review()`.
- `publish_pr_review(repo_path, pr_number, verdict, body)` : publie la review sur GitHub via `gh pr review` (action explicite uniquement).

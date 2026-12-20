# `service/pr_service.py`

## Rôle

Encapsule la vérification de GitHub CLI (`gh`) et la création d'une Pull Request via `gh pr create`.

## Fonctions principales

- `check_gh_status(repo_path)` : vérifie l'installation et l'authentification de `gh`.
- `create_pull_request(...)` : contrôle que la branche courante est poussée sur `origin`, supporte `--draft`, `--reviewer` et `--label`, et renvoie une réponse JSON structurée (`success`, `url`, `draft`, `message`, `error`).

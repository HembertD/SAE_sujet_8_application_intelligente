# `src/cli/tui/pr_model.go`

Studio Bubble Tea de génération et création de Pull Request (issue #136), appuyé sur le contrat bridge de la PR #151 (`ListPRBranches`, `GeneratePRWithProgress`, `CreatePR`).

## États (`prMode`)

- `prLoading` : chargement des branches candidates et de l'état de `gh`.
- `prSelectBase` : choix de la branche cible (branche par défaut présélectionnée, ex. `dev`).
- `prPushPrompt` / `prPushing` : si la branche locale n'est pas poussée sur `origin`, propose et exécute `git push`.
- `prGenerating` : génération IA en streaming avec télémétrie temps réel et annulation via `Esc`.
- `prPreview` : prévisualisation du titre et du corps Markdown, avec actions :
  - `[V]` Créer la PR (après confirmation explicite)
  - `[D]` Créer en brouillon (*draft*, après confirmation explicite)
  - `[R]` Régénérer avec une consigne (*feedback*)
  - `[T]` Éditer le titre manuellement
  - `[A]` Annuler
- `prFeedbackModal`, `prTitleModal`, `prConfirmCreate`, `prCreating`, `prDone` (affiche l'URL de la PR créée).

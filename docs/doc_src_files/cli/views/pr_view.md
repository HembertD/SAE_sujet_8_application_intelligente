# `src/cli/views/pr_view.go`

Vue CLI classique (mode non-TTY / `GITELLIGENCE_CLASSIC_CLI=1`) pour générer et créer une Pull Request (issue #136).

## Fonctions principales

- `ShowCreatePRFlow` : orchestre la sélection de la branche cible, l'avertissement `gh`, la proposition de `git push` si la branche locale n'est pas poussée, la génération IA avec `ui.LiveProgress` annulable (`Ctrl+C`), la prévisualisation Markdown, l'édition du titre, la régénération avec *feedback*, et la création finale (standard ou *draft*) **uniquement après confirmation explicite**.
- `selectPRBaseBranch` : menu interactif listant les branches candidates (`DefaultBase` en tête).
- `generatePRProposal` / `generatePRAsync` : exécute `GeneratePRWithProgress` dans une goroutine annulable.

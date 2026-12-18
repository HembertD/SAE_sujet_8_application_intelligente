# `src/cli/tui/components/palette.go`

Palette de commandes flottante (`Ctrl+K` ou `/` depuis l'accueil) inspirée d'OpenCode CLI et d'Antigravity CLI.

## Fonctionnalités

- Alimentée par `core.FuzzyMatch[Command]` sur la catégorie, le titre et la description.
- Surlignage caractère par caractère des runes correspondantes dans les titres.
- Couvre la navigation entre studios, les diagnostics Ollama/Python, la gestion Docker, l'édition `.env`, les thèmes TrueColor et l'aide.

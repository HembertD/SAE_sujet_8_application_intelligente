# `test/cli/tui_app_test.go`

Tests unitaires de l'application TUI plein écran Bubble Tea (`src/cli/tui/`).

## Scénarios couverts

- **`TestBubbleTeaAppNavigationPaletteThemeAndHelpModal`** : accueil Workbench avec Review PR `[6]` et Configuration `[7]` (palette `antigravity`), palette de commandes `Ctrl+K`, exécution directe `cfg:env`, bascule entre studios, modale d'aide `?` et layout compact `80x24`.
- **`TestBubbleTeaConfigStudioBentoAndInteractions`** : studio Configuration (`#117`, raccourci `[7]`), ping Ollama `[T]` (joignable avec accès direct `[L]` et injoignable avec accès direct `[M]`), sélecteur de modèle flou avec validation directe, formulaire `.env` `[M]` (validation inline d'URL invalide, normalisation automatique, `Ctrl+U`, retour sans modale Docker superflue, confirmation Docker après activation de `Docker LLM`).
- **`TestBubbleTeaConfigEditServerURLSmallTerminal`** : édition de l'URL serveur Ollama et lisibilité de la barre d'actions sur petits terminaux (`72×22`, `90×24`).
- **`TestBubbleTeaResponsiveLayoutAllSizes`** : vérification de l'absence de débordement horizontal et vertical sur 6 résolutions (`72×22` à `160×45`) pour toutes les vues et modales.
- **`TestBubbleTeaCommitReleaseNotesAndConflictViews`** : enchaînements sur Release Notes `[2]`, Conflits `[3]` et Commit IA `[1]` (inspection diff initiale, changement de fichier, puis génération manuelle `[G]`).
- **`TestBubbleTeaRepoSwitcherModalAndPropagation`** : ouverture de la modale `Ctrl+O` (`--repo`), validation d'erreur sur chemin invalide et bascule à chaud vers un autre dépôt avec propagation du client.
- **`TestBubbleTeaConflictActionCursorNavigation`** : navigation clavier dans les actions de résolution de conflits.

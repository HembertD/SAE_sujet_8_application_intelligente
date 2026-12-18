# `src/cli/tui/app.go`

Modèle racine Bubble Tea (`AppModel`) de Gitelligence, conçu selon une ergonomie inspirée d'OpenCode CLI et d'Antigravity CLI avec la palette **Antigravity Cobalt**.

## Architecture

- **Mode plein écran** (`tea.WithAltScreen()`) avec support complet de la souris (`tea.WithMouseCellMotion()`).
- **Barre supérieure minimaliste (1 ligne)** : identité `◆ GITELLIGENCE`, version, branche Git (`⎇`), compteurs `+staged` / `~modif` / conflits, modèle actif avec latence Ollama en direct et raccourci `⌘K Palette`.
- **Accueil Workbench centré** : wordmark en dégradé TrueColor, barre d'invitation `Ctrl+K` / `/`, grille responsive des 4 espaces (`[1]` Commit IA, `[2]` Release Notes, `[3]` Conflits Git, `[4]` Configuration) et bande de télémétrie dépôt/IA.
- **Changement de dépôt à chaud (`Ctrl+O`)** : modale flottante équivalente à `--repo`, accessible partout (`Ctrl+O`, palette `Ctrl+K`, ou `[O] Dépôt` dans Configuration) et propageant le nouveau `BackendClient` à tous les studios via `SetClient`.
- **Navigation directe & Overlays flottants** : bascule directe `1`–`4` (et `Alt+1..4`) entre les studios, palette de commandes (`Ctrl+K` ou `/`) et aide clavier (`?`) via `components.CompositeOverlay`.
- **Génération IA en arrière-plan** : navigation libre entre onglets et accueil pendant qu'une génération IA tourne, avec spinner animé (`⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏`) sur l'onglet et la carte d'accueil concernés, routage des flux asynchrones et popup modale bloquante (`renderBusyPopupModal`) si l'utilisateur tente une action concurrente ou une modification du `.env`.
- **Entrées publiques** : `Run`, `RunWithAppRoot`, `RunWithOptions`, `NewApp`, `NewAppWithAppRoot`, `ResolveDirectoryPath`.

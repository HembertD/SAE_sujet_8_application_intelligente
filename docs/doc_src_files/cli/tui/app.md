# `src/cli/tui/app.go`

Modèle racine Bubble Tea (`AppModel`) de Gitelligence, conçu selon une ergonomie inspirée d'OpenCode CLI et d'Antigravity CLI avec la palette **Antigravity Cobalt**.

## Architecture

- **Mode plein écran** (`tea.WithAltScreen()`) avec support complet de la souris (`tea.WithMouseCellMotion()`).
- **Barre supérieure minimaliste (1 ligne)** : identité `◆ GITELLIGENCE`, version, branche Git (`⎇`), compteurs `+staged` / `~modif` / conflits, modèle actif avec latence Ollama en direct et raccourci `⌘K Palette`.
- **Accueil Workbench centré** : wordmark en dégradé TrueColor, barre d'invitation `Ctrl+K` / `/`, grille responsive 4×2 des studios Commit IA (`[1]`), Release Notes (`[2]`), Conflits (`[3]`), Merge/Rebase (`[4]`), Sprint (`[5]`), Créer une PR (`[6]`), Review PR (`[7]`) et Configuration (`[8]`, toujours dernier), plus télémétrie dépôt/IA.
- **Changement de dépôt à chaud (`Ctrl+O`)** : modale flottante équivalente à `--repo`, accessible partout (`Ctrl+O`, palette `Ctrl+K`, ou `[O] Dépôt` dans Configuration) et propageant le nouveau `BackendClient` à tous les studios via `SetClient`.
- **Navigation directe & Overlays flottants** : bascule directe `1`–`8` (et `Alt+1..8`) entre les studios, avec Créer une PR en `[6]`, Review PR en `[7]` et Configuration en `[8]`, palette de commandes (`Ctrl+K` ou `/`) et aide clavier (`?`) via `components.CompositeOverlay`.
- **Génération IA en arrière-plan** : navigation libre entre onglets et accueil pendant qu'une génération IA tourne, avec spinner animé (`⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏`) sur l'onglet et la carte d'accueil concernés, routage des flux asynchrones et popup modale bloquante (`renderBusyPopupModal`) si l'utilisateur tente une action concurrente ou une modification du `.env`.
- **Studio Créer une PR (`[6]`)** : sélection de la branche cible, invite de `git push` si la branche locale n'est pas poussée, génération IA annulable avec télémétrie, prévisualisation Markdown, édition du titre, régénération avec *feedback* et création (standard ou *draft*) après confirmation explicite.
- **Studio Review PR (`[7]`)** : sélection d'une PR ou de branches, vérifications isolées facultatives, progression annulable, aperçu/export Markdown et publication GitHub avec confirmation.
- **Entrées publiques** : `Run`, `RunWithAppRoot`, `RunWithOptions`, `NewApp`, `NewAppWithAppRoot`, `ResolveDirectoryPath`.

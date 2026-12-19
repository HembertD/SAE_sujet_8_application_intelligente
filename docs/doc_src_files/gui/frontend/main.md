# Logique frontend interactive (`src/gui/frontend/src/main.js`)

Fichier source associé : `src/gui/frontend/src/main.js`

## Description

Contrôleur JavaScript principal de l'interface graphique, compatible avec trois modes de connexion automatiquement détectés au démarrage (`initWailsConnection`) :

1. **Bindings natifs Wails v2** (`window.go.main.App` + événements `window.runtime.EventsOn('generation:progress', ...)`).
2. **Pont HTTP RPC & SSE** (`setupHttpBridgeApi` via `/api/health`, `/api/call/<Method>` et `EventSource('/api/events')` lorsque lancé avec `--serve`).
3. **Mode aperçu autonome** (`setupFallbackApi`) si aucun backend Go n'est présent (ex. `vite dev` seul).

## Modules fonctionnels

- Navigation par onglets (avec réinitialisation du scroll WebKitGTK et raccourcis `Ctrl+1` à `Ctrl+7`).
- Thème sombre/clair et 5 couleurs d'accentuation persistés dans `localStorage`.
- Progression LLM temps réel (`handleGenerationProgress` / `formatProgressLabel`) mettant à jour les compteurs de phase, modèle, tokens, débit (`tok/s`) et durée (incluant `'pr': 'pr-progress-meta'` et `'sprint-report': 'sr-progress-meta'`).
- Gestion des sous-onglets `.subtab-btn` scopée au conteneur `.rn-preview-tabs` courant pour basculer indépendamment *Rendu Formaté* / *Markdown Brut* dans Release Notes (`rn-preview` / `rn-raw`) et Compte rendu de sprint (`sr-preview` / `sr-raw`).
- Gestion complète des vues Dashboard, Diffs, Commits (feedback + type imposé + apply + push), Release Notes (presets, recherche, rendu Markdown, export), Merge / Rebase (`ListBranches`, `AnalyzeIntegration`, `Integrate`, `RunMergeQuickFix`, `AbortOperation`, détection d'opération en cours, avertissement de rebase sur branche publiée et diagnostic des 11 cas de blocage Git avec boutons d'actions rapides), Pull Request (`refreshPRBranches`, `generatePRProposal`, `submitCreatePR`, `resetPRForm` avec liste cliquable de branches cibles lançant la génération IA immédiate, progression `pr-progress-meta`, relecture/édition sans reviewers ni labels, mode Draft et mocks de fallback), Compte rendu de sprint (dates par défaut J-7 à aujourd'hui, appel `appApi.GetSprintReport`, annulation, rendu via `renderMarkdownBasic`, export `appApi.SaveSprintReportMarkdown`, mock de repli), Conflits (`ResolveConflict`, `ApplyConflictResolution`, `TakeSide`, `AbortOperation`) et Configuration (Ollama avec sélection de modèle par clic sur les chips, diagnostic/sauvegarde Python, cycle de vie et polling des logs Docker).
- Le Dashboard ignore les réponses de rafraîchissement devenues obsolètes après un changement de dépôt, afin qu'une requête démarrée auparavant ne réaffiche pas l'ancien dépôt.

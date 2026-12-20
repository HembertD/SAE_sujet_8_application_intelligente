# Logique frontend interactive (`src/gui/frontend/src/main.js`)

Fichier source associé : `src/gui/frontend/src/main.js`

## Description

Contrôleur JavaScript principal de l'interface graphique, compatible avec trois modes de connexion automatiquement détectés au démarrage (`initWailsConnection`) :

1. **Bindings natifs Wails v2** (`window.go.main.App` + événements `window.runtime.EventsOn('generation:progress', ...)`).
2. **Pont HTTP RPC & SSE** (`setupHttpBridgeApi` via `/api/health`, `/api/call/<Method>` et `EventSource('/api/events')` lorsque lancé avec `--serve`).
3. **Mode aperçu autonome** (`setupFallbackApi`) si aucun backend Go n'est présent (ex. `vite dev` seul).

## Modules fonctionnels

- Navigation par onglets (avec réinitialisation du scroll WebKitGTK et raccourcis `Ctrl+1` à `Ctrl+9`).
- Thème sombre/clair et 5 couleurs d'accentuation persistés dans `localStorage`.
- Progression LLM temps réel (`handleGenerationProgress` / `formatProgressLabel` / `stopProgressTimer`) mettant à jour les compteurs de phase (`prompt`, `context`, `thinking`, `generating`), modèle, tokens, débit (`tok/s`) et durée (incluant `'pr': 'pr-progress-meta'`, `'pr-review': 'pr-review-progress-meta'` et `'sprint-report': 'sr-progress-meta'`). Un timer local `progressTimerState` rafraîchit le compteur de secondes toutes les `100 ms` même lorsqu'aucun nouvel événement `generation:progress` n'est émis pendant le chargement du contexte (#149), se réinitialise lors d'une nouvelle génération et s'arrête automatiquement dès que l'élément n'est plus affiché ou détaché du DOM.
- Gestion des sous-onglets `.subtab-btn` scopée au conteneur `.rn-preview-tabs` courant pour basculer indépendamment *Rendu Formaté* / *Markdown Brut* dans Release Notes (`rn-preview` / `rn-raw`), Review PR (`pr-review-preview` / `pr-review-raw` avec re-rendu à la volée via `renderMarkdownBasic`) et Compte rendu de sprint (`sr-preview` / `sr-raw`).
- Gestion complète des vues Dashboard, Diffs, Commits (feedback + type imposé + apply + push), Release Notes (presets, recherche, rendu Markdown, export), Merge / Rebase (`ListBranches`, `AnalyzeIntegration`, `Integrate`, `RunMergeQuickFix`, `AbortOperation`, détection d'opération en cours, avertissement de rebase sur branche publiée et diagnostic des 11 cas de blocage Git avec boutons d'actions rapides), Pull Request (`refreshPRBranches`, `generatePRProposal`, `submitCreatePR`, `resetPRForm` avec liste cliquable de branches cibles lançant la génération IA immédiate, progression `pr-progress-meta`, relecture/édition sans reviewers ni labels, mode Draft et mocks de fallback), Review PR (`refreshPRReviewTargets`, `generatePRReviewReport`, `submitPublishPRReview`, `resetPRReviewForm`, `initPRReviewEventListeners` : lecture de `prs`/`local_branches`/`remote_branches`/`recommended_base`/`gh_warning`, rendu en cartes `.pr-review-pr-card`, `UseWorktree: true` systématique, conservation du verdict IA dans `prReviewLastVerdict` pour la publication sans sélecteur manuel, onglets *Rendu Formaté* / *Markdown Brut* et mocks de fallback), Compte rendu de sprint (dates par défaut J-7 à aujourd'hui, appel `appApi.GetSprintReport`, annulation, rendu via `renderMarkdownBasic`, export `appApi.SaveSprintReportMarkdown`, mock de repli), Conflits (`ResolveConflict`, `ApplyConflictResolution`, `TakeSide`, `AbortOperation`) et Configuration (Ollama avec sélection de modèle par clic sur les chips, diagnostic/sauvegarde Python, cycle de vie et polling des logs Docker).
- Le Dashboard ignore les réponses de rafraîchissement devenues obsolètes après un changement de dépôt, afin qu'une requête démarrée auparavant ne réaffiche pas l'ancien dépôt.

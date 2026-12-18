# `src/cli/tui/config_model.go`

Studio interactif `[4] Configuration` (`ConfigModel`, issue `#117`), organisé autour de **4 parcours guidés** lisibles dès `72×22` :

## Parcours

1. **Configurer l'IA** (`cfgModeAIWizard`) : assistant en 3 étapes (`1. Mode Ollama/Cloud` → `2. Connexion URL ou Clé API masquée avec détection auto + Timeout` → `3. Modèle & Effort IA`), avec validation inline, normalisation d'URL, récupération automatique des modèles du serveur et bascule manuelle si le serveur est injoignable.
2. **Docker Ollama** (`cfgModeDocker`, `cfgModeDockerLogs`) : état du mode et du conteneur (port par défaut `11435`), suivi temps réel de la préparation avec barre de progression (`renderDockerPrepRows`), `[T] Terminal Docker` (auto-rafraîchi toutes les 1,5 s), et choix lors de l'arrêt entre conserver les données (`docker compose down`) ou supprimer les volumes (`docker compose down -v`).
3. **Environnement Python** (`cfgModePython`) : diagnostic (`[V]`) et configuration validée de `PYTHON_BIN` (`auto` ou chemin personnalisé).
4. **Préférences & Dépôt** (`cfgModePrefs`) : notifications IA, changement de dépôt cible (`--repo`) et options `--dev` (`Mock UI` / `Mock IA`).

## Raccourcis rapides & Protections

- `[T]` Ping rapide du fournisseur IA (avec accès direct `[L]` Modèle ou `[M]` Modifier l'IA).
- `[L]` Sélecteur unifié de modèle IA (`/` via `core.FuzzyMatch` + option `✎ Saisir manuellement un modèle…`, compatible Ollama et fournisseurs cloud).
- **Protection pendant génération IA** : toute écriture `.env` / Docker / Python est bloquée avec affichage de la popup modale d'erreur tant qu'une génération IA est en cours.

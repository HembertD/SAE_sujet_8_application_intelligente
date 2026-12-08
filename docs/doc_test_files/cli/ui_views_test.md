# Tests des Vues et Composants UI (`ui_views_test.go`)

Fichier source associé : `test/cli/ui_views_test.go`

## Description

Couvre les composants d'affichage terminal (`src/cli/ui/`) et les flux interactifs des vues (`src/cli/views/`) en injectant un `BackendClient` factice configurable (`fakeViewClient`) et des flux d'entrée simulés (`bufio.NewReader`).

## Tests couverts

1. **`TestUIHelpersAndFormatting`** : valide `PadLeft`, `PadCenter`, `Rgb`, `NeonGradient`, `PrintBanner`, `PrintCard`, `PrintDiffTable`, `PrintCommitCard`, `PrintErrorCard`, `Spinner` (`UpdateLabel`, double `Start`/`Stop`), `SelectCommit` sur liste vide/hors bornes et `Notify*` avec titres personnalisés.
2. **`TestViewsMenuCommitAndReleaseNotesFlows`** : couvre `ShowMainMenu`, `ShowCommitFlow` (erreurs diff/stage/LLM/commit/push, indexation refusée, `ReadChoice` multi-ligne/Entrée vide) et `ShowReleaseNotesFlow` (historique vide/en erreur, erreur génération/enregistrement).
3. **`TestViewsConfigFlowAndDockerToggle`** : couvre `ShowConfigFlow` et `toggleDockerLLM` (`printDockerUnavailable`, `dockerErrorDetail`, modification `.env` et gestion des erreurs Docker `up/down`).
4. **`TestViewsSecondaryScenariosFullPaths`** : couvre les chemins interactifs secondaires de `ShowCommitFlow` (indexation réussie, édition manuelle complète avec corps, type imposé `[T]`, validation et refus push), `ShowReleaseNotesFlow` (commits taggés, enregistrement `.md` réussi, EOF), `ShowConfigFlow` (vérification Python `[P]`, ping réussi `[T]`, réinitialisation `.venv` `auto` / arrêt Docker dans `[M]`) et `PrintCard` en largeur étroite.
5. **`TestViewsErrorDetailsAndRemainingBranches`** : couvre les replis d'erreurs et réponses vides (`timeout` / `nil`) dans `ShowCommitFlow`, `ShowReleaseNotesFlow` et `ShowConfigFlow` (`[P]` avec dépendances manquantes, `[M]` avec `app_load_error` / erreur Docker, `toggleDockerLLM`, `dockerErrorDetail` et `printDockerUnavailable`).

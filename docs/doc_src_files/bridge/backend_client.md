# Client de Pontage Go ↔ Python (Bridge)

Fichiers sources associés :
- `src/bridge/client.go` : Interface publique `BackendClient` et coordinateur `BridgeClient`
- `src/bridge/python_client.go` : Implémentation réelle exécutant le sous-processus Python
- `src/bridge/mock_client.go` : Implémentation de test et mode démo hors-ligne
- `src/bridge/cancel.go` : Annulation des générations LLM en cours (`CancelGeneration`, `ErrGenerationCanceled`)
- `src/bridge/env.go` : Gestionnaire isolé du fichier `.env` (lecture, écriture, parsing)
- `test/cli/bridge_test.go` : Tests unitaires automatisés du module bridge (situés dans `test/cli/`)

## Description

Ce module implémente le pont de communication entre l'interface TUI Go et le backend Python. Il garantit la règle d'architecture **Zéro logique en Go** en s'appuyant sur le principe d'inversion des dépendances (*DIP*) : les vues front-end dépendent exclusivement de l'interface `BackendClient`.

## Architecture & Responsabilités

1. **`BackendClient` (Interface)** :
   - Définit le contrat haut niveau et fortement typé (`GetRepoStatus`, `GetDiff`, `StageAll`, `GenerateCommit`, `ApplyCommit`, `Push`, `GetReleaseNotes`, `GetConfig`, `SaveConfig`, `SaveConfigWithDockerLLM`, `PingOllama`, `DockerOllamaStatus`, `StartDockerOllama`, `StopDockerOllama`, `SaveMarkdownFile`, `IsMock`, `IsDockerLLM`, et pour les conflits `ListConflicts`, `ResolveConflict`, `ApplyConflict`, `TakeSide`, `AbortOperation`, pour l'intégration de branches `ListBranches`, `AnalyzeIntegration`, `Integrate`, `ContinueRebase`, et `CancelGeneration` pour interrompre une génération LLM en cours).

2. **`PythonClient` (Mode Standard)** :
   - Exécute les commandes en sous-processus via `exec.Command` (`python3 -m git_commit_release_notes_generator.service.core`) ;
   - Capture `stdout` pour la désérialisation JSON stricte via `encoding/json` ;
   - Isole les traces et logs sur `stderr` pour ne pas corrompre le flux de données ;
   - Lance les générations LLM avec `exec.CommandContext` : `CancelGeneration` tue le sous-processus, ce qui coupe la connexion vers Ollama (voir `cancel.md`).

3. **`MockClient` (Mode Démo & Tests)** :
   - Fournit les réponses conformes aux jeux d'essais du projet (secrets masqués dans `auth/token_vault.py`, exclusion des fichiers binaires, simulation de délai) ;
   - Permet l'injection d'erreurs ou de réponses sur mesure (`CustomError`, `CustomDiff`, `SimulateDelay=false`) pour les tests unitaires automatisés.

4. **`BridgeClient` (Coordinateur Adaptateur)** :
   - Instancié par `NewBackendClientWithAppRoot(repoRoot, appRoot, forceMockInterface, forceMockIA)` ;
   - Achemine dynamiquement les appels vers `MockClient` ou `PythonClient` selon la variable `MOCK_INTERFACE` du `.env` ou le drapeau `--mockInterface` sans recompilation.

5. **`env.go` (Gestionnaire .env)** :
   - Localisation automatique de la racine de l'application (`FindAppRoot`) par exploration ascendante via `runtime.Caller`, l'exécutable Go (`os.Executable`) et le répertoire courant (`os.Getwd`) ;
   - Résolution stricte à la racine (`FindAppEnvPath`) : garantit que le fichier `.env` est toujours à la racine du projet (`<racine de Gitelligence>/.env`), jamais dans `src/` ni dans le dépôt cible analysé (`repoRoot`) ;
   - Persistance sécurisée (`WriteEnvFile`) : écriture atomique du `.env` à la racine et suppression automatique de tout résidu dans `src/` ;
   - Tests automatisés (`test/cli/bridge_test.go`) : validation de l'isolation du dépôt cible (`TestAppEnvIsolationFromTargetRepo`) et interdiction stricte de tout fichier `.env` dans `src/` (`TestAppEnvNeverInSrc`).

## Points clés

- **Découplage strict** : Le front-end dépend d'une abstraction (`BackendClient`), facilitant les tests unitaires isolés.
- **Résilience et isolation** : Séparation claire entre les appels système et l'environnement de test autonome.
- **Bascule à chaud** : Modification directe de `MOCK_INTERFACE` depuis l'écran de configuration du TUI répercutée immédiatement sans recompilation.

## Rôle dans l'architecture

Passerelle unique d'accès au domaine métier. Toute vue front-end interagit avec le système exclusivement par l'intermédiaire de l'interface `BackendClient`.

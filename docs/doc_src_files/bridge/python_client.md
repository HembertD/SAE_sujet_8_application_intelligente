# Implémentation Réelle PythonClient

Fichier source associé : src/bridge/python_client.go

## Description

Ce module implémente l'interface `BackendClient` en exécutant le backend Python (`backend_python.service.core`) sous la forme de sous-processus système via `os/exec`.

## Responsabilités

- Résoudre dynamiquement l'interpréteur Python (`resolvePythonBin`), par ordre de priorité : `PYTHON_BIN` (variable système ou `.env` applicatif) → environnement virtuel autonome `<appRoot>/.venv` (créé par `scripts/setup_python_env.py`). Aucun repli sur l'interpréteur système (ni `python3` ni `python`) : si aucun des deux n'est trouvé, l'erreur est conservée sur le client et renvoyée au premier appel réel plutôt que de démarrer avec un interpréteur non maîtrisé (voir `CheckPythonEnvironment`, utilisé par `main.go` pour un échec immédiat au lancement).
- Configurer les variables d'environnement du sous-processus : `PYTHONPATH` pointant sur `<appRoot>/src` (séparateur `os.PathListSeparator`, portable Windows/Unix), et transmission de `GITELLIGENCE_APP_ROOT` (avec maintien de `SMART_COMMIT_APP_ROOT` pour rétrocompatibilité).
- Choisir l'URL Ollama effective via `EffectiveOllamaBaseURL` : `http://localhost:11434` quand `USE_DOCKER_LLM=true`, sinon l'URL distante du `.env`. La variable `USE_DOCKER_LLM` est également transmise au sous-processus Python.
- Piloter le conteneur Ollama local (`DockerOllamaStatus`, `StartDockerOllama` / `StopDockerOllama`) via `docker compose`, avec `cmd.Dir` fixé à la racine applicative et des messages d'erreur explicites (binaire Docker absent, sortie vide). Le statut est lu avec `docker compose ps -q ollama` (sortie non vide = conteneur en cours). Le démarrage utilise `--build` pour reconstruire l'image si le Dockerfile ou `entrypoint.sh` a changé.
- Exécuter les commandes métier (`--action status`, `diff`, `stage-all`, `generate-commit`, `apply-commit`, `push`, `release-notes`, `ping-ollama`, et pour les conflits `list-conflicts`, `resolve-conflict`, `apply-conflict`, `take-side`, `abort-operation`).
- **Conflits** : contrairement à `StageAll`, `ApplyCommit` et `Push` (qui renvoient `Success=false` sans erreur Go), les actions de conflit transforment un refus du backend en erreur portant son message (`runActionResult`). L'écran des conflits ne peut donc jamais confondre un refus avec un succès. `ApplyConflict` écrit le contenu validé dans un fichier temporaire passé via `--resolved-content-file`, puis le supprime : un fichier source entier dépasserait la limite d'une ligne de commande Windows (~32 000 caractères).
- Isoler les flux : capture du JSON strict sur `stdout` et redirection des logs/traces sur `stderr`.
- **Annulation (issue #83)** : `CancelGeneration()` tue le sous-processus Python en cours via `exec.CommandContext` (le contexte est créé par `buildPythonCommandContext` dans chaque méthode de génération). L'arrêt forcé ferme la connexion HTTP vers Ollama et fait renvoyer `ErrGenerationCanceled` (enveloppant `context.Canceled`) au lieu de l'erreur technique produite par l'arrêt forcé. Le CLI centralise la gestion des signaux dans `main.go` : `SIGINT`/`SIGTERM` appellent `ui.CancelActiveGeneration()`, qui annule le contexte du panneau `LiveProgress` ; les vues appellent alors `client.CancelGeneration()`.
- Désérialiser les réponses JSON dans des structures Go fortement typées (`models`).

## Points clés

- **Résilience** : En cas d'erreur du sous-processus, le message `stderr` est extrait et formaté pour un affichage propre sans panic.
- **Isolation du dépôt cible** : Le dépôt cible est transmis via `--repo`, tandis que le code et la configuration proviennent exclusivement de l'application.

## Détails déplacés du code source

Précisions issues des commentaires retirés de `python_client.go` :

- `PythonClient` implémente `BackendClient` en communiquant avec le sous-processus Python et ne contient AUCUNE logique métier : tout le traitement est délégué à Python.
- `ResolvePythonBin(appRoot)` (et alias interne `resolvePythonBin`) : fonction exportée résolvant l'interpréteur par ordre de priorité : `PYTHON_BIN` (système puis `.env`), puis `<appRoot>/.venv/Scripts/python.exe` (Windows) ou `<appRoot>/.venv/bin/python` (Unix) si présent. Si un chemin vers le script d'activation (`activate`) est renseigné au lieu du binaire `python`, résout automatiquement le binaire voisin dans le même dossier `bin/`. Si ni l'un ni l'autre n'existe, retourne une erreur explicite guidant vers `scripts/setup_python_env.py` (commande adaptée à l'OS, cf. `SetupEnvCommand()`) ou `PYTHON_BIN` (*fail fast*, plutôt qu'un repli silencieux suivi d'un `ModuleNotFoundError` différé). Si `appRoot` est vide, résout automatiquement la racine via `FindAppRoot()`.
- `VerifyPythonEnvironment(appRoot)` : exécute une sonde en sous-processus pour vérifier en profondeur que l'interpréteur résolu fonctionne, que les dépendances requises (`GitPython`, `PyYAML`) sont installées et que le module applicatif backend peut être chargé avec succès sans erreur d'import.
- `SystemPythonCommandFor(goos)` / `SystemPythonCommand()` : nom de l'interpréteur système à taper dans un terminal, `python` sous Windows et `python3` ailleurs (Ubuntu/Debian n'ont souvent pas de `python`). `SetupEnvCommand()` en dérive la commande d'initialisation du `.venv`. `PythonBinExampleFor(goos)` / `PythonBinExample()` donnent un exemple de `PYTHON_BIN` dans le format de chemin de l'OS (`C:\chemin\vers\python.exe` ou `/chemin/vers/python3`). Ces fonctions servent **uniquement aux messages d'aide** (`ResolvePythonBin`, `CheckPythonEnvironment`, `main.go`, `config_view.go`) : l'application n'utilise jamais l'interpréteur système, conformément au *fail fast* ci-dessus.
- `VerifyPythonCandidate(appRoot, candidatePyBin, isAuto)` : vérifie un interpréteur candidat avant acceptation et enregistrement dans le `.env` (en mode `auto` pour tester le `.venv`, ou sur un chemin personnalisé avec tolérance `activate` -> `python`).
- `CheckPythonEnvironment(appRoot)` : exploite `VerifyPythonEnvironment` pour garantir au démarrage du CLI (`main.go`) que l'environnement Python est complet et opérationnel, arrêtant immédiatement le programme en cas de dépendance manquante ou d'environnement défaillant (sauté en mode mock-interface).
- `runPythonCommand` exécute la commande Python et récupère `stdout`, après avoir vérifié qu'aucune erreur de résolution d'interpréteur n'est en attente (`pythonBinErr`) ; `PYTHONPATH` pointe sur le dossier `src` de l'application, avec candidats de secours si `appSrc` n'est pas résolu ; la configuration est chargée exclusivement depuis l'application (`p.appRoot`, JAMAIS `p.repoRoot`).
- `IsMock` retourne toujours `false` ; chaque méthode (`GetRepoStatus`, `GetDiff`, `StageAll`, `GenerateCommit`, `ApplyCommit`, `Push`, `GetReleaseNotes`, `GetConfig`, `SaveConfig`, `PingOllama`, `SaveMarkdownFile`) interroge le backend Python pour l'action correspondante, `SaveConfig` notifiant Python après écriture du `.env` applicatif et `SaveMarkdownFile` écrivant localement le changelog exporté.
- `IsDockerLLM` lit `USE_DOCKER_LLM` via `ReadDockerLLMSettingFromEnv(p.appRoot)` (variable d'environnement prioritaire, puis `.env`).
- `dockerComposeCommand` prépare une commande `docker compose` : vérification de la présence de `docker-compose.yml`, `cmd.Dir` fixé à `p.appRoot`, et contexte d'exécution pour pouvoir borner les commandes de diagnostic.
- `dockerComposeOutput` exécute une commande `docker compose` et renvoie stdout/stderr combinés, utile pour les logs de build et les erreurs de lancement.
- `DockerOllamaStatus` exécute `docker compose ps -q ollama` avec un timeout de 10 secondes et ne lit que **stdout** : un warning Docker Compose sur stderr ne peut donc pas être confondu avec un identifiant de conteneur. Un identifiant non vide indique que le conteneur tourne. Une indisponibilité de Docker n'est pas une erreur fatale ; elle est exposée dans `DockerStatusResponse.Error` pour l'affichage TUI.
- `runDockerCompose` factorise `docker compose up -d --build` / `down` via `dockerComposeOutput`, avec repli sur `err.Error()` si `CombinedOutput` ne renvoie aucune sortie (ex: binaire `docker` introuvable). Le message de démarrage précise qu'il s'agit de l'exécution de la commande, pas d'une garantie que le conteneur restera actif : le téléchargement du modèle peut échouer ensuite et l'état réel doit être vérifié via `DockerOllamaStatus`.

## Commentaires de fonction (dupliqués du code source)

- `NewPythonClient()` : Instancie le client Python en résolvant la racine applicative.
- `NewPythonClientWithAppRoot()` : Instancie le client Python avec racines explicites et interpréteur résolu.
- `PythonClient.runPythonCommand()` : Exécute le module Python et capture sa sortie standard.
- `PythonClient.runPythonStreamingCommand()` : Exécute le module Python avec `--stream` via `StdoutPipe()` + `bufio.Scanner`, diffuse les événements `progress` au fur et à mesure et retourne le JSON final `result`.
- `PythonClient.IsMock()` : Indique que le client réel n'est jamais en simulation.
- `PythonClient.GetRepoStatus()` : Interroge le backend Python pour le statut du dépôt.
- `PythonClient.GetDiff()` : Interroge le backend Python pour le diff.
- `PythonClient.StageAll()` : Demande au backend Python d'indexer tous les fichiers.
- `PythonClient.GenerateCommit()` / `GenerateCommitWithProgress()` : Demande au backend Python une proposition de commit (avec flux temps réel optionnel).
- `PythonClient.ApplyCommit()` : Demande au backend Python d'appliquer le commit.
- `PythonClient.Push()` : Demande au backend Python de pousser vers le distant.
- `PythonClient.GetReleaseNotes()` / `GetReleaseNotesWithProgress()` : Demande au backend Python les notes de version (avec flux temps réel optionnel).
- `PythonClient.GetConfig()` : Charge la configuration réelle depuis l'environnement.
- `PythonClient.SaveConfig()` : Persiste la configuration puis notifie le backend Python.
- `PythonClient.PingOllama()` : Interroge le backend Python sur l'état d'Ollama.
- `PythonClient.SaveMarkdownFile()` : Sauvegarde le contenu Markdown dans le dépôt cible, à un chemin relatif à sa racine (ex : `release-notes/v1.0.0_v1.1.0.md`), en créant les dossiers manquants (`writeFileInRepo`, partagé avec `MockClient`). La racine est retrouvée par `FindGitRoot`, qui remonte depuis `--repo` jusqu'au dossier contenant `.git` (dossier, ou fichier pour un worktree ou un sous-module). Comme le backend Python accepte un `--repo` qui désigne un sous-dossier du dépôt, le fichier atterrirait sinon dans ce sous-dossier. Hors de tout dépôt, le dossier de départ est utilisé tel quel.
- `PythonClient.IsDockerLLM()` : Lit l'activation du mode Docker depuis l'environnement ou le `.env`.
- `PythonClient.DockerOllamaStatus()` : Vérifie si le conteneur Ollama est en cours via `docker compose ps -q ollama`.
- `PythonClient.StartDockerOllama()` : Lance le conteneur Ollama via `docker compose up -d --build`.
- `PythonClient.StopDockerOllama()` : Arrête le conteneur Ollama via `docker compose down`.
- `PythonClient.runActionResult()` : Exécute une action renvoyant un `ActionResult` et transforme un refus métier (`success=false`) en erreur.
- `PythonClient.ListConflicts()` : Demande au backend l'opération en cours et ses fichiers en conflit (`list-conflicts`).
- `PythonClient.ResolveConflict()` : Demande une proposition de résolution IA (`resolve-conflict`), sans écriture sur disque.
- `PythonClient.ResolveConflictWithProgress()` : Idem avec `--stream` quand `onProgress` est fourni : les événements NDJSON de progression sont transmis au fur et à mesure (`runPythonStreamingCommand`), puis le résultat final est décodé.
- `PythonClient.ApplyConflict()` : Écrit la résolution validée via un fichier temporaire (`apply-conflict --resolved-content-file`).
- `PythonClient.TakeSide()` : Garde entièrement une version, `ours` ou `theirs` (`take-side`).
- `PythonClient.AbortOperation()` : Annule le merge, rebase, cherry-pick ou revert en cours (`abort-operation`).
- `PythonClient.ListBranches()` / `AnalyzeIntegration(target)` / `Integrate(target, strategy)` / `ContinueRebase()` : Actions `branches`, `analyze-integration`, `integrate` et `continue-rebase`. Un refus métier (`success=false`) devient une erreur portant le message du backend ; un conflit n'est pas une erreur (`Status` vaut `conflicts`).
- `PythonClient.CancelGeneration()` : Interrompt la génération LLM en cours en tuant le sous-processus Python (`exec.CommandContext`), ce qui ferme la connexion HTTP vers Ollama. La génération renvoie `ErrGenerationCanceled` au lieu de l'erreur technique produite par l'arrêt forcé. Les commandes de génération passent par `buildPythonCommandContext`, `runPythonCommandContext` et `runPythonStreamingCommand(ctx, ...)`.
- `PythonClient.GetSprintReport(sprintNumber int, since, until string, onProgress func(models.GenerationProgress)) (*models.SprintReportResponse, error)` : Génère un compte-rendu de sprint structuré (objectifs, user stories, livrables/DoR&DoD, métriques) sur une plage de dates. `sprintNumber=0` = auto. `since`/`until` acceptent formats relatifs (`7 days ago`) ou ISO (`YYYY-MM-DD`). Supporte le streaming de progression NDJSON via `onProgress`.
- `PythonClient.GetSprintReportSync(sprintNumber int, since, until string) (*models.SprintReportResponse, error)` : Version synchrone (sans callback de progression).

## Mode release portable (`-tags release`)

Lorsque le binaire est compilé avec `-tags release` (cf. `release_backend.go`) :

- `ResolvePythonBin` appelle `ResolveEmbeddedBackend(appRoot)` en priorité pour extraire et retourner `gitelligence-backend` (ou `gitelligence-backend.exe`).
- `runPythonProbe` ignore la sonde `-c` si le binaire résolu est `gitelligence-backend[.exe]` (qui n'accepte que `--action`) et retourne directement un `PythonEnvReport{Success: true}` après vérification de la présence du fichier.
- `buildPythonCommandContext` omet `-m <module>` lors de l'exécution de `gitelligence-backend[.exe]`.
- `dockerComposeCommand` utilise `ResolveEmbeddedDockerDir(p.appRoot)` pour localiser les fichiers Compose extraits et ajoute explicitement `--env-file <appRoot>/.env` lorsque ce fichier existe.

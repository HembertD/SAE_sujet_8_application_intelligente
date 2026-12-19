# Interface BackendClient et Coordinateur BridgeClient

Fichier source associé : src/bridge/client.go

## Description

Ce fichier définit l'interface maîtresse `BackendClient` et le coordinateur adaptateur `BridgeClient` qui fait le lien entre les vues de l'interface en ligne de commande et les implémentations réelles (`PythonClient`) ou simulées (`MockClient`).

## Responsabilités

- Définir le contrat d'interface haut niveau `BackendClient` regroupant les actions du domaine Git, Ollama et configuration.
- Instancier le coordinateur via `NewBackendClientWithAppRoot(repoRoot, appRoot, forceMockInterface, forceMockIA, forceDockerLLM...)`.
- Gérer le cycle de vie du conteneur Ollama Docker (`DockerOllamaStatus`, `StartDockerOllama`, `StopDockerOllama`, `RestartDockerOllama`, `GetDockerLogs`), en **déléguant au client actif** : le mode mock n'exécute jamais de commande Docker réelle.
- Construire la consigne de type imposé via `BuildForcedTypeFeedback(chosenType, comment)` partagée entre CLI et GUI.
- **Adresse effective du LLM** : `EffectiveOllamaBaseURL(cfg)` renvoie `http://localhost:11434` (`DockerOllamaBaseURL`) lorsque `USE_DOCKER_LLM` est actif, sinon l'URL distante du `.env` ; cette dernière reste conservée pour revenir au serveur de l'IUT après désactivation.
- Maintenir la référence vers le dépôt cible (`repoRoot`) et la racine de l'application (`appRoot`).
- Assurer le routage dynamique vers le délégué actif en fonction du drapeau `--mockInterface` ou du paramètre `MOCK_INTERFACE` du `.env`.
- Fournir les méthodes de consultation et modification de la configuration (`GetConfig`, `SaveConfig`).
- Exposer la résolution des conflits (`ListConflicts`, `ResolveConflict`, `ResolveConflictWithProgress`, `ApplyConflict`, `TakeSide`, `AbortOperation`), déléguée au client actif. Seules `ApplyConflict`, `TakeSide` et `AbortOperation` modifient le dépôt : l'écran `conflict_view.go` ne les appelle qu'après une confirmation explicite.
- Déléguer les actions de review PR (`ListReviewTargets`, `GeneratePRReview`, `GeneratePRReviewWithProgress`, `PublishPRReview`) au client actif; la publication n'est appelée qu'après confirmation explicite par le frontend.

## Points clés

- **Inversion des dépendances (DIP)** : Le front-end dépend exclusivement de l'abstraction `BackendClient`.
- **Zéro logique métier en Go** : Les traitements d'analyse Git, LLM et release notes sont délégués au backend Python.

## Détails déplacés du code source

Précisions issues des commentaires retirés de `client.go` :

- `BridgeClient` coordonne l'accès au backend en déléguant à `PythonClient` ou `MockClient` ; `activeDelegate` renvoie l'implémentation active selon `IsMock`.
- `IsMock` indique si le mode simulation est actif : le drapeau forcé `forceMockInterface` est prioritaire, sinon l'état en mémoire `isMock` initialisé depuis `ReadMockSettingFromEnv` et mis à jour par `SaveConfig`.
- `IsDockerLLM` suit la même logique : `forceDockerLLM` (flag `--docker-llm`) est prioritaire, sinon l'état en mémoire `isDockerLLM` initialisé depuis le `.env`/l'environnement et mis à jour par `SaveConfigWithDockerLLM`. Cela évite qu'une variable d'environnement globale écrase une modification faite dans l'interface. La sauvegarde resynchronise également `USE_DOCKER_LLM` dans l'environnement du processus (sauf mode forcé) pour que le sous-processus Python utilise immédiatement la même valeur.
- `GetConfig` lit la configuration depuis le `.env` de l'application et force `MockInterface` à `true` si `forceMockInterface` est actif, ainsi que `MockAI` à `true` si `forceMockIA` est actif ; expose également l'état de `DockerLLM`.
- `SaveConfig` persiste la nouvelle configuration dans le `.env` applicatif puis actualise l'état du client : mise à jour dynamique de `isMock` sauf si forcé par `--mockInterface`, et notification du backend Python via `save-config` uniquement en mode réel.
- `SaveConfigWithDockerLLM` persiste la configuration avec la valeur explicite de `USE_DOCKER_LLM`.
- `DockerOllamaStatus`, `StartDockerOllama` et `StopDockerOllama` délèguent à `activeDelegate()` : `PythonClient` interroge réellement `docker compose ps -q ollama` et exécute `docker compose up -d --build` / `down`, tandis que `MockClient` renvoie un état et des réponses simulés sans toucher au système.
- `EffectiveOllamaBaseURL` centralise le choix de l'URL Ollama (localhost en mode Docker, URL du `.env` sinon) pour le client Python et l'affichage de configuration.
- `IsDockerLLM` indique si le mode LLM via Docker est activé.

## Commentaires de fonction (dupliqués du code source)

- `NewBackendClient()` : Instancie le client backend en résolvant automatiquement la racine applicative.
- `NewBackendClientWithAppRoot()` : Instancie le coordinateur avec dépôt cible et racine applicative explicites.
- `BridgeClient.activeDelegate()` : Sélectionne le délégué actif selon le mode simulation.
- `BridgeClient.IsMock()` : Indique si le mode simulation est actif.
- `BridgeClient.GetRepoStatus()` : Délègue la récupération du statut du dépôt.
- `BridgeClient.GetDiff()` : Délègue la récupération du diff.
- `BridgeClient.StageAll()` : Délègue l'indexation de tous les fichiers.
- `BridgeClient.GenerateCommit()` : Délègue la génération de la proposition de commit.
- `BridgeClient.GenerateCommitWithProgress()` : Délègue l'inférence du commit avec remontée en temps réel des événements `GenerationProgress`.
- `BridgeClient.ApplyCommit()` : Délègue l'application du message de commit.
- `BridgeClient.Push()` : Délègue la poussée vers le dépôt distant.
- `BridgeClient.GetReleaseNotes()` : Délègue la génération des notes de version.
- `BridgeClient.GetReleaseNotesWithProgress()` : Délègue la génération des release notes avec remontée temps réel.
- `BridgeClient.PingOllama()` : Délègue la vérification de joignabilité d'Ollama.
- `BridgeClient.SaveMarkdownFile()` : Délègue la sauvegarde du fichier Markdown.
- `BridgeClient.GetConfig()` : Charge la configuration depuis l'environnement applicatif.
- `BridgeClient.SaveConfig()` : Persiste la configuration (USE_DOCKER_LLM conservé) et notifie le backend réel si nécessaire.
- `BridgeClient.SaveConfigWithDockerLLM()` : Persiste la configuration avec USE_DOCKER_LLM explicite.
- `BridgeClient.IsDockerLLM()` : Indique si le mode LLM via Docker est actif.
- `BridgeClient.DockerOllamaStatus()` : Interroge l'état du conteneur Ollama via le client actif (réel ou simulé).
- `BridgeClient.StartDockerOllama()` : Lance le conteneur Ollama Docker via `docker compose up -d --build`.
- `BridgeClient.StopDockerOllama()` : Arrête le conteneur Ollama Docker via `docker compose down`.
- `BridgeClient.ListConflicts()` : Délègue la liste des fichiers en conflit au client actif.
- `BridgeClient.ResolveConflict()` : Délègue la proposition de résolution IA (sans écriture) au client actif.
- `BridgeClient.ResolveConflictWithProgress()` : Idem, en transmettant les événements de progression à `onProgress` (barre `LiveProgress` de l'écran des conflits).
- `BridgeClient.ApplyConflict()` : Délègue l'écriture d'une résolution validée au client actif.
- `BridgeClient.TakeSide()` : Délègue la résolution « garder une version entière » au client actif.
- `BridgeClient.AbortOperation()` : Délègue l'annulation de l'opération en cours au client actif.
- `BridgeClient.ListBranches()` / `AnalyzeIntegration(target)` : Délèguent la liste des branches et l'analyse d'une intégration (sans modification) au client actif.
- `BridgeClient.Integrate(target, strategy)` / `ContinueRebase()` : Délèguent le merge / rebase et la poursuite d'un rebase au client actif. Appelées seulement après confirmation explicite.
- `BridgeClient.CancelGeneration()` : Interrompt la génération LLM en cours (commit, release notes, conflit). Les deux délégués sont sollicités, le mode mock ayant pu être basculé pendant la génération. Renvoie `false` si rien n'était en cours. À ne pas confondre avec `AbortOperation`, qui annule un merge ou un rebase Git.
- `BridgeClient.GetSprintReport(sprintNumber int, since, until string, onProgress func(models.GenerationProgress)) (*models.SprintReportResponse, error)` : Génère un compte-rendu de sprint structuré (objectifs, user stories, livrables/DoR&DoD, métriques) sur une plage de dates. `sprintNumber=0` = auto. `since`/`until` acceptent formats relatifs (`7 days ago`) ou ISO (`YYYY-MM-DD`). Supporte le streaming de progression NDJSON via `onProgress`.
- `BridgeClient.GetSprintReportSync(sprintNumber int, since, until string) (*models.SprintReportResponse, error)` : Version synchrone (sans callback de progression).
- `BridgeClient.ListReviewTargets()` / `GeneratePRReview*()` : Délèguent la sélection des PR/branches et la génération au backend Python ou au mock.
- `BridgeClient.PublishPRReview(prNumber, verdict, body)` : Délègue la publication explicite à GitHub via le backend.

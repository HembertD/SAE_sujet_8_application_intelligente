# Modèles de Données Typées CLI

Fichier source associé : src/bridge/models/types.go

## Description

Ce module regroupe l'ensemble des structures de données Go représentant les échanges JSON entre le front-end Go et le back-end Python. Il assure un typage strict et évite les manipulations de chaînes de caractères brutes.

## Structures principales

### RepoStatus
Représente l'état contextuel du dépôt Git transmis par Python :
- `IsGitRepo` (`bool`) : indique si le répertoire courant est un dépôt Git valide ;
- `RepoPath` (`string`) : chemin absolu de la racine du dépôt ;
- `Branch` (`string`) : nom de la branche courante ;
- `StagedCount` (`int`) : nombre de fichiers indexés (`staged`) prêts pour le commit ;
- `UnstagedCount` (`int`) : nombre de fichiers modifiés non indexés ;
- `Operation` (`string`) : opération Git en cours (`none`, `merge`, `rebase`, `cherry-pick`, `revert`) ;
- `ConflictCount` (`int`) : nombre de fichiers encore en conflit ;
- `MergeMessage` (`string`) : message préparé par Git pour terminer l'opération (ex : `Merge branch 'feature'`).

La méthode `HasOperationInProgress()` (sûre sur un pointeur `nil`) indique si une opération est en cours. Le bandeau et le menu l'utilisent pour signaler le conflit.

### Conflits : ConflictFile, ConflictListResponse, ConflictSection & ConflictResolution
Structures des actions `list-conflicts` et `resolve-conflict` du backend (voir `core.md`) :
- `ConflictFile` : un fichier en conflit (`Path`, `ConflictType` comme `both_modified` ou `deleted_by_them`, `ResolutionSupported`, `IsBinary`, `Reason`, `SectionCount`) ;
- `ConflictListResponse` : l'opération en cours (`Operation`, `InProgress`), le message de fin préparé par Git (`MergeMessage`) et la liste `Conflicts` ;
- `ConflictSection` : une zone `<<<<<<<` / `>>>>>>>` avec ses versions (`Base`, `Ours`, `Theirs`), la proposition de l'IA (`ResolvedCode`) et son explication (`Explanation`) ;
- `ConflictResolution` : la proposition complète pour un fichier (`Sections` et `ResolvedFullContent`, le fichier entier reconstruit), et les métriques de génération (`Metrics`, `*GenerationMetrics`, absent si le backend n'en fournit pas). Rien n'est écrit sur disque tant que l'utilisateur ne l'a pas validée.

### Intégration de branches : BranchListResponse, IntegrationAnalysis & IntegrationResult
Structures des actions `branches`, `analyze-integration`, `integrate` et `continue-rebase` (voir `core.md`, #135) :
- `BranchListResponse` : branche courante (`Current`), branches locales (`Local`) et distantes (`Remote`) ;
- `IntegrationAnalysis` : écarts (`Ahead` = commits propres, `Behind` = commits à intégrer), `CanFastForward`, `CurrentPublished`, `UsesMergeCommits`, les blocages (`Blockers`) et la stratégie recommandée (`Recommended` : `merge`, `rebase` ou `none`) avec sa raison (`Reason`) ;
- `IntegrationResult` : `Status` (`up_to_date`, `done` ou `conflicts`), `Strategy`, `Sha`, `FastForward`, `ConflictCount` et `Message`.

### DiffFile
Détail d'un fichier extrait du diff Git par le backend :
- `Path` (`string`) : chemin relatif du fichier modifié ;
- `Status` (`string`) : type d'opération (`M` pour modifié, `A` pour ajouté, `D` pour supprimé) ;
- `Added` / `Removed` (`int`) : volume de lignes ajoutées et supprimées ;
- `Binary` (`bool`) : indicateur de fichier binaire (exclu de l'analyse LLM) ;
- `HasSecretsMasked` (`bool`) : signal visuel indiquant si un secret/token a été assaini par sécurité.

### CommitProposal
Proposition de commit générée par le modèle LLM au format Conventional Commits :
- `Type` (`string`) : catégorie conventionnelle (`feat`, `fix`, `docs`, `refactor`, etc.) ;
- `Scope` (`string`, optionnel) : sous-système concerné ;
- `Subject` (`string`) : message descriptif concis ;
- `Body` (`string`, optionnel) : explications détaillées de la modification ;
- `RawFormatted` (`string`) : message assemblé prêt pour `git commit` ;
- `Metrics` (`*GenerationMetrics`, optionnel) : consommation de tokens et durées mesurées par le backend.

### GenerationMetrics & GenerationProgress
- `GenerationMetrics` : bilan final transmis dans `CommitProposal` et `ReleaseNotesResponse` (`Model`, `PromptTokens`, `CompletionTokens`, `TotalTokens`, `ThinkingTokens`, `OutputTokens`, `DurationMs`, `ServerDurationMs`, `TokensPerSecond`, `Attempts`).
- `GenerationProgress` : événement NDJSON temps réel reçu pendant le streaming (`Phase`, `Detail`, `Model`, `Attempt`, `PromptTokens`, `CompletionTokens`, `TotalTokens`, `ElapsedMs`, `TokensPerSecond`, `PromptEstimated`).

### ConfigResponse, PingResponse & DockerStatusResponse
- `ConfigResponse` : paramètres de configuration lus dans le `.env` applicatif (`OllamaBaseURL`, `OllamaModel`, `TimeoutS`, `EnableNotifications`, `MockInterface`, `MockAI`, `DockerLLM`, `PythonBin`, `ResolvedPythonBin`).
- `PingResponse` : diagnostic réseau vers le serveur Ollama de l'IUT (latence en millisecondes et liste des modèles disponibles).
- `DockerStatusResponse` : état du conteneur Ollama piloté par Docker Compose (`Success`, `Running`, `ContainerID`, `Error`), utilisé par l'écran Configuration pour afficher `En cours`, `Arrêté` ou `Indisponible`.

## Rôle dans l’architecture

Contrat d'interface formel entre la sortie standard JSON du backend Python et les vues d'affichage en Go.

## Détails déplacés du code source

Précisions issues des commentaires retirés de `types.go` et non redondantes avec les sections ci-dessus :

- `DiffResponse` contient la liste des fichiers en attente (`Files`) et les métadonnées associées (`Success`, `Error`, `StagedCount`).
- `ActionResult` représente le retour d'une action exécutée par Python (`commit`, `stage`, `push`, `save`, et pour les conflits `apply-conflict`, `take-side`, `abort-operation`), avec `Message`, `Sha`, `Error` et `Result` optionnels. `Result` précise l'issue de `take-side` : `kept` (version gardée) ou `deleted` (fichier supprimé).
- `DockerStatusResponse` distingue l'échec d'interrogation (`Success=false` + `Error`) de l'absence de conteneur actif (`Success=true`, `Running=false`), afin que l'interface puisse afficher `Indisponible` sans confondre cet état avec un conteneur simplement arrêté.
- `ReleaseNotesResponse` contient le texte Markdown synthétisé par le LLM (`Markdown`), encadré par `FromTag` / `ToTag` et `CommitCount`.
- Le champ `Status` de `DiffFile` reprend les codes Git usuels (`M`, `A`, `D`, `R`, etc.).
- `RepoStatus` représente l'état brut du dépôt fourni par le backend Python ; `CommitProposal` représente la suggestion au format Conventional Commits ; `ConfigResponse` contient les paramètres lus ou écrits dans le `.env` par Python ; `PingResponse` contient le diagnostic de joignabilité du serveur Ollama de l'IUT.

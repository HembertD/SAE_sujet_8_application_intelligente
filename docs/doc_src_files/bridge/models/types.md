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
- `UnstagedCount` (`int`) : nombre de fichiers modifiés non indexés.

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
- `ActionResult` représente le retour d'une action exécutée par Python (`commit`, `stage`, `push`, `save`), avec `Message`, `Sha` et `Error` optionnels.
- `DockerStatusResponse` distingue l'échec d'interrogation (`Success=false` + `Error`) de l'absence de conteneur actif (`Success=true`, `Running=false`), afin que l'interface puisse afficher `Indisponible` sans confondre cet état avec un conteneur simplement arrêté.
- `ReleaseNotesResponse` contient le texte Markdown synthétisé par le LLM (`Markdown`), encadré par `FromTag` / `ToTag` et `CommitCount`.
- Le champ `Status` de `DiffFile` reprend les codes Git usuels (`M`, `A`, `D`, `R`, etc.).
- `RepoStatus` représente l'état brut du dépôt fourni par le backend Python ; `CommitProposal` représente la suggestion au format Conventional Commits ; `ConfigResponse` contient les paramètres lus ou écrits dans le `.env` par Python ; `PingResponse` contient le diagnostic de joignabilité du serveur Ollama de l'IUT.

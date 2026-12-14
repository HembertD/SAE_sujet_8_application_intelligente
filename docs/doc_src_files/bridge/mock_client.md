# Implémentation Simulée MockClient

Fichier source associé : src/bridge/mock_client.go

## Description

Ce module implémente l'interface `BackendClient` en fournissant des réponses synthétiques immédiates pour le mode démo hors-ligne et les tests automatisés du front-end.

## Responsabilités

- Simuler un dépôt Git actif avec des modifications réalistes (détection de secrets, fichiers binaires, ajouts/suppressions).
- Générer des messages de commit simulés respectant la convention Conventional Commits.
- Produire des Release Notes formatées en Markdown sans appel réseau.
- Simuler la connectivité et la latence avec un serveur Ollama.
- Simuler l'état du conteneur Ollama (`DockerOllamaStatus`) et son cycle de vie (démarrage/arrêt) sans exécuter de commande Docker réelle.
- Simuler un merge en conflit pour l'écran `[3]` : trois fichiers typiques (`src/auth/login.py` modifié des deux côtés avec une proposition IA, `assets/logo.png` binaire, `docs/old_api.md` supprimé en entrée). Le merge simulé est créé au premier `ListConflicts` : le reste du mode mock (commit, release notes) garde son comportement habituel tant que l'écran n'a pas été ouvert. Chaque résolution (`ApplyConflict`, `TakeSide`) retire le fichier de la liste. `ApplyCommit` est refusé tant qu'il reste des conflits, puis termine le merge. `AbortOperation` l'annule.
- Permettre la surcharge (`CustomError`, `CustomDiff`, `CustomConflicts`, `SimulateDelay = false`) pour les tests unitaires Go.

## Points clés

- **Autonomie totale** : Permet de présenter l'application ou d'exécuter des tests d'interface sans nécessiter de serveur Ollama actif ni de backend Python installé.
- **Conformité aux règles de sécurité** : Démontre la détection des clés API sensibles et l'exclusion des fichiers binaires.

## Détails déplacés du code source

Précisions issues des commentaires retirés de `mock_client.go` :

- `MockClient` fournit une implémentation de `BackendClient` pour les tests et le mode hors-ligne ; les champs `CustomRepoStatus`, `CustomDiff`, `CustomCommitProposal`, `CustomReleaseNotes`, `CustomPing` et `CustomError` permettent la surcharge pour les tests unitaires.
- `IsMock` retourne toujours `true` ; `SimulateDelay` (via `sleep`) simule les latences réseau.
- Données types : branche `interface-cli` avec 3 fichiers indexés et 1 non indexé ; `src/auth/token_vault.py` avec données sensibles masquées (`HasSecretsMasked`) ; `assets/banner.png` comme fichier binaire exclu.
- `GenerateCommit` renvoie une proposition Conventional Commits adaptée au `feedback` éventuel ; `ApplyCommit` applique le commit sur la branche courante ; `Push` envoie vers la branche distante ; `GetReleaseNotes` synthétise le Markdown entre deux tags ; `PingOllama` vérifie la joignabilité d'Ollama ; `SaveMarkdownFile` enregistre localement le Markdown exporté ; `GetConfig` / `SaveConfig` lisent et mettent à jour le `.env` applicatif.
- `dockerRunning` conserve l'état simulé du conteneur : `DockerOllamaStatus` le renvoie, `StartDockerOllama` le passe à `true` et `StopDockerOllama` à `false`, sans aucun appel système.

## Commentaires de fonction (dupliqués du code source)

- `NewMockClient()` : Instancie le client simulé avec la même racine pour dépôt et application.
- `NewMockClientWithAppRoot()` : Instancie le client simulé avec racines distinctes.
- `MockClient.sleep()` : Simule une latence réseau lorsque activée.
- `MockClient.IsMock()` : Indique que le client est toujours en mode simulation.
- `MockClient.GetRepoStatus()` : Retourne un statut de dépôt simulé.
- `MockClient.GetDiff()` : Retourne un diff simulé avec secrets et binaires.
- `MockClient.StageAll()` : Simule l'indexation de tous les fichiers.
- `MockClient.GenerateCommit()` / `GenerateCommitWithProgress()` : Génère une proposition de commit simulée adaptée au retour (avec simulation progressive des tokens/durée et métriques `GenerationMetrics`).
- `MockClient.ApplyCommit()` : Simule l'application du commit sur la branche courante.
- `MockClient.Push()` : Simule la poussée vers la branche distante.
- `MockClient.GetReleaseNotes()` / `GetReleaseNotesWithProgress()` : Génère des notes de version simulées entre deux tags avec progression temps réel et métriques.
- `MockClient.GetConfig()` : Charge la configuration simulée depuis l'environnement.
- `MockClient.SaveConfig()` : Persiste la configuration simulée dans le .env applicatif.
- `MockClient.PingOllama()` : Retourne un diagnostic Ollama simulé.
- `MockClient.DockerOllamaStatus()` : Retourne l'état simulé du conteneur Ollama.
- `MockClient.StartDockerOllama()` : Passe l'état simulé du conteneur à « en cours ».
- `MockClient.StopDockerOllama()` : Passe l'état simulé du conteneur à « arrêté ».
- `MockClient.SaveMarkdownFile()` : Sauvegarde le contenu Markdown dans le dépôt simulé, à un chemin relatif à sa racine, en créant les dossiers manquants (même code d'écriture que `PythonClient`).
- `MockClient.ListConflicts()` : Renvoie le merge simulé et les fichiers encore en conflit.
- `MockClient.ResolveConflict()` : Simule une proposition IA (refusée pour un binaire ou une suppression), sans rien écrire.
- `MockClient.ResolveConflictWithProgress()` : Idem, avec une génération simulée (`simulateGenerationStream`) qui émet des événements de progression et renseigne `Metrics`.
- `MockClient.ApplyConflict()` : Simule l'écriture d'une résolution validée (refusée si elle contient des marqueurs).
- `MockClient.TakeSide()` : Simule la conservation d'une version entière (`kept` ou `deleted`), refusée pendant un rebase.
- `MockClient.AbortOperation()` : Simule l'annulation de l'opération en cours.
- `MockClient.CancelGeneration()` : Interrompt la génération simulée en cours : l'attente de `simulateGenerationStream` est interruptible et la génération renvoie `ErrGenerationCanceled`.
- `extractForcedType()` : Détecte un type forcé dans la consigne de feedback via regex d'intention explicite (aligné sur `_extract_forced_type` de `llm.py`).


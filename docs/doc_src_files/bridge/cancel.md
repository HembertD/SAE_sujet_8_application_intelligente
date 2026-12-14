# Annulation des générations LLM

Fichier source associé : src/bridge/cancel.go

## Description

Ce fichier fournit le mécanisme commun qui permet d'interrompre une génération LLM en cours (message de commit, notes de version, proposition de résolution de conflit) via `BackendClient.CancelGeneration()`. Il est utilisé à l'identique par `PythonClient` (mode réel) et `MockClient` (mode démo), pour qu'un bouton « Arrêter » se comporte de la même façon dans les deux modes (issue #125).

## Fonctionnement

- Chaque génération appelle `gen.begin()` : un `context.WithCancel` est créé et sa fonction d'annulation est mémorisée. La fonction renvoyée par `begin()` (appelée via `defer`) libère le contexte à la fin de la génération.
- `CancelGeneration()` appelle `gen.cancelCurrent()` depuis un autre goroutine (celui de l'interface) : le contexte est annulé et la méthode renvoie `true`. Elle renvoie `false` s'il n'y avait aucune génération en cours.
- **Mode réel** : la commande Python est créée avec `exec.CommandContext`. Annuler le contexte tue le sous-processus, ce qui ferme sa connexion HTTP vers Ollama et arrête l'inférence côté serveur. Aucune modification du backend Python n'est nécessaire, et aucun risque pour le dépôt : une génération ne modifie jamais Git.
- **Mode mock** : l'attente simulée de `simulateGenerationStream` est interruptible (`select` sur `ctx.Done()`), l'annulation est donc immédiate.

## Points clés

- **`ErrGenerationCanceled`** : erreur renvoyée par la génération annulée. Elle enveloppe `context.Canceled`, si bien que `errors.Is(err, bridge.ErrGenerationCanceled)` et `errors.Is(err, context.Canceled)` permettent tous deux de distinguer une annulation volontaire (à afficher comme une information) d'une panne technique (timeout, Ollama injoignable, JSON invalide), qui garde son message d'origine.
- **Une génération à la fois** : l'interface n'en lance jamais deux en parallèle. Un identifiant interne évite qu'une génération terminée efface la fonction d'annulation d'une génération plus récente.
- **`WaitDelay`** : pour les commandes annulables, `cmd.WaitDelay` (2 s) garantit que `Wait` rend la main même si un sous-processus garde `stdout` ouvert après l'arrêt forcé.

## Vérification réelle

Vérifié sous Windows avec le vrai backend Python (`.venv`) face à un faux serveur Ollama qui streame des tokens de réflexion pendant 60 s : après `CancelGeneration()`, la génération rend la main immédiatement avec `ErrGenerationCanceled`, le serveur constate la déconnexion du client (`ConnectionResetError`) et aucun processus Python ne reste actif (y compris le processus enfant lancé par le `python.exe` du venv).

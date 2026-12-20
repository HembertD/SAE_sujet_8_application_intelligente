# Tests de l'Annulation des Générations

Fichier source associé : test/cli/cancel_generation_test.go

## Description

Suite de tests vérifiant `CancelGeneration()` (issue #125) sur les trois générations LLM (commit, release notes, résolution de conflit), en mode mock comme en mode réel. Le mode réel utilise le faux interpréteur Python de `fake_python_test.go` en mode « bloquant » (`fakePythonHang`) : il affiche un événement de progression puis attend 60 s, comme Python en attente de la réponse d'Ollama. Seul un arrêt forcé peut donc le terminer dans le délai des tests (5 s).

## Cas de tests couverts

1. **`TestMockCancelGenerationInterruptsEveryGeneration`** : pour chaque génération simulée, attend le premier événement de progression, annule, et vérifie le retour de `ErrGenerationCanceled` en moins d'une seconde (une génération complète dure au moins 1,2 s). Vérifie aussi que la résolution annulée n'a pas consommé le conflit simulé.
2. **`TestCancelGenerationWithoutGenerationReturnsFalse`** : `CancelGeneration` renvoie `false` sans génération en cours ou après une génération terminée, et la génération suivante fonctionne normalement.
3. **`TestBridgeClientCancelGenerationDelegates`** : le `BridgeClient` transmet l'annulation au client actif.
4. **`TestPythonCancelGenerationKillsStreamingProcess`** : en mode réel avec `--stream`, l'annulation tue le sous-processus Python bloqué pour les trois générations.
5. **`TestPythonCancelGenerationKillsBlockingProcess`** : idem sans `onProgress` (commande non streamée, `runPythonCommandContext`).
6. **`TestPythonTechnicalErrorIsNotACancellation`** : un backend qui plante (code de sortie 1) renvoie une erreur technique qui n'est **pas** reconnue comme une annulation.

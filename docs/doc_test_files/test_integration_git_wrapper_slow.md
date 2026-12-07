# Test d'intégration réel avec le wrapper Git

Fichier source associé : `test/test_integration_git_wrapper_slow.py`

## Description

Ce test vérifie que le `list[DiffFile]` réellement produit par `GitWrapper.get_staged_diff()` (module Git) est directement consommable par `generate_commit_message()` (module LLM), sans conversion manuelle entre les deux. Il génère des dépôts Git temporaires isolés via `test/e2e/repo_factory.py`.

## Ce qui est testé

- que le wrapper Git et le client LLM communiquent sans erreur de compatibilité de contrat sur 8 scénarios réels (`feat`, `fix`, `docs`, `refactor`, `test`, `chore`, `perf`, `build`) ;
- que chaque scénario produit un `CommitMessage` avec un type et un `subject` non vides.

## Stratégie de test

Avant chaque scénario, un dépôt Git temporaire est initialisé dans `tmp_path` puis ses modifications sont indexées (`git add -A`) avant lecture par `GitWrapper.get_staged_diff()`. Nécessite `GitPython` installé et un accès réseau au serveur Ollama partagé. Marqué `slow`, exclu par défaut.

## Cas importants

### Compatibilité de contrat entre deux modules

Le test ne compare pas d'égalité stricte de type : son but premier est de prouver qu'aucune erreur (attribut manquant, format inattendu) ne survient quand un vrai `DiffFile` du module Git traverse le module LLM.

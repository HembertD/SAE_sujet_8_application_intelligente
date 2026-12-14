# Prompt système de génération de commit

Fichier source associé : src/git_commit_release_notes_generator/ollama_client/prompts/commit_message_system.txt

## Description

Ce fichier contient le prompt système qui impose à l’IA de renvoyer un message de commit structuré et cohérent avec la convention Conventional Commits.

## Objectif

Le prompt sert à guider le modèle vers une sortie stable avec :

- un type de commit valide ;
- un sujet concise ;
- une structure de message compréhensible ;
- un format exploitable par le code sans ambiguïté.

## Rôle dans le flux

Il est utilisé par le module [llm.md](../llm.md) comme contexte système avant l’envoi du diff Git au modèle.

## Révision #124

Mesuré par [run_metrics.md](../../../../doc_scripts_files/run_metrics.md) avec les contrôles de [prompt_scenarios.md](../../../../doc_test_files/fixtures/prompt_scenarios.md). Consignes ajoutées :

- distinction `refactor` / `fix` : une restructuration qui change un résultat (arrondi, condition) est un `fix` ;
- `docs` pour un diff limité à la documentation (même une seule faute de frappe), `test` pour un diff limité aux tests, `ci` pour les pipelines d'intégration continue ;
- diff mixte : type du changement principal (des tests ou de la doc qui accompagnent une fonctionnalité restent un `feat`) ;
- scope en un seul mot en minuscules ;
- subject en français même si le code est commenté en anglais, au plus 72 caractères (la limite que `_validate` impose déjà : la dire au modèle évite un retry), commençant par une minuscule, sans répéter le type ;
- body en français, sans répéter le subject.

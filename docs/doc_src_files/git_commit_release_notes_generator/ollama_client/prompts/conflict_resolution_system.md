# Prompt système de résolution de conflit

Fichier source associé : src/git_commit_release_notes_generator/ollama_client/prompts/conflict_resolution_system.txt

## Description

Ce fichier contient le prompt système qui guide l'IA pour proposer une résolution à une section de conflit de merge Git, à partir des versions "ours" et "theirs" (et "base" si disponible).

## Objectif

Le prompt sert à guider le modèle vers une sortie stable avec :

- un code final qui préserve l'intention des deux côtés quand ils sont compatibles (combiner plutôt qu'écraser) ;
- un signalement explicite quand les deux côtés semblent réellement incompatibles ;
- aucun marqueur de conflit (`<<<<<<<`, `=======`, `>>>>>>>`) dans le code proposé ;
- l'usage des lignes de contexte avant/après le conflit pour comprendre le code, sans jamais les recopier dans `resolved_code` (qui remplace uniquement la section en conflit : le contexte serait sinon dupliqué) ;
- la conservation exacte de l'indentation (espaces ou tabulations) des versions `ours` et `theirs`, puisque le code est réinséré tel quel dans le fichier. Le code la rétablit de toute façon si elle est perdue (`_realign_indentation` dans `conflict_resolver.py`) ;
- une explication en français destinée à l'utilisateur, qui reste seul décisionnaire : la proposition n'est jamais appliquée automatiquement.

## Rôle dans le flux

Il est utilisé par le module [conflict_resolver.md](../conflict_resolver.md) comme contexte système avant l'envoi des deux côtés du conflit au modèle.

## Révision #124

Mesuré par [run_metrics.md](../../../../doc_scripts_files/run_metrics.md) avec les contrôles de [prompt_scenarios.md](../../../../doc_test_files/fixtures/prompt_scenarios.md). Consignes ajoutées :

- quand la version `base` est fournie, comparer chaque côté à la base pour isoler ce que chaque branche a réellement changé ;
- explication limitée à 2 à 4 phrases ;
- incompatibilité signalée explicitement avec le mot « incompatibles », repérable par l'utilisateur et par les contrôles qualité.

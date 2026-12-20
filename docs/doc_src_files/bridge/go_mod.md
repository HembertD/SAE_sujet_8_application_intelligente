# Module Go Bridge Partagé

Fichier source associé : `src/bridge/go.mod`

## Description

Ce fichier définit le module Go indépendant et partagé (`gitelligence-bridge`) utilisé conjointement par le CLI (`src/cli/`) et l'interface graphique Wails (`src/gui/`). Il isole toute la logique de pontage Go ↔ Python, les modèles de données et les notifications système afin qu'aucune interface ne dépende de l'autre.

## Responsabilités

- Déclarer le nom canonique du module Go partagé (`gitelligence-bridge`) ;
- Fixer la version minimale requise du compilateur Go (`go 1.22`) ;
- Déclarer la dépendance multi-plateforme `github.com/gen2brain/beeep` utilisée par le sous-package `notifications`.

## Rôle dans l'architecture

Module central de la couche Go : `gitelligence-cli` et `gitelligence-gui` importent tous deux `gitelligence-bridge` via `replace gitelligence-bridge => ../bridge`.

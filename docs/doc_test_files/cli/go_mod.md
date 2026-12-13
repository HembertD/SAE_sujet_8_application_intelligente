# Module Go de Test

Fichier source associé : test/cli/go.mod

## Description

Ce fichier définit le module Go secondaire (`gitelligence-cli-test`) utilisé pour exécuter les tests unitaires et d'intégration du front-end Go depuis le dossier `test/`.

## Responsabilités

- Isoler l'environnement de test Go dans le dossier `test/` conformément à l'architecture du projet.
- Référencer les modules principaux `gitelligence-bridge` et `gitelligence-cli` via les directives `replace gitelligence-bridge => ../../src/bridge` et `replace gitelligence-cli => ../../src/cli`.

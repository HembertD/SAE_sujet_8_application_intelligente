# Module Go CLI

Fichier source associé : src/cli/go.mod

## Description

Ce fichier définit le module Go standard (`gitelligence-cli`) utilisé pour compiler l'interface terminal (TUI / CLI) de l'application.

## Responsabilités

- déclarer le nom canonique du module Go (`gitelligence-cli`) ;
- fixer la version minimale requise du compilateur Go (`go 1.22`) ;
- référencer le module partagé `gitelligence-bridge` via la directive `replace gitelligence-bridge => ../bridge` pour le pontage Go ↔ Python, les modèles et les notifications.

## Points clés

- **Découplage propre** : l'interface TUI utilise uniquement la bibliothèque standard Go et le module partagé `gitelligence-bridge`, sans aucune dépendance croisée avec `src/gui/` ;
- compilation instantanée et portabilité native sur tout environnement Linux / macOS / Windows.

## Rôle dans l’architecture

Point d'ancrage pour le gestionnaire de paquets et l'outil de build Go (`go build`, `go run`).

# Module Go de l'interface graphique (`src/gui/go.mod`)

Fichier source associé : `src/gui/go.mod`

## Description

Définit le module Go indépendant `sae-git-gui` chargé d'orchestrer l'interface graphique Wails v2 de **Gitelligence**.

## Dépendances principales

- `sae-git-bridge` (directive `replace sae-git-bridge => ../bridge`) : réutilise intégralement le pont partagé Go ↔ Python sans aucune duplication de logique métier.
- `github.com/wailsapp/wails/v2` : framework de fenêtre desktop native (WebKitGTK 4.1 sous Linux, WebView2 sous Windows, WebKit sous macOS).

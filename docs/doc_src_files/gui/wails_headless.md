# Stub Headless pour CI (`src/gui/wails_headless.go`)

Fichier source associé : `src/gui/wails_headless.go`

## Description

Implémentation alternative compilée avec `-tags headless` (`//go:build headless`), permettant de compiler le binaire `gitelligence-gui` et d'exécuter les tests E2E `--serve` sans aucune dépendance système GTK / WebKitGTK.

## Fonctions

- `browseDirectoryDialog()` : retourne une erreur explicite indiquant l'indisponibilité du sélecteur natif en mode headless.
- `emitWailsEvent(eventName, data)` : no-op (la diffusion temps réel passe par SSE sur `/api/events`).
- `runDesktopApp(...)` : retourne une erreur orientant vers le drapeau `--serve 127.0.0.1:0`.

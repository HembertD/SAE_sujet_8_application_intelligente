# Tests unitaires Desktop Wails (`src/gui/wails_desktop_test.go`)

Fichier source associé : `src/gui/wails_desktop_test.go`

## Description

Tests unitaires Go compilés hors tag `headless` (`//go:build !headless`) couvrant l'installation de l'entrée `.desktop` Linux/Wayland et les gardes hors contexte fenêtre Wails.

## Cas couverts

- `TestDesktopEntryAndWailsDialogGuards` :
  - `ensureLinuxDesktopEntry` : retour anticipé sur icône vide, création de l'icône `hicolor/512x512/apps/gitelligence-gui.png` et du fichier `applications/git-gui.desktop` dans `XDG_DATA_HOME`, idempotence au second appel, et repli sur `$HOME/.local/share`.
  - `browseDirectoryDialog` et `emitWailsEvent` hors fenêtre Wails active.

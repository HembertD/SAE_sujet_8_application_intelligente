# Runtime Desktop Wails v2 (`src/gui/wails_desktop.go`)

Fichier source associé : `src/gui/wails_desktop.go`

## Description

Implémentation compilée par défaut (`//go:build !headless`) reliant `App` au runtime natif Wails v2 (WebKitGTK 4.1 sous Linux).

## Fonctions

- `browseDirectoryDialog()` : ouvre le sélecteur natif de dossier via `wailsRuntime.OpenDirectoryDialog` avec garde sur l'initialisation du contexte Wails et protection `recover()`.
- `emitWailsEvent(eventName, data)` : émet les événements temps réel (notamment `generation:progress`) vers la WebView via `wailsRuntime.EventsEmit`.
- `ensureLinuxDesktopEntry(iconBytes)` : installe automatiquement l'icône PNG et `~/.local/share/applications/git-gui.desktop` dans le répertoire utilisateur XDG afin que les compositeurs Wayland (KDE Plasma, GNOME) affichent le logo Gitelligence dans la barre des tâches.
- `runDesktopApp(app, embeddedAssets, devMode)` : enregistre l'entrée desktop Linux/Wayland puis configure et démarre la fenêtre native Wails en mode maximisé (`WindowStartState: options.Maximised`, min `980x680`, thème sombre `#090D16`, icône unique embarquée `frontend/public/appicon.png` partagée entre la barre des tâches et la sidebar, inspecteur WebView activé en `--dev`).

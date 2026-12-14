# `src/cli/ui/terminal.go`

Gestion multiplateforme du terminal interactif pour le TUI Go (complétée par les fichiers de compilation conditionnelle `terminal_linux.go`, `terminal_darwin.go` et `terminal_other.go`).

## Rôle

- Détecter dynamiquement les dimensions du terminal (`TerminalSize`, `LayoutWidth` bornée entre `MinLayoutWidth=72` et `MaxLayoutWidth=108`, ou `DefaultLayoutWidth=84` hors TTY).
- Basculer l'entrée standard en mode brut (`EnterRawMode`) directement via syscalls `golang.org/x/sys/unix` (`TIOCGWINSZ`, `TCGETS`/`TCSETS` sur Linux, `TIOCGETA`/`TIOCSETA` sur macOS/BSD) sans lancer de sous-processus `stty`.
- Garantir la restauration du terminal (`RestoreTerminal`) en fin de composant et dans le gestionnaire de signaux OS (`SIGINT`, `SIGTERM`).

## Fonctions principales

| Symbole | Description |
| :--- | :--- |
| `IsInteractiveStdin() bool` | Indique si `os.Stdin` est un terminal interactif (TTY). |
| `IsInteractiveStdout() bool` | Indique si `os.Stdout` est un terminal interactif (TTY). |
| `TerminalSize() (int, int)` | Retourne la largeur et la hauteur courantes du terminal. |
| `LayoutWidth() int` | Calcule la largeur optimale des cartes et menus TUI. |
| `EnterRawMode() (func(), error)` | Active le mode touche-par-touche et renvoie une fonction de restauration idempotente. |
| `RestoreTerminal()` | Restaure immédiatement l'état du terminal et réaffiche le curseur. |

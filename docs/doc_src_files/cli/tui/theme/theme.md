# `src/cli/tui/theme/theme.go`

Palette TrueColor **Antigravity Cobalt** et générateur de feuilles de styles Lipgloss (`Styles`) partagé dans toute l'application.

## Thème actif

- `antigravity` (*Antigravity Cobalt*) : fond spatial (`#090A0F`), surface (`#11131C`), bleu électrique (`#60A5FA`), violet nébuleuse (`#A78BFA`) et jetons dédiés aux diffs.

## Fonctions & helpers

- `Registry()`, `Default()`, `ByID(id string)`, `Next(id string)` (retournent toutes la palette `antigravity`).
- `NewStyles(t Theme) Styles` : construit les styles de panneaux, boutons, badges, interrupteurs (`ToggleSwitch`), diffs et dégradés (`Wordmark`, `Pill`, `KeyHint`, `KVRow`, `StatusDot`).

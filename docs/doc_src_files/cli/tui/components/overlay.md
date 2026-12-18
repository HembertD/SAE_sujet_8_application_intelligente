# `src/cli/tui/components/overlay.go`

Compositeur ANSI centré pour superposer des modales flottantes (palette de commandes, aide, confirmations, éditeur `.env`) par-dessus la vue active.

## Fonctionnement

- `CompositeOverlay(base, overlay string, width, height int) string` : utilise `github.com/charmbracelet/x/ansi` (`ansi.Strip`, `ansi.Cut`, `ansi.Truncate`, `ansi.StringWidth`) pour atténuer l'arrière-plan (`Faint`) tout en conservant sa géométrie exacte de part et d'autre de la modale centrée.

# `src/cli/tui/core/stream.go`

Adaptateur générique de flux asynchrones (`StreamSub[T any]`) reliant les appels bloquants avec callback de progression (`GenerationProgress`) à la boucle d'événements Bubble Tea via `context.Context`.

## Symboles principaux

- `StreamEvent[T any]` : transporte l'identifiant du flux (`StreamID`), la valeur émise et l'état de clôture/annulation (`Closed`, `Canceled`).
- `NewStreamSub[T any](parent context.Context, id uint64, bufSize int) *StreamSub[T]` : crée une souscription annulable avec canal borné non-bloquant.
- `Start(worker) tea.Cmd`, `Next() tea.Cmd`, `Cancel()` : démarre l'inférence en goroutine, enchaîne la lecture des événements de progression et permet l'interruption immédiate par `Esc`.

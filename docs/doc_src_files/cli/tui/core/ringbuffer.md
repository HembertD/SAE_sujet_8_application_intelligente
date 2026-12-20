# `src/cli/tui/core/ringbuffer.go`

Tampon circulaire générique à capacité fixe (`RingBuffer[T any]`) pour la télémétrie temps réel du TUI.

## Symboles principaux

- `NewRingBuffer[T any](capacity int) *RingBuffer[T]` : alloue un tampon borné.
- `Push(v T)` : insère une nouvelle mesure (ex. débit `tokens/s`) en écrasant la plus ancienne lorsque le tampon est plein.
- `Values() []T`, `Len() int`, `Clear()` : restitution chronologique des échantillons et réinitialisation sans réallocation.

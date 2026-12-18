# `test/cli/tui_core_test.go`

Tests unitaires du noyau générique Go, de la palette Antigravity et des composants TUI avancés.

## Scénarios couverts

- **`TestFuzzyMatchGenericScoringAndHighlights`** : scoring pondéré, correspondances non-contiguës et indices de runes pour `core.FuzzyMatch[T]`.
- **`TestRingBufferFixedCapacity`** : insertion circulaire, lecture chronologique et `Clear` sur `core.RingBuffer[float64]`.
- **`TestStreamSubCancellationAndEvents`** : émission d'événements et annulation par `context.Context` sur `core.StreamSub[int]`.
- **`TestThemeRegistryAndCycles`** : palette unique `antigravity`, `Default`, `ByID` et `Next`.
- **`TestComponentsOverlayDiffSparklineMarkdownAndPalette`** : `CompositeOverlay`, `RenderUnifiedDiff`, `RenderTelemetryPanel`, `RenderMarkdown`, `PaletteModel`, `RenderConflictFile` et `RenderConflictProposal`.

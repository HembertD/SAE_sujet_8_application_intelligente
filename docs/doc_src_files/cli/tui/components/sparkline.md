# `src/cli/tui/components/sparkline.go`

Composants de télémétrie temps réel pour le suivi d'inférence LLM.

## Symboles principaux

- `RenderSparkline(samples []float64, width int, st theme.Styles) string` : courbe Unicode (`▁▂▃▄▅▆▇█`) alimentée par `core.RingBuffer[float64]`.
- `RenderPipelineBar(activePhase string, st theme.Styles) string` : frise d'étapes (`Contexte › Réflexion › Génération › Validation`).
- `RenderProgressBar(tick, width int, phase string, st theme.Styles) string` : barre de balayage animée selon la phase active.
- `RenderTelemetryPanel(...)` : panneau complet affichant durée (compteur `elapsed` temps réel conservé lorsqu'il est `> 0`, avec fallback sur `prog.ElapsedMs` uniquement si `elapsed <= 0`, évitant tout gel pendant le chargement du contexte — #149), phase, tokens, débit `tok/s` avec sparkline et indication d'annulation `Esc`.

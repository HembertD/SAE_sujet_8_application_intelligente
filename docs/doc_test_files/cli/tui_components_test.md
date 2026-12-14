# `test/cli/tui_components_test.go`

Tests unitaires dédiés aux nouveaux composants du moteur TUI et du Design System (`src/cli/ui/`).

## Couverture

- **`TestVisualLenAndTruncateVisualUnicodeAndEmojis`** : calcul exact de la largeur visuelle en colonnes (ANSI, emojis double-largeur, sélecteur `U+FE0F`) et troncature sécurisée.
- **`TestRenderMarkdownLinesFormatting`** : rendu des titres H1–H3, listes à puces/numérotées, gras, code inline, liens, citations et blocs de code.
- **`TestApplyConfirmKeysAndTextMode`** : navigation clavier du composant `Confirm` (`←/→`, `Tab`, `o`/`n`, `Entrée`, `Échap`, `Ctrl+C`) et repli texte.
- **`TestMenuSelectorWithSeparatorsAndBadges`** : saut automatique des séparateurs de section lors de la navigation et rendu des badges alignés à droite.
- **`TestFilterCommitsSearch`** : filtrage insensible à la casse des commits par SHA, tag, message et auteur.
- **`TestThemeAndDashboardPrimitives`** : validation de `PrintAppHeader`, `PrintStepBar`, `PrintSectionedCard`, `RenderDiffBar`, `RenderFooterBar`, `BrandGradient`, `LayoutWidth` et `TerminalSize`.

# Tests du Panneau de Progression Temps Réel Go

Fichier source associé : test/cli/progress_test.go

## Description

Suite de tests unitaires vérifiant le rendu du panneau de progression temps réel, le formatage des durées, l'alignement des largeurs et la sûreté concurrentielle de `LiveProgress`.

## Cas de tests couverts

1. **`TestRenderProgressLinesFormattingAndWidth`** : vérifie que `RenderProgressLines` produit 5 lignes strictement alignées à 72 colonnes, affiche `~` uniquement lorsque `PromptEstimated=true`, restitue les phases (`thinking`, `generating`, `vision`) et tronque les chemins longs sans déborder.
2. **`TestFormatDurationHelpers`** : vérifie `FormatDurationSeconds` et `FormatDurationMs` sur les plages `< 1s`, `< 60s` et `>= 60s`.
3. **`TestFormatGenerationMetricsLines`** : vérifie le formatage des métriques finales (`FormatGenerationMetricsLines`) et le respect de la largeur interne (`<= 68` colonnes).
4. **`TestLiveProgressStartUpdateStop`** : valide le cycle de vie complet (`Start`, `Update` en rafale, double `Stop` idempotent et `Update` post-arrêt sans blocage ni panic).
5. **`TestShimmerGradientPreservesVisualTextAndTrueColor`** : vérifie que `ShimmerGradient` conserve intact le texte visible tout en injectant des séquences TrueColor RGB adaptées à la phase.
6. **`TestWaveBarDisappearsSymmetricallyOnBothSides`** : vérifie que la barre d'activité animée sort et disparaît symétriquement des deux côtés (`[░░░░░░░░░░░░░░]`) aux demi-tours gauche et droit.

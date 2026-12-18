# `src/cli/ui/theme.go`

Primitives visuelles du Design System TrueColor 24-bit de Gitelligence.

## Rôle

Centraliser les composants réutilisables qui assurent la cohérence visuelle de tous les écrans du CLI : pastilles d'état, badges, fil d'Ariane, barre de progression d'étapes, barres de diff proportionnelles et barre de raccourcis clavier.

## Composants exportés

| Symbole | Description |
| :--- | :--- |
| `Pill(label, color string) string` | Formate un badge discret sur fond subtil (`BgBadge`). |
| `StatusPill(label string, active bool) string` | Affiche une pastille `● Actif` (vert) ou `○ Désactivé` (discret). |
| `Breadcrumb(parts ...string) string` | Formate un fil d'Ariane (`Accueil › Configuration`). |
| `PrintStepBar(steps []string, activeIndex int)` | Affiche une barre d'étapes numérotées (`①`, `②`, `③`, `④`) avec validation `✔`. |
| `RenderFooterBar(hints []KeyHint) string` | Affiche une ligne homogène de raccourcis clavier. |
| `RenderDiffBar(added, removed, barWidth int) string` | Dessine une mini-barre proportionnelle `+`/`-` (`▰`). |
| `CommitTypeColor(commitType string) string` | Retourne la couleur sémantique d'un type Conventional Commits. |
| `CardSection` / `KVRow` | Structures de données pour les tableaux de bord multi-sections (`PrintSectionedCard`). |

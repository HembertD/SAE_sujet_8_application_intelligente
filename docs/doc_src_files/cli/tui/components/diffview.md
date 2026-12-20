# `src/cli/tui/components/diffview.go`

Parseur et visionneuse de diff unifié colorée (`RenderUnifiedDiff`) et mini-barres proportionnelles (`RenderDiffMiniBar`).

## Fonctionnalités

- Parse les en-têtes `@@ -a,b +c,d @@` pour calculer et afficher les numéros de lignes ancienne/nouvelle.
- Applique les jetons TrueColor du thème actif (`DiffAddFg`/`DiffAddBg` pour `+`, `DiffDelFg`/`DiffDelBg` pour `-`).
- Gère les fichiers binaires/médias et affiche le badge `SECRETS MASQUÉS` lorsque le backend signale un assainissement.

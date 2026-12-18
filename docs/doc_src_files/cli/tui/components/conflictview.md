# `src/cli/tui/components/conflictview.go`

Visionneuse de conflits Git inspirée de l'éditeur de fusion **VS Code** (`RenderConflictFile` et `RenderConflictProposal`).

## Fonctionnalités

- **`RenderConflictFile(filePath, content string, width int, st theme.Styles) string`** :
  - Parse les marqueurs `<<<<<<<`, `|||||||`, `=======`, `>>>>>>>` avec numéros de lignes.
  - Met en valeur les blocs **Current Change** (Ma version) en vert, **Base commune** (`diff3`) en ambre et **Incoming Change** (Version entrante) en bleu cobalt.
  - Replie les longues zones hors conflit (`⋮ N ligne(s) identique(s) masquée(s)`) au-delà de 120 lignes.
- **`RenderConflictProposal(proposal *models.ConflictResolution, width int, st theme.Styles) string`** :
  - Formate la proposition IA section par section dans la même grammaire visuelle VS Code.

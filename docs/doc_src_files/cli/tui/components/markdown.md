# `src/cli/tui/components/markdown.go`

Moteur de rendu Markdown typographique épuré pour les Release Notes, aligné sur les couleurs du thème actif.

## Éléments pris en charge

- Titres `#`, `##`, `###` avec filets horizontaux et glyphes géométriques (`◆`, `▸`, `›`).
- Listes imbriquées (`▸` / `◦`), citations (`▎`), séparateurs horizontaux (`─`), blocs de code encadrés (`┌─ lang` / `│` / `└─`).
- Mise en forme en ligne : gras `**...**`, code `` `...` `` et liens `[texte](url)`.

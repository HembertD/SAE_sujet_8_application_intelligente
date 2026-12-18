# `src/cli/ui/markdown.go`

Moteur léger de rendu Markdown stylisé pour le terminal.

## Rôle

Transformer le Markdown généré par le LLM (notamment les Release Notes) en lignes lisibles et colorées dans le terminal tout en respectant la largeur dynamique `LayoutWidth()`.

## Éléments pris en charge

- Titres `#` (H1), `##` (H2) et `###` (H3) avec couleurs dédiées et soulignements.
- Listes à puces imbriquées (`•` / `◦`) et listes numérotées avec retour à la ligne aligné.
- Mise en forme inline : gras (`**...**`), code inline (`` `...` ``), liens `[texte](url)`.
- Citations (`>`), blocs de code clôturés (```` ``` ````) et règles horizontales (`---`).

## Fonction exportée

- `RenderMarkdownLines(md string, maxWidth int) []string`

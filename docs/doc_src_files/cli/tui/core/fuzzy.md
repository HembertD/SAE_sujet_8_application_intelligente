# `src/cli/tui/core/fuzzy.go`

Moteur générique de recherche floue (`FuzzyMatch[T any]`) utilisé par la palette de commandes (`Ctrl+K`), l'explorateur de commits des Release Notes et le sélecteur de modèles Ollama.

## Symboles principaux

- `ScoredItem[T any]` : associe l'élément générique `Item` à son `Score` et aux indices de runes correspondants (`MatchedIndexes`) pour le surlignage typographique.
- `FuzzyMatch[T any](query string, items []T, keyFn func(T) string) []ScoredItem[T]` : pondère les caractères consécutifs, débuts de mots (espace, séparateurs, *camelCase*), préfixes et correspondances exactes.

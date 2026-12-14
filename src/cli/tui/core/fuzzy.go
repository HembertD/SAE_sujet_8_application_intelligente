package core

import (
	"sort"
	"strings"
	"unicode"
)

// ScoredItem associe un élément générique à son score de correspondance floue
// et aux indices de runes correspondants dans la clé testée.
type ScoredItem[T any] struct {
	Item           T
	Key            string
	Score          int
	MatchedIndexes []int
}

// FuzzyMatch filtre et trie une tranche générique d'éléments par pertinence
// vis-à-vis de la requête (correspondance par sous-séquence pondérée).
// Si query est vide, tous les éléments sont retournés dans leur ordre initial.
func FuzzyMatch[T any](query string, items []T, keyFn func(T) string) []ScoredItem[T] {
	trimmed := strings.TrimSpace(query)
	if trimmed == "" {
		out := make([]ScoredItem[T], len(items))
		for i, item := range items {
			out[i] = ScoredItem[T]{
				Item: item,
				Key:  keyFn(item),
			}
		}
		return out
	}

	qRunes := []rune(strings.ToLower(trimmed))
	type indexedScore struct {
		scored ScoredItem[T]
		orig   int
	}
	var matches []indexedScore

	for idx, item := range items {
		key := keyFn(item)
		score, positions, ok := scoreSubsequence(qRunes, key)
		if !ok {
			continue
		}
		matches = append(matches, indexedScore{
			scored: ScoredItem[T]{
				Item:           item,
				Key:            key,
				Score:          score,
				MatchedIndexes: positions,
			},
			orig: idx,
		})
	}

	sort.SliceStable(matches, func(i, j int) bool {
		if matches[i].scored.Score != matches[j].scored.Score {
			return matches[i].scored.Score > matches[j].scored.Score
		}
		li := len([]rune(matches[i].scored.Key))
		lj := len([]rune(matches[j].scored.Key))
		if li != lj {
			return li < lj
		}
		return matches[i].orig < matches[j].orig
	})

	out := make([]ScoredItem[T], len(matches))
	for i, m := range matches {
		out[i] = m.scored
	}
	return out
}

func scoreSubsequence(qRunes []rune, target string) (int, []int, bool) {
	tRunes := []rune(target)
	tLower := []rune(strings.ToLower(target))

	positions := make([]int, 0, len(qRunes))
	qi := 0
	score := 0
	consecutive := 0

	for ti := 0; ti < len(tLower) && qi < len(qRunes); ti++ {
		if tLower[ti] == qRunes[qi] {
			positions = append(positions, ti)

			// Bonus de base par rune trouvée
			score += 10

			// Bonus fort pour les caractères consécutifs
			if len(positions) > 1 && positions[len(positions)-2] == ti-1 {
				consecutive++
				score += 18 + consecutive*6
			} else {
				consecutive = 0
			}

			// Bonus pour correspondance en tout début de chaîne
			if ti == 0 {
				score += 24
			} else if isBoundary(tRunes[ti-1], tRunes[ti]) {
				// Bonus début de mot (espace, séparateur, camelCase)
				score += 16
			}

			// Légère pénalité sur l'éloignement depuis le début
			score -= ti / 4
			qi++
		}
	}

	if qi < len(qRunes) {
		return 0, nil, false
	}

	// Bonus si la sous-chaîne exacte apparaît telle quelle
	if strings.Contains(strings.ToLower(target), string(qRunes)) {
		score += 30
	}

	return score, positions, true
}

func isBoundary(prev, curr rune) bool {
	if unicode.IsUpper(curr) && unicode.IsLower(prev) {
		return true
	}
	switch prev {
	case ' ', '-', '_', '/', '.', ':', '(', '[':
		return true
	}
	return false
}

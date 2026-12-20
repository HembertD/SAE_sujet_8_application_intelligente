package bridge

import (
	"context"
	"fmt"
	"sync"
)

// ErrGenerationCanceled est renvoyée quand l'utilisateur interrompt une
// génération LLM via CancelGeneration. Elle enveloppe context.Canceled :
// errors.Is(err, ErrGenerationCanceled) et errors.Is(err, context.Canceled)
// permettent tous deux de distinguer une annulation volontaire d'une panne
// technique (timeout, Ollama injoignable, JSON invalide...).
var ErrGenerationCanceled = fmt.Errorf("génération annulée par l'utilisateur : %w", context.Canceled)

// generationCanceller garde la fonction d'annulation de la génération en cours.
// PythonClient et MockClient l'embarquent tous les deux, pour que
// CancelGeneration se comporte de la même façon en mode réel et en mode mock.
//
// Une seule génération est suivie à la fois (l'interface n'en lance jamais
// deux en parallèle). L'identifiant évite qu'une génération déjà terminée
// efface la fonction d'annulation d'une génération plus récente.
type generationCanceller struct {
	mu     sync.Mutex
	cancel context.CancelFunc
	id     uint64
}

// begin crée le contexte d'une nouvelle génération. La fonction renvoyée doit
// être appelée (via defer) à la fin de la génération pour libérer le contexte.
func (g *generationCanceller) begin() (context.Context, func()) {
	ctx, cancel := context.WithCancel(context.Background())
	g.mu.Lock()
	g.id++
	id := g.id
	g.cancel = cancel
	g.mu.Unlock()

	return ctx, func() {
		cancel()
		g.mu.Lock()
		if g.id == id {
			g.cancel = nil
		}
		g.mu.Unlock()
	}
}

// cancelCurrent annule la génération en cours. Elle renvoie false s'il n'y
// avait rien à annuler (aucune génération lancée ou déjà terminée).
func (g *generationCanceller) cancelCurrent() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.cancel == nil {
		return false
	}
	g.cancel()
	g.cancel = nil
	return true
}

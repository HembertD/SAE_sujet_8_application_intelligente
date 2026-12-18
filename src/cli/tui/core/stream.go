package core

import (
	"context"
	"sync"

	tea "github.com/charmbracelet/bubbletea"
)

// StreamEvent transporte un événement émis par une source asynchrone ou la fin du flux.
type StreamEvent[T any] struct {
	StreamID uint64
	Value    T
	Closed   bool
	Canceled bool
}

// StreamSub adapte un producteur bloquant basé sur callback et contexte
// en flux non-bloquant de commandes Bubble Tea annulables via Esc.
type StreamSub[T any] struct {
	id     uint64
	ctx    context.Context
	cancel context.CancelFunc
	ch     chan T
	mu     sync.Mutex
	closed bool
}

// NewStreamSub prépare une souscription annulable avec tampon borné.
func NewStreamSub[T any](parent context.Context, id uint64, bufSize int) *StreamSub[T] {
	if parent == nil {
		parent = context.Background()
	}
	if bufSize <= 0 {
		bufSize = 32
	}
	ctx, cancel := context.WithCancel(parent)
	return &StreamSub[T]{
		id:     id,
		ctx:    ctx,
		cancel: cancel,
		ch:     make(chan T, bufSize),
	}
}

// ID retourne l'identifiant unique de ce flux pour filtrer les événements périmés.
func (s *StreamSub[T]) ID() uint64 {
	if s == nil {
		return 0
	}
	return s.id
}

// Context expose le contexte d'annulation du flux.
func (s *StreamSub[T]) Context() context.Context {
	if s == nil {
		return context.Background()
	}
	return s.ctx
}

// Emit pousse un événement dans le flux de manière non-bloquante (ignore si annulé ou fermé).
func (s *StreamSub[T]) Emit(v T) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.ctx.Err() != nil {
		return
	}
	select {
	case s.ch <- v:
	default:
		// Évite de bloquer le producteur si l'UI consomme moins vite : évince l'ancien si possible.
		select {
		case <-s.ch:
		default:
		}
		select {
		case s.ch <- v:
		default:
		}
	}
}

// Close ferme proprement le canal du flux.
func (s *StreamSub[T]) Close() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.closed {
		s.closed = true
		close(s.ch)
	}
}

// Cancel interrompt le flux et déclenche l'annulation du contexte associé.
func (s *StreamSub[T]) Cancel() {
	if s == nil {
		return
	}
	s.cancel()
}

// IsCanceled indique si le flux a été annulé par l'utilisateur ou le parent.
func (s *StreamSub[T]) IsCanceled() bool {
	if s == nil {
		return false
	}
	return s.ctx.Err() != nil
}

// Start lance la fonction productrice dans une goroutine et retourne la paire de commandes
// Bubble Tea (exécution + première écoute du flux).
func (s *StreamSub[T]) Start(worker func(ctx context.Context, emit func(T)) tea.Msg) tea.Cmd {
	runCmd := func() tea.Msg {
		defer s.Close()
		msg := worker(s.ctx, s.Emit)
		if s.ctx.Err() != nil {
			return nil
		}
		return msg
	}
	return tea.Batch(runCmd, s.Next())
}

// Next retourne une tea.Cmd attendant le prochain événement du flux ou sa clôture/annulation.
func (s *StreamSub[T]) Next() tea.Cmd {
	if s == nil {
		return nil
	}
	return func() tea.Msg {
		select {
		case <-s.ctx.Done():
			return StreamEvent[T]{StreamID: s.id, Closed: true, Canceled: true}
		case val, ok := <-s.ch:
			if !ok {
				return StreamEvent[T]{StreamID: s.id, Closed: true}
			}
			return StreamEvent[T]{StreamID: s.id, Value: val}
		}
	}
}

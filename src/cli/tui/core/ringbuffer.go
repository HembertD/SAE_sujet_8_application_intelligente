package core

// RingBuffer implémente un tampon circulaire générique de capacité fixe.
// Idéal pour conserver les N dernières mesures de télémétrie (tokens/s) ou journaux.
type RingBuffer[T any] struct {
	data []T
	cap  int
	head int
	size int
}

// NewRingBuffer crée un tampon circulaire capable de contenir au plus capacity éléments.
func NewRingBuffer[T any](capacity int) *RingBuffer[T] {
	if capacity <= 0 {
		capacity = 1
	}
	return &RingBuffer[T]{
		data: make([]T, capacity),
		cap:  capacity,
	}
}

// Push insère un nouvel élément en écrasant le plus ancien si le tampon est plein.
func (r *RingBuffer[T]) Push(v T) {
	if r == nil || r.cap <= 0 {
		return
	}
	r.data[r.head] = v
	r.head = (r.head + 1) % r.cap
	if r.size < r.cap {
		r.size++
	}
}

// Values renvoie les éléments du plus ancien au plus récent.
func (r *RingBuffer[T]) Values() []T {
	if r == nil || r.size == 0 {
		return nil
	}
	out := make([]T, r.size)
	start := (r.head - r.size + r.cap) % r.cap
	for i := 0; i < r.size; i++ {
		out[i] = r.data[(start+i)%r.cap]
	}
	return out
}

// Len retourne le nombre d'éléments actuellement stockés.
func (r *RingBuffer[T]) Len() int {
	if r == nil {
		return 0
	}
	return r.size
}

// Clear réinitialise le tampon sans libérer l'allocation sous-jacente.
func (r *RingBuffer[T]) Clear() {
	if r == nil {
		return
	}
	var zero T
	for i := range r.data {
		r.data[i] = zero
	}
	r.head = 0
	r.size = 0
}

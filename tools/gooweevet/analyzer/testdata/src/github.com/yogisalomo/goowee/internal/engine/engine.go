// Package engine is a stub of goowee/internal/engine for the analyzer's tests:
// the real Signal lives there, and core aliases it.
package engine

type Signal[T any] struct{ v T }

func NewSignal[T any](v T) *Signal[T]        { return &Signal[T]{v: v} }
func (s *Signal[T]) Get() T                  { return s.v }
func (s *Signal[T]) Peek() T                 { return s.v }
func (s *Signal[T]) Set(v T)                 { s.v = v }
func (s *Signal[T]) Subscribe(func()) func() { return func() {} }

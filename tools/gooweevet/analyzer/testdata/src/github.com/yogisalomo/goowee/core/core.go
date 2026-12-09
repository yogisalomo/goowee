// Package core is a stub of goowee/core for the analyzer's tests. As in the
// real package, Signal is an alias of the engine's type.
package core

import "github.com/yogisalomo/goowee/internal/engine"

type Node interface{}
type Item interface{}
type SignalAccessor interface{ Subscribe(func()) func() }

type Signal[T any] = engine.Signal[T]

func NewSignal[T any](v T) *Signal[T]                              { return engine.NewSignal(v) }
func Computed[T any](deps []SignalAccessor, f func() T) *Signal[T] { return engine.NewSignal(f()) }
func Deps(d ...SignalAccessor) []SignalAccessor                    { return d }
func Component(name string, render func() Node) Node               { return render() }
func Schedule(fn func())                                           { fn() }

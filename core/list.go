package core

import "github.com/yogisalomo/goowee/internal/engine"

// List is a keyed list that records what changed: an append, an update of one
// item, a removal or a move. h.ForList applies each change to the rows it
// rendered (mounting one row, setting one row's item, removing or moving one
// row) instead of comparing the whole list again, as h.For does with a
// *Signal[[]T].
//
//	todos := core.NewList(func(t Todo) int { return t.ID })
//	todos.Append(Todo{ID: 1, Text: "milk"})
//	todos.Update(1, func(t *Todo) { t.Done = true })
//	todos.Remove(1)
//
// Methods: Append, Insert, Update, Remove, Move and Set change the list; Get,
// Index, Items, Len and Key read it; Changes and Version report the recorded
// changes. A List is a SignalAccessor: a Computed or a binding that lists it
// as a dependency follows every change. The slice Items returns is the list's
// own: read it, don't keep or modify it.
type List[K comparable, T any] = engine.List[K, T]

// NewList creates a list whose items are told apart by key.
func NewList[K comparable, T any](key func(T) K, items ...T) *List[K, T] {
	return engine.NewList(key, items...)
}

// ListOp is one change a List recorded. Indexes are positions in the list as
// it was just before the change.
type ListOp[K comparable, T any] = engine.ListOp[K, T]

// ListOpKind is what a ListOp did.
type ListOpKind = engine.ListOpKind

const (
	ListInsert  = engine.ListInsert  // Item inserted at Index
	ListUpdate  = engine.ListUpdate  // the item at Index replaced by Item
	ListRemove  = engine.ListRemove  // the item at Index removed
	ListMove    = engine.ListMove    // the item at Index moved to To
	ListReplace = engine.ListReplace // the whole list replaced (Set)
)

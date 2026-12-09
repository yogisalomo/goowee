package core

import "github.com/yogisalomo/goowee/internal/engine"

// Signal is a reactive value. Bindings, scopes, Computeds, hooks.Watch and
// hooks.UseEffect that depend on it update when it changes.
//
// Methods:
//   - Get returns the value. Inside a Computed it is always up to date.
//   - Set stores a value and notifies subscribers, unless it equals the
//     current one. Equality is == for comparable types (a pointer is compared,
//     not what it points to); slices, maps and funcs always count as changed.
//     Inside Batch the notification waits for the batch to end.
//   - Update(fn) is Set(fn(current)).
//   - Peek reads like Get, but dev mode never counts it as a dependency read:
//     use it for an intentional snapshot.
//   - WithEquals(eq) replaces the equality test; Named(name) labels the signal
//     in dev mode's inspector. Both return the signal, for chaining.
//   - Subscribe(fn) runs fn after each change and returns a function that
//     removes it.
//
// For example:
//
//	cart := core.NewSignal([]Item(nil)).Named("cart")
//
// Signals belong to the render loop: from another goroutine, change them
// inside Schedule.
type Signal[T any] = engine.Signal[T]

// SignalAccessor is any signal, whatever its type: what Computed, Deps and the
// hooks take as a dependency. *Signal[T] and *List[K, T] implement it.
type SignalAccessor = engine.SignalAccessor

// NewSignal creates a signal holding v.
func NewSignal[T any](v T) *Signal[T] { return engine.NewSignal(v) }

// Computed returns a read-only signal derived from deps by compute. It is
// lazy:
//
//   - While something observes it (a binding, a scope, Watch, another observed
//     Computed), it subscribes to deps and pushes changes to its observers.
//   - With no observers it holds no subscriptions at all, so there is nothing
//     to leak or dispose, and Get recomputes on demand when a dep has changed.
//
// So a Computed created in a render (h.Textf does this) lives exactly as long
// as the node bound to it, and one created during SSR never subscribes to the
// (possibly package-level) signals it reads.
func Computed[T any](deps []SignalAccessor, compute func() T) *Signal[T] {
	return engine.Computed(deps, compute)
}

// Derive returns a read-only signal of fn(dep.Get()). It is a thin wrapper
// over Computed: the dependency is still explicit, but it is named once, next
// to the read, so the two cannot drift apart.
//
//	name := core.Derive(user, func(u User) string { return u.Name })
func Derive[T, R any](dep *Signal[T], fn func(T) R) *Signal[R] {
	return engine.Derive(dep, fn)
}

// Derive2 is Derive for two dependencies. For three or more, use Computed with
// Deps.
//
//	full := core.Derive2(first, last, func(f, l string) string { return f + " " + l })
func Derive2[T1, T2, R any](a *Signal[T1], b *Signal[T2], fn func(T1, T2) R) *Signal[R] {
	return engine.Derive2(a, b, fn)
}

// Deps is a readable spelling of the []SignalAccessor slice passed to
// Computed, hooks.UseEffect, hooks.Watch and the reactive helpers.
//
//	hooks.UseEffect(core.Deps(a, b), func() func() { … })
func Deps(deps ...SignalAccessor) []SignalAccessor { return deps }

// Batch runs fn and defers every signal notification it causes until fn
// returns: values written inside fn are visible immediately (a Get sees the
// new value), but each written signal notifies its subscribers once, after the
// outermost Batch ends. Derived state (Computed, Watch, effects) therefore
// never observes a half-applied update, and a Watch or UseEffect over several
// signals the batch wrote runs once:
//
//	core.Batch(func() {
//	    first.Set("Ada")
//	    last.Set("Lovelace") // a Computed over both runs once, seeing both
//	})
//
// Batches nest; only the outermost one flushes. If fn panics, the pending
// notifications are still delivered before the panic continues.
//
// You rarely need to call it: event handlers, Schedule callbacks, ref read
// replies and effect runs are batched already. Like signals, Batch is for the
// render loop; from other goroutines, use Schedule.
func Batch(fn func()) { engine.Batch(fn) }

// Schedule runs fn on the render loop at the next frame. Call it from
// goroutines (timers, network callbacks, channels) instead of changing signals
// directly: signals and the renderer are not safe to touch off the render
// loop. Inside fn, Get and Set signals as usual.
//
// It does nothing when no client is running (SSR, or tests without one).
func Schedule(fn func()) { engine.Schedule(fn) }

// NextFrame runs fn once at the start of the next frame, on the render loop;
// call it again from fn to keep animating. Frames follow the display's refresh
// rate and stop while the page is hidden. For drawing, canvas.Animate wraps
// this.
//
// It does nothing when no client is running (SSR, or tests without one).
func NextFrame(fn func()) { engine.NextFrame(fn) }

// AfterFrame runs fn on the render loop after the current frame's DOM updates
// are applied, together with that frame's OnMount and UseEffect effects, so
// the elements a signal write replaced are in the document when fn runs. Use
// it for work after navigation (scrolling, focus, measuring) rather than
// Schedule, which runs before that frame's DOM is applied.
//
// It does nothing when no client is running (SSR, or tests without one).
func AfterFrame(fn func()) { engine.AfterFrame(fn) }

// Coalesce returns a trigger for fn that runs fn at most once per batch round.
// Called while a Batch is open or its notifications are being delivered, the
// trigger queues fn (once, however often it is called) to run after every
// notification of the round; called otherwise, it runs fn at once. Subscribe
// the trigger to several signals and a batch that writes all of them runs fn
// once, seeing all the new values. hooks.Watch and hooks.UseEffect are built
// on it.
//
// stop cancels a queued run and makes later triggers do nothing: call it when
// the owner is disposed.
func Coalesce(fn func()) (trigger, stop func()) { return engine.Coalesce(fn) }

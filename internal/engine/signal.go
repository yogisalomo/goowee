package engine

import (
	"math"

	"github.com/yogisalomo/goowee/internal/compare"
)

// subscriber is one Subscribe registration. Unsubscribing marks it dead (O(1))
// rather than splicing the slice; dead entries are skipped by notify and
// compacted away lazily, never during a notification pass.
type subscriber struct {
	fn   func()
	dead bool
}

type Signal[T any] struct {
	value     T
	version   uint64 // bumped whenever value changes; lets Computeds detect stale deps
	subs      []*subscriber
	deadSubs  int // dead entries still in subs, awaiting compaction
	eq        func(a, b T) bool
	notifying bool
	dirty     bool
	queued    bool // written inside a Batch; notifies when the batch ends

	// Set only for a Computed (see computed.go).
	derived *derivation[T]
}

func NewSignal[T any](v T) *Signal[T] {
	return &Signal[T]{value: v}
}

// WithEquals sets a custom equality function used by Set to decide
// whether a change is real. Intended for construction-time chaining:
//
//	s := core.NewSignal(user).WithEquals(func(a, b User) bool { return a.ID == b.ID })
//
// Without this, Set compares via interface equality (any(a) == any(b)).
// For pointer-typed signals (Signal[*Foo]), interface equality compares
// the pointer, not the pointee — mutating a struct through the same
// pointer and calling Set again is silently treated as equal and will
// NOT notify. Use WithEquals (or avoid mutating through pointers) to
// opt into value-level equality.
func (s *Signal[T]) WithEquals(eq func(a, b T) bool) *Signal[T] {
	s.eq = eq
	return s
}

// Named labels s in dev mode's inspector and change log (?goowee-dev, see
// docs/devtools.md), so a store's signals read as "cart" rather than a number.
// Without dev mode it does nothing. Chain it at construction, like WithEquals:
//
//	Cart: core.NewSignal([]Item(nil)).Named("cart"),
func (s *Signal[T]) Named(name string) *Signal[T] {
	nameSignal(s, name)
	return s
}

// Get returns the current value. For a Computed it is always up to date: if a
// dependency changed since the last evaluation (an unobserved Computed, or a
// read inside a Batch before notifications ran), it recomputes first.
func (s *Signal[T]) Get() T {
	if readTracker != nil {
		recordRead(s) // dev mode only (see devcheck.go)
	}
	if s.derived != nil {
		s.derived.refresh(s)
	}
	return s.value
}

// Peek returns the current value like Get, but is never counted as a
// dependency read by dev-mode checking: use it for an intentional snapshot
// inside a reactive region.
func (s *Signal[T]) Peek() T {
	if s.derived != nil {
		s.derived.refresh(s)
	}
	return s.value
}

func (s *Signal[T]) Value() any { return s.Get() }

// TypedValue returns the signal's value without boxing it when T is string,
// float64, int or bool (#136): its kind (ValAny for any other T), and the
// value as a Mutation's Str or Bits hold it. It reads like Value.
func (s *Signal[T]) TypedValue() (kind ValueKind, str string, bits uint64) {
	s.Get()
	switch p := any(&s.value).(type) {
	case *string:
		return ValString, *p, 0
	case *float64:
		return ValFloat, "", math.Float64bits(*p)
	case *int:
		return ValInt, "", uint64(int64(*p))
	case *bool:
		if *p {
			return ValBool, "", 1
		}
		return ValBool, "", 0
	}
	return ValAny, "", 0
}

// TypedValuer is a signal that can hand over its value without boxing it
// (see Signal.TypedValue).
type TypedValuer interface {
	TypedValue() (kind ValueKind, str string, bits uint64)
}

func (s *Signal[T]) currentVersion() uint64 {
	// Called by Computeds checking their deps: not a user read.
	if s.derived != nil {
		s.derived.refresh(s)
	}
	return s.version
}

func (s *Signal[T]) Update(fn func(T) T) { s.Set(fn(s.value)) }

// Subscribe registers fn to run after each change and returns a function that
// removes it. Unsubscribing is O(1) and idempotent.
func (s *Signal[T]) Subscribe(fn func()) func() {
	if s.derived != nil && len(s.subs)-s.deadSubs == 0 {
		s.derived.activate(s) // first observer: start listening to deps
	}
	sub := &subscriber{fn: fn}
	s.subs = append(s.subs, sub)
	return func() {
		if sub.dead {
			return
		}
		sub.dead = true
		sub.fn = nil // release the closure now; the slot is compacted later
		s.deadSubs++
		s.compact()
		if s.derived != nil && len(s.subs)-s.deadSubs == 0 {
			s.derived.deactivate() // last observer gone: stop listening
		}
	}
}

// compact drops dead subscribers once they make up at least half the slice,
// so unsubscribe stays amortized O(1). It never runs mid-notification: the
// notify loop indexes subs positionally.
func (s *Signal[T]) compact() {
	if s.notifying || s.deadSubs == 0 || s.deadSubs*2 < len(s.subs) {
		return
	}
	live := s.subs[:0]
	for _, sub := range s.subs {
		if !sub.dead {
			live = append(live, sub)
		}
	}
	for i := len(live); i < len(s.subs); i++ {
		s.subs[i] = nil // let dropped subscribers be collected
	}
	s.subs = live
	s.deadSubs = 0
}

const maxNotifyPasses = 1000

// Set stores v and notifies subscribers, unless v equals the current
// value (see equal). Notification semantics:
//
//   - Subscribers run in subscription order.
//   - Each pass covers the subscribers present when it starts: subscribers
//     added during a pass do not run in that pass; subscribers removed during
//     a pass are skipped.
//   - If a subscriber calls Set with a different value, the current
//     pass finishes, then all subscribers run again observing the
//     final value (bounded by maxNotifyPasses; a cycle logs and stops).
//   - A nested Set on the same signal never recurses
//     (it marks dirty and returns; the outer loop re-notifies).
//   - Inside Batch, the value is stored immediately but notification is
//     deferred to the end of the outermost batch (once per signal).
//   - Equality is interface equality (any(a) == any(b)). For pointer-
//     typed signals (Signal[*Foo]), the pointer is compared, not the
//     pointee — mutating through the same pointer and calling Set again
//     is silently skipped. Use WithEquals for value-level equality.
func (s *Signal[T]) Set(v T) {
	if s.equal(s.value, v) {
		return
	}
	if signalWriteHook != nil {
		signalWriteHook(s, s.value, v) // dev mode's change log
	}
	s.value = v
	s.version++
	s.publish()
}

// publish notifies subscribers of a change now, or at the end of the current
// Batch.
func (s *Signal[T]) publish() {
	if batchDepth > 0 {
		if !s.queued {
			s.queued = true
			batchQueue = append(batchQueue, s)
		}
		return
	}
	s.notify()
}

// flushBatched delivers a notification deferred by Batch.
func (s *Signal[T]) flushBatched() {
	s.queued = false
	s.notify()
}

func (s *Signal[T]) notify() {
	if s.notifying {
		s.dirty = true
		return
	}
	s.notifying = true
	// A method value, not a closure: TinyGo moves a variable a deferred
	// closure captures to the heap, an allocation on every notification.
	defer s.endNotify()

	for pass := 0; ; pass++ {
		if pass >= maxNotifyPasses {
			Log(LogSignalCycle, "signal update cycle detected; stopping notification", map[string]any{
				"passes": maxNotifyPasses,
			})
			return
		}
		s.dirty = false
		// No snapshot copy: subscribers appended during the pass land beyond n,
		// removed ones are flagged dead, and compaction waits for the pass to
		// end — so indexing the live slice is safe and allocation-free.
		n := len(s.subs)
		saved := readTracker // subscribers' reads aren't the tracked caller's
		if saved != nil {
			readTracker = nil
		}
		for i := 0; i < n; i++ {
			if sub := s.subs[i]; !sub.dead {
				sub.fn()
			}
		}
		if saved != nil {
			readTracker = saved
		}
		if !s.dirty {
			return
		}
	}
}

func (s *Signal[T]) endNotify() {
	s.notifying = false
	s.compact()
}

func (s *Signal[T]) equal(a, b T) bool {
	if s.eq != nil {
		return s.eq(a, b)
	}
	// The common types compare without boxing: this runs on every Set
	// (#136). any(&a) holds a pointer, which doesn't allocate.
	switch pa := any(&a).(type) {
	case *string:
		return *pa == *any(&b).(*string)
	case *int:
		return *pa == *any(&b).(*int)
	case *float64:
		return *pa == *any(&b).(*float64)
	case *bool:
		return *pa == *any(&b).(*bool)
	case *int64:
		return *pa == *any(&b).(*int64)
	case *float32:
		return *pa == *any(&b).(*float32)
	case *uint:
		return *pa == *any(&b).(*uint)
	}
	// Comparing uncomparable dynamic types (slices/maps/funcs) with == panics.
	// Go can recover that runtime panic; TinyGo cannot, so we must not trigger
	// it. Decide comparability by reflection instead: an uncomparable value
	// (e.g. a signal holding a []T) is treated as always-changed, matching the
	// previous recover-based fallback but without the crash on TinyGo.
	// compare.Comparable inspects the dynamic value, so it also catches a
	// comparable-looking struct whose interface field holds a slice (and,
	// unlike TinyGo's reflect.Value.Comparable, accepts a nil one, #224).
	ia, ib := any(a), any(b)
	if ia == nil || ib == nil {
		return ia == nil && ib == nil
	}
	if !compare.Comparable(ia) || !compare.Comparable(ib) {
		return false
	}
	return ia == ib
}

var _ SignalAccessor = (*Signal[int])(nil)
var _ SignalAccessor = (*Signal[string])(nil)

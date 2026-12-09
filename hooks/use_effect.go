package hooks

import (
	"github.com/yogisalomo/goowee/core"
	"github.com/yogisalomo/goowee/internal/runtime"
)

type effectState struct {
	Deps     []core.SignalAccessor
	Cleanup  func()
	Fn       func() func()
	Unsubs   []func()
	disposed bool // unmounted (possibly before the first run)
}

// UseEffect runs fn once the component is mounted — after its DOM has been
// applied to the document, so refs are set and elements can be measured or
// handed to a JavaScript library — and again whenever a dep changes (once per
// batch, however many of its deps the batch wrote). If fn
// returns a cleanup, it runs before each re-run and on unmount. Client only:
// never runs during SSR.
func UseEffect(deps []core.SignalAccessor, fn func() func()) {
	// Effects are lifecycle side-effects; they must not run during a server
	// render (no mount/unmount there, and RunFrameCleanup is never called
	// server-side, so any goroutine/subscription would leak per request).
	if runtime.CurrentEnv() == runtime.EnvServer {
		return
	}

	frame := runtime.CurrentComponent()
	state := &effectState{Deps: deps, Fn: fn}
	if frame != nil {
		frame.Hooks = append(frame.Hooks, state)
	}

	// The first run waits for the DOM (see runtime.QueueEffect); deps are
	// subscribed then, so a change before mount can't run the effect early.
	runtime.QueueEffect(func() {
		if state.disposed {
			return // unmounted before it ever ran
		}
		state.Cleanup = fn()
		exec := func() {
			if state.disposed {
				return
			}
			if state.Cleanup != nil {
				state.Cleanup()
			}
			state.Cleanup = fn()
		}
		// One re-run per batch however many deps it wrote (#138).
		trigger, stop := core.Coalesce(exec)
		for _, dep := range deps {
			state.Unsubs = append(state.Unsubs, dep.Subscribe(trigger))
		}
		state.Unsubs = append(state.Unsubs, stop)
	})
}

// DisposeHook stops the effect for good when its component unmounts: it
// drops the subscriptions and runs the cleanup (engine.RunFrameCleanup).
func (es *effectState) DisposeHook() {
	es.disposed = true
	for _, unsub := range es.Unsubs {
		if unsub != nil {
			unsub()
		}
	}
	es.Unsubs = nil
	if es.Cleanup != nil {
		es.Cleanup()
		es.Cleanup = nil
	}
}

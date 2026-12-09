package hooks

import (
	"testing"

	"github.com/yogisalomo/goowee/core"
	"github.com/yogisalomo/goowee/internal/engine"
	"github.com/yogisalomo/goowee/internal/runtime"
)

func TestUseState(t *testing.T) {
	comp := runtime.PushComponent()
	defer runtime.PopComponent()

	sig, setter := UseState(0)
	if sig.Get() != 0 {
		t.Fatal("expected initial value 0")
	}
	setter(42)
	if sig.Get() != 42 {
		t.Fatal("expected value 42 after setter")
	}
	_ = comp
}

func TestUseEffect(t *testing.T) {
	sig := core.NewSignal(0)
	var result int
	UseEffect([]core.SignalAccessor{sig}, func() func() {
		result = sig.Get()
		return nil
	})
	if result != 0 {
		t.Fatal("expected initial effect run with value 0")
	}
	sig.Set(1)
	if result != 1 {
		t.Fatal("expected effect re-run with value 1")
	}
}

func TestUseEffectCleanup(t *testing.T) {
	sig := core.NewSignal(0)
	var cleanups []int
	UseEffect([]core.SignalAccessor{sig}, func() func() {
		id := sig.Get()
		return func() {
			cleanups = append(cleanups, id)
		}
	})
	sig.Set(1)
	if len(cleanups) != 1 || cleanups[0] != 0 {
		t.Fatalf("expected cleanup [0], got %v", cleanups)
	}
	sig.Set(2)
	if len(cleanups) != 2 || cleanups[1] != 1 {
		t.Fatalf("expected cleanup [0,1], got %v", cleanups)
	}
}

func TestUseStateMultiple(t *testing.T) {
	runtime.PushComponent()

	s1, _ := UseState("a")
	s2, _ := UseState(1)
	s3, _ := UseState(true)

	if s1.Get() != "a" || s2.Get() != 1 || s3.Get() != true {
		t.Fatal("multiple UseState calls should isolate correctly")
	}
	runtime.PopComponent()
}

func TestUseStateNoComponentContext(t *testing.T) {
	sig, setter := UseState(0)
	if sig.Get() != 0 {
		t.Fatal("UseState should work even outside component context")
	}
	setter(5)
	if sig.Get() != 5 {
		t.Fatal("setter should update value outside component context")
	}
}

func TestOnMountRunsOnceAndCleansUp(t *testing.T) {
	frame := runtime.PushComponent()
	var mounted, cleaned int
	OnMount(func() func() {
		mounted++
		return func() { cleaned++ }
	})
	runtime.PopComponent()

	if mounted != 1 || cleaned != 0 {
		t.Fatalf("after mount want mounted=1 cleaned=0, got %d/%d", mounted, cleaned)
	}
	engine.RunFrameCleanup(frame)
	if mounted != 1 || cleaned != 1 {
		t.Fatalf("after cleanup want mounted=1 cleaned=1, got %d/%d", mounted, cleaned)
	}
}

func TestOnMountNilCleanup(t *testing.T) {
	frame := runtime.PushComponent()
	OnMount(func() func() { return nil })
	runtime.PopComponent()
	engine.RunFrameCleanup(frame) // must not panic on a nil cleanup
}

func TestUseEffectSkippedOnServer(t *testing.T) {
	// Client render: the effect body runs.
	var clientRan int
	runtime.UseContext(runtime.NewRenderContext(runtime.EnvClient), func() {
		runtime.PushComponent()
		UseEffect(nil, func() func() { clientRan++; return nil })
		runtime.PopComponent()
	})
	if clientRan != 1 {
		t.Fatalf("client effect should run once, got %d", clientRan)
	}

	// Server render: the effect body must not run.
	var serverRan int
	runtime.UseContext(runtime.NewRenderContext(runtime.EnvServer), func() {
		runtime.PushComponent()
		UseEffect(nil, func() func() { serverRan++; return nil })
		runtime.PopComponent()
	})
	if serverRan != 0 {
		t.Fatalf("server effect should be skipped, got %d", serverRan)
	}
}

func TestOnMountSkippedOnServer(t *testing.T) {
	var ran int
	runtime.UseContext(runtime.NewRenderContext(runtime.EnvServer), func() {
		runtime.PushComponent()
		OnMount(func() func() { ran++; return nil })
		runtime.PopComponent()
	})
	if ran != 0 {
		t.Fatalf("OnMount should not run on the server, got %d", ran)
	}
}

func TestWatchFiresOnDepChangeNotMount(t *testing.T) {
	sig := core.NewSignal(0)
	runs := 0
	frame := runtime.PushComponent()
	Watch([]core.SignalAccessor{sig}, func() { runs++ })
	runtime.PopComponent()

	if runs != 0 {
		t.Fatalf("Watch must not run on mount, got %d", runs)
	}
	sig.Set(1)
	if runs != 1 {
		t.Fatalf("Watch should run on dep change, got %d", runs)
	}
	sig.Set(2)
	if runs != 2 {
		t.Fatalf("want 2 runs, got %d", runs)
	}

	// Unmount disposes the subscription.
	engine.RunFrameCleanup(frame)
	sig.Set(3)
	if runs != 2 {
		t.Fatalf("Watch should be disposed after cleanup, got %d", runs)
	}
}

func TestWatchSkippedOnServer(t *testing.T) {
	sig := core.NewSignal(0)
	runs := 0
	runtime.UseContext(runtime.NewRenderContext(runtime.EnvServer), func() {
		runtime.PushComponent()
		Watch([]core.SignalAccessor{sig}, func() { runs++ })
		runtime.PopComponent()
	})
	sig.Set(1)
	if runs != 0 {
		t.Fatalf("Watch should be a no-op on the server, got %d", runs)
	}
}

package dom

import (
	"fmt"
	goruntime "runtime"
	"testing"

	"github.com/yogisalomo/goowee/h"
	"github.com/yogisalomo/goowee/hooks"
	"github.com/yogisalomo/goowee/internal/engine"
	"github.com/yogisalomo/goowee/storage"
)

// skipWithoutStorage skips where storage is the browser's: a js/wasm test
// binary runs under Node, which has none.
func skipWithoutStorage(t *testing.T) {
	if goruntime.GOOS == "js" {
		t.Skip("js/wasm uses the browser's storage, which Node doesn't have")
	}
}

// UsePersist waits for the mount: the hydrating render claims the server's
// markup with the value the server rendered (it has no browser storage), and
// the stored value arrives as an ordinary update afterwards.
func TestUsePersistLoadsAfterHydration(t *testing.T) {
	skipWithoutStorage(t)
	storage.Local.Set("n", "5")
	defer storage.Local.Clear()
	n := engine.NewSignal(0)
	r := New()
	r.SetHydrating(true)
	muts, _ := r.Render(engine.Component("C", func() engine.Node {
		hooks.UsePersist(n, "n")
		return h.P(h.Textf("%d", n))
	}))
	for _, m := range muts {
		if m.Type != engine.MutHydrate || fmt.Sprint(m.Val()) == "5" {
			t.Fatalf("hydration must only claim the server's nodes: %v %+v", m.Type, m)
		}
	}
	if n.Get() != 0 {
		t.Fatalf("loaded during the render: %d", n.Get())
	}
	r.Scheduler.RunEffects()
	got := r.Scheduler.Flush()
	updated := false
	for _, m := range got {
		updated = updated || (m.Type == engine.MutSetProperty && fmt.Sprint(m.Val()) == "5")
	}
	if n.Get() != 5 || !updated {
		t.Fatalf("after mount n=%d, mutations %+v", n.Get(), got)
	}
}

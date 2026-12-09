package runtime

import (
	"testing"

	"github.com/yogisalomo/goowee/internal/engine"
)

func TestCollectIDs(t *testing.T) {
	el := &engine.ElementNode{ID: 5, Tag: "div", Children: []engine.Node{
		&engine.ElementNode{ID: 3, Tag: "span"},
		&engine.TextNode{ID: 7, Value: "hello"},
	}}
	ids := CollectIDs(el)
	if len(ids) != 3 {
		t.Fatalf("expected 3 IDs, got %v", ids)
	}
	if ids[0] != 5 || ids[1] != 3 || ids[2] != 7 {
		t.Fatalf("expected [5 3 7], got %v", ids)
	}
}

func TestCollectIDsFiltersZero(t *testing.T) {
	el := &engine.ElementNode{ID: 0, Tag: "div", Children: []engine.Node{
		&engine.ElementNode{ID: 2, Tag: "span"},
	}}
	ids := CollectIDs(el)
	if len(ids) != 1 || ids[0] != 2 {
		t.Fatalf("expected [2], got %v", ids)
	}
}

func TestComponentFrame(t *testing.T) {
	frame := PushComponent()
	if frame.Path != "/" {
		t.Fatalf("expected root path '/', got %q", frame.Path)
	}
	if CurrentComponent() != frame {
		t.Fatal("expected current component to be root")
	}
	PopComponent()
	if CurrentComponent() != nil {
		t.Fatal("expected nil after pop")
	}
}

func TestComponentTreeNesting(t *testing.T) {
	root := PushComponent()
	child1 := PushComponent()
	PopComponent()
	child2 := PushComponent()
	PopComponent()
	PopComponent()

	if len(root.Children) != 2 {
		t.Fatalf("expected 2 children, got %d", len(root.Children))
	}
	if child1.Parent != root {
		t.Fatal("child1 parent should be root")
	}
	if child2.Parent != root {
		t.Fatal("child2 parent should be root")
	}
}

// Computed is lazy (#58): it tracks its deps while observed and holds no
// subscriptions otherwise, so there is nothing to dispose with the frame — and
// reads are always current.
func TestComputedRecomputesAndReleases(t *testing.T) {
	a := engine.NewSignal(1)
	b := engine.NewSignal(2)

	PushComponent()
	comp := engine.Computed([]engine.SignalAccessor{a, b}, func() int { return a.Get() + b.Get() })
	frame := CurrentComponent()
	PopComponent()

	if comp.Get() != 3 {
		t.Fatalf("expected 3, got %d", comp.Get())
	}
	unsub := comp.Subscribe(func() {})
	a.Set(10)
	if comp.Get() != 12 {
		t.Fatalf("expected 12 after a change, got %d", comp.Get())
	}
	b.Set(20)
	if comp.Get() != 30 {
		t.Fatalf("expected 30 after b change, got %d", comp.Get())
	}
	if len(frame.Disposers) != 0 {
		t.Fatalf("a lazy computed registers no disposers, got %d", len(frame.Disposers))
	}

	unsub()
	if a.SubscriberCount() != 0 || b.SubscriberCount() != 0 {
		t.Fatalf("unobserved computed must release deps: a=%d b=%d", a.SubscriberCount(), b.SubscriberCount())
	}
	a.Set(100)
	b.Set(200)
	if got := comp.Get(); got != 300 {
		t.Fatalf("reads stay current, want 300, got %d", got)
	}
}

package dom

import (
	"fmt"
	"testing"

	"github.com/yogisalomo/goowee/h"
	"github.com/yogisalomo/goowee/hooks"
	"github.com/yogisalomo/goowee/internal/engine"
)

// renderFx and flushFx mirror the bridge's frame: render/flush, then run the
// effects that frame queued (they wait for the DOM to be applied).
func renderFx(r *DOMRenderer, n engine.Node) ([]engine.Mutation, int) {
	muts, id := r.Render(n)
	r.Scheduler.RunEffects()
	return muts, id
}

func flushFx(r *DOMRenderer) []engine.Mutation {
	muts := r.Scheduler.Flush()
	r.Scheduler.RunEffects()
	return muts
}

func TestDOMRenderElement(t *testing.T) {
	n := &engine.ElementNode{
		Tag:   "div",
		Attrs: []engine.Attr{{Name: "class", Value: "greeting"}},
		Children: []engine.Node{
			&engine.TextNode{Value: "hello"},
		},
	}
	r := New()
	muts, _ := renderFx(r, n)
	if len(muts) == 0 {
		t.Fatal("expected mutations")
	}
	if muts[0].Type != engine.MutCreateElement || muts[0].Val() != "div" {
		t.Fatalf("expected CreateElement(div), got %v", muts[0])
	}
}

func TestDOMRenderTypedFields(t *testing.T) {
	count := engine.NewSignal(0)
	n := &engine.ElementNode{
		Tag:   "span",
		Attrs: []engine.Attr{{Name: "class", Value: "greeting"}},
		Props: []engine.Prop{{Name: "value", Value: "hello"}},
		Binds: []engine.Bind{{
			Target: engine.BindToProp, Name: "textContent", Signal: count,
		}},
		Handlers: []engine.Handler{{
			Event: "click", Fn: func(engine.EventData) {},
		}},
	}
	r := New()
	muts, _ := renderFx(r, n)
	if len(muts) < 4 {
		t.Fatalf("expected at least 4 mutations, got %d", len(muts))
	}
	if muts[1].Type != engine.MutSetAttribute && muts[1].Key != "class" {
		t.Fatalf("expected SetAttribute for class, got %v", muts[1])
	}
	foundProp := false
	foundBind := false
	for _, m := range muts {
		if m.Type == engine.MutSetProperty && m.Key == "value" {
			foundProp = true
		}
		if m.Type == engine.MutSetProperty && m.Key == "textContent" {
			foundBind = true
		}
	}
	if !foundProp {
		t.Fatal("expected SetProperty for value")
	}
	if !foundBind {
		t.Fatal("expected SetProperty for binding")
	}
}

func TestDOMReactiveUpdate(t *testing.T) {
	count := engine.NewSignal(0)
	n := &engine.ElementNode{
		Tag: "span",
		Binds: []engine.Bind{{
			Target: engine.BindToProp, Name: "textContent", Signal: count,
		}},
	}
	r := New()
	renderFx(r, n)

	count.Set(1)
	updates := flushFx(r)
	if len(updates) != 1 {
		t.Fatalf("expected 1 mutation, got %d", len(updates))
	}
	// Text is formatted in Go (%v, like SSR) and sent as a string.
	if updates[0].Val() != "1" {
		t.Fatalf(`expected "1", got %#v`, updates[0].Val())
	}
}

func TestDOMTextNodeSignal(t *testing.T) {
	name := engine.NewSignal("world")
	n := &engine.ElementNode{
		Tag: "div",
		Children: []engine.Node{
			&engine.TextNode{Value: name},
		},
	}
	r := New()
	muts, _ := renderFx(r, n)
	if len(muts) == 0 {
		t.Fatal("expected mutations")
	}
	name.Set("universe")
	updates := flushFx(r)
	if len(updates) != 1 || updates[0].Val() != "universe" {
		t.Fatalf("expected 'universe', got %v", updates)
	}
}

func TestDOMFragment(t *testing.T) {
	n := &engine.FragmentNode{
		Children: []engine.Node{
			&engine.ElementNode{Tag: "span", Attrs: []engine.Attr{{Name: "class", Value: "a"}}},
			&engine.ElementNode{Tag: "span", Attrs: []engine.Attr{{Name: "class", Value: "b"}}},
		},
	}
	r := New()
	muts, _ := renderFx(r, n)
	if len(muts) != 6 {
		t.Fatalf("expected 6 mutations (2 create + 2 attr + 2 append to root), got %d: %v", len(muts), muts)
	}
}

func TestDOMComponentNode(t *testing.T) {
	greeting := engine.Component("Greeting", func() engine.Node {
		return &engine.ElementNode{
			Tag:   "p",
			Props: []engine.Prop{{Name: "textContent", Value: "hello"}},
		}
	})
	r := New()
	muts, id := renderFx(r, greeting)
	if id != 1 {
		t.Fatalf("expected root id 1, got %d", id)
	}
	if len(muts) < 3 {
		t.Fatalf("expected at least 3 mutations (create + prop + append root), got %d", len(muts))
	}
	if muts[0].Type != engine.MutCreateElement || muts[0].Val() != "p" {
		t.Fatalf("expected CreateElement(p), got %v", muts[0])
	}
}

func TestDOMNestedComponent(t *testing.T) {
	inner := engine.Component("Inner", func() engine.Node {
		return &engine.ElementNode{Tag: "span", Attrs: []engine.Attr{{Name: "class", Value: "inner"}}}
	})
	outer := engine.Component("Outer", func() engine.Node {
		return &engine.ElementNode{
			Tag:      "div",
			Children: []engine.Node{inner},
		}
	})
	r := New()
	muts, _ := renderFx(r, outer)
	if len(muts) < 4 {
		t.Fatalf("expected at least 4 mutations, got %d: %v", len(muts), muts)
	}
	if muts[0].Type != engine.MutCreateElement || muts[0].Val() != "div" {
		t.Fatalf("expected CreateElement(div), got %v", muts[0])
	}
}

func TestDOMScopeNodeFirstRender(t *testing.T) {
	signal := engine.NewSignal("hello")
	scope := &engine.ScopeNode{
		Render: func() engine.Node {
			return &engine.ElementNode{
				Tag:   "p",
				Attrs: []engine.Attr{{Name: "class", Value: "greeting"}},
				Binds: []engine.Bind{{
					Target: engine.BindToProp, Name: "textContent", Signal: signal,
				}},
			}
		},
		Deps: []engine.SignalAccessor{signal},
	}
	r := New()
	muts, id := renderFx(r, scope)
	if id != 1 {
		t.Fatalf("expected root id 1, got %d", id)
	}
	if len(muts) < 3 {
		t.Fatalf("expected at least 3 mutations, got %d", len(muts))
	}
	if muts[0].Type != engine.MutCreateElement || muts[0].Val() != "p" {
		t.Fatalf("expected CreateElement(p), got %v", muts[0])
	}
}

func TestDOMScopeReRender(t *testing.T) {
	show := engine.NewSignal(true)

	renderCount := 0
	scope := &engine.ScopeNode{
		Render: func() engine.Node {
			renderCount++
			if show.Get() {
				return &engine.ElementNode{
					Tag:   "div",
					Attrs: []engine.Attr{{Name: "class", Value: "visible"}},
				}
			}
			return &engine.ElementNode{
				Tag:   "div",
				Attrs: []engine.Attr{{Name: "class", Value: "hidden"}},
			}
		},
		Deps: []engine.SignalAccessor{show},
	}

	r := New()
	initMuts, id := renderFx(r, scope)
	if id != 1 {
		t.Fatalf("expected root id 1, got %d", id)
	}
	if renderCount != 1 {
		t.Fatalf("expected 1 render, got %d", renderCount)
	}
	if len(initMuts) < 2 {
		t.Fatalf("expected mutations, got %d", len(initMuts))
	}
	if scope.Prev == nil {
		t.Fatal("expected Prev tree after first render")
	}

	show.Set(false)
	diffMuts := flushFx(r)
	if len(diffMuts) == 0 {
		t.Fatal("expected diff mutations after signal change")
	}

	foundSet := false
	for _, m := range diffMuts {
		if m.Type == engine.MutSetAttribute && m.Key == "class" {
			foundSet = true
			if m.Val() != "hidden" {
				t.Fatalf("expected class=hidden, got %s", m.Val())
			}
		}
	}
	if !foundSet {
		t.Fatalf("expected MutSetAttribute(class=hidden), got %v", diffMuts)
	}
	if renderCount != 2 {
		t.Fatalf("expected 2 renders, got %d", renderCount)
	}

	el, ok := scope.Prev.(*engine.ElementNode)
	if !ok {
		t.Fatalf("expected ElementNode in Prev, got %T", scope.Prev)
	}
	if len(el.Attrs) == 0 || el.Attrs[0].Value != "hidden" {
		t.Fatalf("expected class=hidden in Prev, got %v", el.Attrs)
	}
}

func TestDOMScopeStructuralChange(t *testing.T) {
	show := engine.NewSignal(true)
	scope := &engine.ScopeNode{
		Render: func() engine.Node {
			if show.Get() {
				return &engine.ElementNode{Tag: "div"}
			}
			return &engine.ElementNode{Tag: "span"}
		},
		Deps: []engine.SignalAccessor{show},
	}

	r := New()
	initMuts, id := renderFx(r, scope)
	if id != 1 || initMuts[0].Value != "div" {
		t.Fatalf("expected div, got %v", initMuts[0])
	}

	show.Set(false)
	diffMuts := flushFx(r)
	if len(diffMuts) == 0 {
		t.Fatal("expected diff mutations")
	}

	hasRemove := false
	hasCreate := false
	hasAppend := false
	for _, m := range diffMuts {
		if m.Type == engine.MutCreateElement && m.Val() == "span" {
			hasCreate = true
		}
		if m.Type == engine.MutRemoveNode && m.NodeID == 1 {
			hasRemove = true
		}
		// New content goes in before the scope's end anchor.
		if m.Type == engine.MutInsertBefore && m.RefID == scope.Anchor && m.ChildID != 0 {
			hasAppend = true
		}
	}
	if !hasRemove {
		t.Fatal("expected RemoveNode for old div")
	}
	if !hasCreate {
		t.Fatal("expected CreateElement for new span")
	}
	if !hasAppend {
		t.Fatal("expected the new span inserted before the scope's anchor")
	}
}

func TestDOMScopeUnmountCleanup(t *testing.T) {
	cleanupCalled := 0
	toggle := engine.NewSignal(true)
	scope := &engine.ScopeNode{
		Render: func() engine.Node {
			if toggle.Get() {
				return engine.Component("WithEffect", func() engine.Node {
					hooks.UseEffect(nil, func() func() {
						return func() {
							cleanupCalled++
						}
					})
					return &engine.ElementNode{Tag: "p", Props: []engine.Prop{{Name: "textContent", Value: "visible"}}}
				})
			}
			return &engine.ElementNode{Tag: "p", Props: []engine.Prop{{Name: "textContent", Value: "hidden"}}}
		},
		Deps: []engine.SignalAccessor{toggle},
	}

	r := New()
	renderFx(r, scope)

	if cleanupCalled != 0 {
		t.Fatalf("expected 0 cleanups before unmount, got %d", cleanupCalled)
	}

	toggle.Set(false)
	diffMuts := flushFx(r)
	if len(diffMuts) == 0 {
		t.Fatal("expected diff mutations")
	}
	if cleanupCalled != 1 {
		t.Fatalf("expected 1 cleanup after unmount, got %d", cleanupCalled)
	}

	toggle.Set(true)
	_ = flushFx(r)
	if cleanupCalled != 1 {
		t.Fatalf("expected still 1 cleanup (no extra call on re-create), got %d", cleanupCalled)
	}
}

func TestDOMScopeInsideComponentInsideScope(t *testing.T) {
	name := engine.NewSignal("")

	innerRenderCount := 0
	innerScope := &engine.ScopeNode{
		Render: func() engine.Node {
			innerRenderCount++
			return &engine.ElementNode{
				Tag:   "p",
				Props: []engine.Prop{{Name: "textContent", Value: "Hello " + name.Get()}},
			}
		},
		Deps: []engine.SignalAccessor{name},
	}

	component := engine.Component("Wrapper", func() engine.Node {
		return &engine.ElementNode{
			Tag:      "div",
			Children: []engine.Node{innerScope},
		}
	})

	show := engine.NewSignal(true)
	outerRenderCount := 0
	outerScope := &engine.ScopeNode{
		Render: func() engine.Node {
			outerRenderCount++
			if show.Get() {
				return &engine.ElementNode{
					Tag:      "div",
					Children: []engine.Node{component},
				}
			}
			return &engine.ElementNode{Tag: "span"}
		},
		Deps: []engine.SignalAccessor{show},
	}

	r := New()
	initMuts, rootID := renderFx(r, outerScope)
	if rootID == 0 {
		t.Fatal("expected non-zero root ID")
	}
	if len(initMuts) == 0 {
		t.Fatal("expected initial mutations")
	}

	if outerRenderCount != 1 {
		t.Fatalf("expected 1 outer render, got %d", outerRenderCount)
	}
	if innerRenderCount != 1 {
		t.Fatalf("expected 1 inner render, got %d", innerRenderCount)
	}

	name.Set("World")
	innerMuts := flushFx(r)
	if len(innerMuts) == 0 {
		t.Fatal("expected mutations when inner scope dep changes")
	}
	foundTextContent := false
	for _, m := range innerMuts {
		if m.Type == engine.MutSetProperty && m.Key == "textContent" {
			foundTextContent = true
			if m.Val() != "Hello World" {
				t.Fatalf("expected 'Hello World', got %v", m.Val())
			}
		}
	}
	if !foundTextContent {
		t.Fatalf("expected SetProperty(textContent), got %v", innerMuts)
	}
	if innerRenderCount != 2 {
		t.Fatalf("expected 2 inner renders, got %d", innerRenderCount)
	}

	show.Set(false)
	outerMuts := flushFx(r)
	if len(outerMuts) == 0 {
		t.Fatal("expected mutations when outer scope changes")
	}
	hasRemove := false
	for _, m := range outerMuts {
		if m.Type == engine.MutRemoveNode {
			hasRemove = true
			break
		}
	}
	if !hasRemove {
		t.Fatalf("expected RemoveNode for old content, got %v", outerMuts)
	}

	_ = initMuts
}

func TestDOMDiffRemovesStaleAttrsAndProps(t *testing.T) {
	show := engine.NewSignal("a")
	scope := &engine.ScopeNode{
		Render: func() engine.Node {
			v := show.Get()
			return &engine.ElementNode{
				Tag:   "div",
				Attrs: []engine.Attr{{Name: "class", Value: v}},
				Props: []engine.Prop{{Name: "value", Value: v}},
			}
		},
		Deps: []engine.SignalAccessor{show},
	}

	r := New()
	renderFx(r, scope)

	show.Set("b")
	muts := flushFx(r)
	if len(muts) == 0 {
		t.Fatal("expected mutations")
	}
	hasAttr := false
	hasProp := false
	for _, m := range muts {
		if m.Type == engine.MutSetAttribute && m.Key == "class" {
			hasAttr = true
		}
		if m.Type == engine.MutSetProperty && m.Key == "value" {
			hasProp = true
		}
	}
	if !hasAttr {
		t.Fatal("expected SetAttribute for class")
	}
	if !hasProp {
		t.Fatal("expected SetProperty for value")
	}
}

func TestDiffTypeChangeNoPanic(t *testing.T) {
	sig := engine.NewSignal(true)
	scope := &engine.ScopeNode{
		Render: func() engine.Node {
			if sig.Get() {
				return &engine.ElementNode{Tag: "div"}
			}
			return &engine.TextNode{Value: "text"}
		},
		Deps: []engine.SignalAccessor{sig},
	}

	r := New()
	renderFx(r, scope)
	sig.Set(false)
	muts := flushFx(r)
	if len(muts) == 0 {
		t.Fatal("expected mutations after type change")
	}
	hasRemove := false
	hasCreate := false
	for _, m := range muts {
		if m.Type == engine.MutRemoveNode {
			hasRemove = true
		}
		if m.Type == engine.MutCreateElement && m.Val() == "#text" {
			hasCreate = true
		}
	}
	if !hasRemove {
		t.Fatal("expected RemoveNode for old element")
	}
	if !hasCreate {
		t.Fatal("expected CreateElement for new text")
	}
}

func TestDOMFragmentInsideElement(t *testing.T) {
	frag := &engine.FragmentNode{
		Children: []engine.Node{
			&engine.ElementNode{Tag: "span", Attrs: []engine.Attr{{Name: "class", Value: "a"}}},
			&engine.ElementNode{Tag: "span", Attrs: []engine.Attr{{Name: "class", Value: "b"}}},
		},
	}
	n := &engine.ElementNode{
		Tag:      "div",
		Children: []engine.Node{frag},
	}
	r := New()
	muts, _ := renderFx(r, n)
	if len(muts) == 0 {
		t.Fatal("expected mutations")
	}

	spanCount := 0
	for _, m := range muts {
		if m.Type == engine.MutCreateElement && m.Val() == "span" {
			spanCount++
		}
	}
	if spanCount != 2 {
		t.Fatalf("expected 2 span elements created, got %d", spanCount)
	}
}

func TestDOMDeepNestedScopes(t *testing.T) {
	outerSig := engine.NewSignal(0)
	innerSig := engine.NewSignal("")

	deepest := &engine.ScopeNode{
		Render: func() engine.Node {
			return &engine.ElementNode{
				Tag:   "p",
				Props: []engine.Prop{{Name: "textContent", Value: innerSig.Get() + " " + fmt.Sprint(outerSig.Get())}},
			}
		},
		Deps: []engine.SignalAccessor{innerSig, outerSig},
	}

	middle := &engine.ScopeNode{
		Render: func() engine.Node {
			return &engine.ElementNode{
				Tag:      "div",
				Children: []engine.Node{engine.Component("Inner", func() engine.Node { return deepest })},
			}
		},
		Deps: []engine.SignalAccessor{outerSig},
	}

	outer := &engine.ScopeNode{
		Render: func() engine.Node {
			return &engine.ElementNode{
				Tag:      "div",
				Children: []engine.Node{middle},
			}
		},
		Deps: []engine.SignalAccessor{outerSig},
	}

	r := New()
	initMuts, _ := renderFx(r, outer)
	if len(initMuts) == 0 {
		t.Fatal("expected mutations")
	}

	outerSig.Set(1)
	muts := flushFx(r)
	if len(muts) == 0 {
		t.Fatal("expected mutations after outerSig change")
	}

	innerSig.Set("hello")
	muts2 := flushFx(r)
	if len(muts2) == 0 {
		t.Fatal("expected mutations after innerSig change")
	}
}

func TestDOMEventNotEmitted(t *testing.T) {
	n := &engine.ElementNode{
		Tag: "button",
		Handlers: []engine.Handler{{
			Event: "click", Fn: func(engine.EventData) {},
		}},
	}
	r := New()
	muts, _ := renderFx(r, n)
	listens := 0
	for _, m := range muts {
		if m.Key != "click" {
			continue
		}
		if m.Type != engine.MutListen || m.Val() != true {
			t.Fatalf("a handler reached the DOM as %v: %+v", m.Type, m)
		}
		listens++
	}
	if listens != 1 {
		t.Fatalf("%d Listen mutations for one handler, want 1", listens)
	}
}

func TestDOMDiffRebindsSignals(t *testing.T) {
	sig := engine.NewSignal("a")
	scope := &engine.ScopeNode{
		Render: func() engine.Node {
			return &engine.ElementNode{
				Tag: "div",
				Binds: []engine.Bind{{
					Target: engine.BindToProp, Name: "textContent", Signal: sig,
				}},
			}
		},
		Deps: []engine.SignalAccessor{sig},
	}

	r := New()
	renderFx(r, scope)

	sig.Set("b")
	muts := flushFx(r)
	if len(muts) == 0 {
		t.Fatal("expected mutations after signal change")
	}
	found := false
	for _, m := range muts {
		if m.Type == engine.MutSetProperty && m.Key == "textContent" && m.Val() == "b" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected SetProperty(textContent=b), got %v", muts)
	}
}

func TestDOMDiffReplacesHandlers(t *testing.T) {
	var called bool
	sig := engine.NewSignal(0)
	scope := &engine.ScopeNode{
		Render: func() engine.Node {
			v := sig.Get()
			return &engine.ElementNode{
				Tag: "button",
				Handlers: []engine.Handler{{
					Event: "click",
					Fn: func(engine.EventData) {
						called = v == 1
					},
				}},
			}
		},
		Deps: []engine.SignalAccessor{sig},
	}

	r := New()
	renderFx(r, scope)

	sig.Set(1)
	_ = flushFx(r)

	r.Registry.Dispatch(1, "click", `{}`)
	if !called {
		t.Fatal("expected handler to reflect new closure")
	}
}

func TestDOMDispatchReturnsOptionsAndRecovers(t *testing.T) {
	r := New()
	n := &engine.ElementNode{
		Tag: "button",
		Handlers: []engine.Handler{{
			Event: "click",
			Fn:    func(engine.EventData) {},
			Options: engine.HandlerOptions{
				PreventDefault:  true,
				StopPropagation: false,
			},
		}},
	}
	renderFx(r, n)

	opts, handled := r.Registry.Dispatch(1, "click", `{}`)
	if !handled {
		t.Fatal("expected handler to run")
	}
	if !opts.PreventDefault {
		t.Fatal("expected PreventDefault")
	}

	_, handled2 := r.Registry.Dispatch(1, "input", `{}`)
	if handled2 {
		t.Fatal("expected no handler for input")
	}

	nilNode := &engine.ElementNode{
		Tag: "button",
		Handlers: []engine.Handler{{
			Event: "click", Fn: func(engine.EventData) { panic("test") },
		}},
	}
	r2 := New()
	r2.Render(nilNode)
	_, handled3 := r2.Registry.Dispatch(1, "click", `{}`)
	if !handled3 {
		t.Fatal("expected handler to run despite panic")
	}
}

func TestUnbindCancelsSubscription(t *testing.T) {
	sig := engine.NewSignal(0)
	n := &engine.ElementNode{
		Tag: "div",
		Binds: []engine.Bind{{
			Target: engine.BindToProp, Name: "textContent", Signal: sig,
		}},
	}
	r := New()
	renderFx(r, n)

	r.Bindings.Unbind(1)

	sig.Set(42)
	muts := flushFx(r)
	for _, m := range muts {
		if m.Type == engine.MutSetProperty {
			t.Fatal("expected no mutations after unbind")
		}
	}
}

func TestDOMRootMounting(t *testing.T) {
	n := &engine.ElementNode{Tag: "div"}
	r := New()
	muts, _ := renderFx(r, n)
	hasAppend := false
	for _, m := range muts {
		if m.Type == engine.MutAppendChild && m.NodeID == 0 && m.ChildID == 1 {
			hasAppend = true
		}
	}
	if !hasAppend {
		t.Fatalf("expected append to root container (node 0), got %v", muts)
	}
}

func TestDOMScopeStructuralChangeWithParent(t *testing.T) {
	sig := engine.NewSignal(true)
	scope := &engine.ScopeNode{
		Render: func() engine.Node {
			if sig.Get() {
				return &engine.ElementNode{Tag: "div"}
			}
			return &engine.ElementNode{Tag: "span"}
		},
		Deps: []engine.SignalAccessor{sig},
	}

	r := New()
	parent := &engine.ElementNode{
		Tag:      "main",
		Children: []engine.Node{scope},
	}
	initMuts, _ := renderFx(r, parent)
	_ = initMuts

	sig.Set(false)
	diffMuts := flushFx(r)
	if len(diffMuts) == 0 {
		t.Fatal("expected diff mutations")
	}

	hasInsert := false
	for _, m := range diffMuts {
		if m.Type == engine.MutInsertBefore && m.NodeID == 1 {
			hasInsert = true
			break
		}
	}
	if !hasInsert {
		t.Fatalf("expected InsertBefore on parent (node 1), got: %v", diffMuts)
	}
}

// A scope whose root goes element -> empty fragment -> element (the h.Show
// pattern) must re-attach the re-shown element to its parent. Regression for
// the case where the old root has no DOM node to anchor against.
func TestDOMScopeEmptyToElementReattaches(t *testing.T) {
	sig := engine.NewSignal(true)
	scope := &engine.ScopeNode{
		Render: func() engine.Node {
			if sig.Get() {
				return &engine.ElementNode{Tag: "p", Children: []engine.Node{&engine.TextNode{Value: "hi"}}}
			}
			return &engine.FragmentNode{}
		},
		Deps: []engine.SignalAccessor{sig},
	}

	r := New()
	parent := &engine.ElementNode{Tag: "div", Children: []engine.Node{scope}}
	renderFx(r, parent)

	sig.Set(false) // hide
	_ = flushFx(r)

	sig.Set(true) // show again
	muts := flushFx(r)

	var createdID int
	for _, m := range muts {
		if m.Type == engine.MutCreateElement && m.Val() == "p" {
			createdID = m.NodeID
		}
	}
	if createdID == 0 {
		t.Fatalf("expected a <p> to be created on re-show, got: %v", muts)
	}
	attached := false
	for _, m := range muts {
		if (m.Type == engine.MutAppendChild || m.Type == engine.MutInsertBefore) && m.ChildID == createdID {
			attached = true
			break
		}
	}
	if !attached {
		t.Fatalf("re-shown <p> (id=%d) was never attached to a parent, got: %v", createdID, muts)
	}
}

func TestDOMChildrenInsertBeforeRefID(t *testing.T) {
	sig := engine.NewSignal(0)
	scope := &engine.ScopeNode{
		Render: func() engine.Node {
			v := sig.Get()
			if v == 0 {
				return &engine.ElementNode{
					Tag: "div",
					Children: []engine.Node{
						&engine.ElementNode{Tag: "span", Attrs: []engine.Attr{{Name: "class", Value: "a"}}},
						&engine.ElementNode{Tag: "span", Attrs: []engine.Attr{{Name: "class", Value: "b"}}},
						&engine.ElementNode{Tag: "span", Attrs: []engine.Attr{{Name: "class", Value: "c"}}},
					},
				}
			}
			return &engine.ElementNode{
				Tag: "div",
				Children: []engine.Node{
					&engine.ElementNode{Tag: "span", Attrs: []engine.Attr{{Name: "class", Value: "x"}}},
					&engine.ElementNode{Tag: "span", Attrs: []engine.Attr{{Name: "class", Value: "a"}}},
					&engine.ElementNode{Tag: "span", Attrs: []engine.Attr{{Name: "class", Value: "b"}}},
					&engine.ElementNode{Tag: "span", Attrs: []engine.Attr{{Name: "class", Value: "c"}}},
				},
			}
		},
		Deps: []engine.SignalAccessor{sig},
	}

	r := New()
	renderFx(r, scope)

	sig.Set(1)
	muts := flushFx(r)
	foundInsert := false
	for _, m := range muts {
		if m.Type == engine.MutInsertBefore {
			foundInsert = true
			break
		}
	}
	if !foundInsert {
		t.Fatalf("expected InsertBefore mutation, got: %v", muts)
	}
}

func makeKeyedSpan(key string, text string) *engine.ElementNode {
	return &engine.ElementNode{
		Tag:   "span",
		Key:   key,
		Attrs: []engine.Attr{{Name: "class", Value: text}},
	}
}

func TestKeyedReorderReusesIDs(t *testing.T) {
	old := []engine.Node{
		makeKeyedSpan("a", "a"),
		makeKeyedSpan("b", "b"),
		makeKeyedSpan("c", "c"),
		makeKeyedSpan("d", "d"),
		makeKeyedSpan("e", "e"),
	}
	rev := []engine.Node{
		makeKeyedSpan("e", "e"),
		makeKeyedSpan("d", "d"),
		makeKeyedSpan("c", "c"),
		makeKeyedSpan("b", "b"),
		makeKeyedSpan("a", "a"),
	}

	r := New()
	renderFx(r, &engine.ElementNode{Tag: "div", Children: old})
	parentID := 1
	var muts []engine.Mutation
	r.diffChildren(parentID, old, rev, 0, &muts)

	removeCount := 0
	createCount := 0
	for _, m := range muts {
		if m.Type == engine.MutRemoveNode {
			removeCount++
		}
		if m.Type == engine.MutCreateElement {
			createCount++
		}
	}
	if removeCount != 0 || createCount != 0 {
		t.Fatalf("expected no removes (%d) or creates (%d) on reorder", removeCount, createCount)
	}
}

func TestKeyedRemoveFirst(t *testing.T) {
	old := []engine.Node{
		makeKeyedSpan("a", "a"),
		makeKeyedSpan("b", "b"),
		makeKeyedSpan("c", "c"),
	}
	new := []engine.Node{
		makeKeyedSpan("b", "b"),
		makeKeyedSpan("c", "c"),
	}

	r := New()
	renderFx(r, &engine.ElementNode{Tag: "div", Children: old})
	parentID := 1
	var muts []engine.Mutation
	r.diffChildren(parentID, old, new, 0, &muts)

	removeCount := 0
	createCount := 0
	for _, m := range muts {
		if m.Type == engine.MutRemoveNode {
			removeCount++
		}
		if m.Type == engine.MutCreateElement {
			createCount++
		}
	}
	if removeCount != 1 {
		t.Fatalf("expected exactly 1 remove, got %d", removeCount)
	}
	if createCount != 0 {
		t.Fatalf("expected 0 creates, got %d", createCount)
	}
}

func TestKeyedInsertMiddle(t *testing.T) {
	old := []engine.Node{
		makeKeyedSpan("a", "a"),
		makeKeyedSpan("b", "b"),
	}
	new := []engine.Node{
		makeKeyedSpan("a", "a"),
		makeKeyedSpan("c", "c"),
		makeKeyedSpan("b", "b"),
	}

	r := New()
	renderFx(r, &engine.ElementNode{Tag: "div", Children: old})
	parentID := 1
	var muts []engine.Mutation
	r.diffChildren(parentID, old, new, 0, &muts)

	createCount := 0
	for _, m := range muts {
		if m.Type == engine.MutCreateElement {
			createCount++
		}
	}
	if createCount != 1 {
		t.Fatalf("expected exactly 1 create, got %d", createCount)
	}

	insertCount := 0
	for _, m := range muts {
		if m.Type == engine.MutInsertBefore {
			insertCount++
		}
	}
	if insertCount == 0 {
		t.Fatal("expected at least 1 InsertBefore")
	}
}

func TestKeyedAndUnkeyedMix(t *testing.T) {
	old := []engine.Node{
		makeKeyedSpan("k1", "k1"),
		&engine.TextNode{Value: "unkeyed1"},
		makeKeyedSpan("k2", "k2"),
	}
	new := []engine.Node{
		&engine.TextNode{Value: "unkeyed1"},
		makeKeyedSpan("k1", "k1"),
		&engine.TextNode{Value: "unkeyed2"},
	}

	r := New()
	renderFx(r, &engine.ElementNode{Tag: "div", Children: old})
	parentID := 1
	var muts []engine.Mutation
	r.diffChildren(parentID, old, new, 0, &muts)

	createCount := 0
	removeCount := 0
	for _, m := range muts {
		if m.Type == engine.MutCreateElement {
			createCount++
		}
		if m.Type == engine.MutRemoveNode {
			removeCount++
		}
	}
	if createCount != 1 {
		t.Fatalf("expected exactly 1 create (unkeyed2), got %d", createCount)
	}
	if removeCount != 1 {
		t.Fatalf("expected exactly 1 remove (k2), got %d", removeCount)
	}
}

type fakeNode struct {
	ID       int
	ParentID int
	Tag      string
	Children []int
	attached bool
}

type fakeDOM struct {
	nodes   map[int]*fakeNode
	portals map[string]int // portal target selector -> container id (negative)
}

func newFakeDOM() *fakeDOM {
	return &fakeDOM{nodes: map[int]*fakeNode{0: {ID: 0, Tag: "#root", attached: true}}}
}

// container is the node a portal target selector resolves to, made on first
// use like a container that exists in the page shell.
func (d *fakeDOM) container(selector string) *fakeNode {
	if d.portals == nil {
		d.portals = map[string]int{}
	}
	id, ok := d.portals[selector]
	if !ok {
		id = -100 - len(d.portals)
		d.portals[selector] = id
		d.nodes[id] = &fakeNode{ID: id, Tag: selector, attached: true}
	}
	return d.nodes[id]
}

// detach removes n from its current parent's child list (a DOM move).
func (d *fakeDOM) detach(n *fakeNode) {
	if !n.attached {
		return
	}
	if p, ok := d.nodes[n.ParentID]; ok {
		for i := len(p.Children) - 1; i >= 0; i-- {
			if p.Children[i] == n.ID {
				p.Children = append(p.Children[:i], p.Children[i+1:]...)
			}
		}
	}
	n.attached = false
}

// forget drops n and its whole subtree, like goowee.js's forget.
func (d *fakeDOM) forget(n *fakeNode) {
	for _, c := range n.Children {
		if cn := d.nodes[c]; cn != nil {
			d.forget(cn)
		}
	}
	delete(d.nodes, n.ID)
}

// apply mirrors runtime/goowee.js: AppendChild only attaches a detached node;
// InsertBefore moves the node and inserts at the reference's actual parent.
func (d *fakeDOM) apply(muts []engine.Mutation) {
	for _, m := range muts {
		switch m.Type {
		case engine.MutCreateElement:
			d.nodes[m.NodeID] = &fakeNode{ID: m.NodeID, Tag: m.Val().(string)}
		case engine.MutAppendChild:
			p, c := d.nodes[m.NodeID], d.nodes[m.ChildID]
			if p != nil && c != nil && !c.attached {
				p.Children = append(p.Children, c.ID)
				c.ParentID, c.attached = p.ID, true
			}
		case engine.MutInsertBefore:
			c := d.nodes[m.ChildID]
			if c == nil {
				continue
			}
			pid := m.NodeID
			if rn := d.nodes[m.RefID]; m.RefID != 0 && rn != nil && rn.attached {
				pid = rn.ParentID
			}
			p := d.nodes[pid]
			if p == nil {
				continue
			}
			d.detach(c)
			idx := len(p.Children)
			for i, cid := range p.Children {
				if cid == m.RefID {
					idx = i
					break
				}
			}
			p.Children = append(p.Children, 0)
			copy(p.Children[idx+1:], p.Children[idx:])
			p.Children[idx] = c.ID
			c.ParentID, c.attached = p.ID, true
		case engine.MutPortalAppend:
			c := d.nodes[m.ChildID]
			if c == nil {
				continue
			}
			p := d.container(m.Val().(string))
			if c.attached && c.ParentID == p.ID {
				continue
			}
			d.detach(c)
			p.Children = append(p.Children, c.ID)
			c.ParentID, c.attached = p.ID, true
		case engine.MutRemoveNode:
			if n := d.nodes[m.NodeID]; n != nil {
				d.detach(n)
				d.forget(n)
			}
		case engine.MutSetAttribute:
		case engine.MutSetProperty:
		case engine.MutRemoveAttribute:
		}
	}
}

func (d *fakeDOM) childTags(parentID int) string {
	p, ok := d.nodes[parentID]
	if !ok {
		return ""
	}
	var s string
	for _, cid := range p.Children {
		if c, ok := d.nodes[cid]; ok {
			s += c.Tag
		}
	}
	return s
}

func TestFakeDOMKeyedProperty(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping property test in short mode")
	}
	keys := []string{"a", "b", "c", "d", "e"}
	for seed := int64(0); seed < 1000; seed++ {
		oldIdx := pickPerm(seed*2, len(keys), len(keys))
		newIdx := pickPerm(seed*2+1, len(keys), len(keys))

		oldNodes := make([]engine.Node, len(oldIdx))
		for i, ki := range oldIdx {
			oldNodes[i] = &engine.ElementNode{Tag: keys[ki], Key: keys[ki]}
		}
		newNodes := make([]engine.Node, len(newIdx))
		for i, ki := range newIdx {
			newNodes[i] = &engine.ElementNode{Tag: keys[ki], Key: keys[ki]}
		}

		r := New()
		renderFx(r, &engine.ElementNode{Tag: "div", Children: oldNodes})

		parentID := 1
		var muts []engine.Mutation
		r.diffChildren(parentID, oldNodes, newNodes, 0, &muts)

		fd := newFakeDOM()
		fd.nodes[parentID] = &fakeNode{ID: parentID, Tag: "div"}

		for _, n := range oldNodes {
			if el, ok := n.(*engine.ElementNode); ok {
				fd.nodes[el.ID] = &fakeNode{ID: el.ID, Tag: el.Tag, ParentID: parentID, attached: true}
				fd.nodes[parentID].Children = append(fd.nodes[parentID].Children, el.ID)
			}
		}

		fd.apply(muts)

		fd2 := newFakeDOM()
		fd2.nodes[parentID] = &fakeNode{ID: parentID, Tag: "div"}
		for _, n := range newNodes {
			if el, ok := n.(*engine.ElementNode); ok {
				id := el.ID
				if id == 0 {
					id = r.AllocID()
				}
				fd2.nodes[id] = &fakeNode{ID: id, Tag: el.Tag, ParentID: parentID}
				fd2.nodes[parentID].Children = append(fd2.nodes[parentID].Children, id)
			}
		}

		got := fd.childTags(parentID)
		want := fd2.childTags(parentID)
		if got != want {
			t.Fatalf("seed=%d: got %q, want %q\nold=%v new=%v muts=%v",
				seed, got, want, oldIdx, newIdx, muts)
		}
	}
}

func pickPerm(seed int64, pool, count int) []int {
	rng := seed
	perm := make([]int, pool)
	for i := 0; i < pool; i++ {
		perm[i] = i
	}
	for i := pool - 1; i > 0; i-- {
		rng = rng*1103515245 + 12345
		if rng < 0 {
			rng = -rng
		}
		j := int(rng % int64(i+1))
		perm[i], perm[j] = perm[j], perm[i]
	}
	n := int(seed%int64(pool)) + 1
	if n > pool {
		n = pool
	}
	return perm[:n]
}

func TestDuplicateKeysLoggedNotPanic(t *testing.T) {
	old := []engine.Node{
		makeKeyedSpan("dup", "first"),
	}
	new := []engine.Node{
		makeKeyedSpan("dup", "first"),
		makeKeyedSpan("dup", "second"),
	}

	r := New()
	renderFx(r, &engine.ElementNode{Tag: "div", Children: old})
	var muts []engine.Mutation
	r.diffChildren(1, old, new, 0, &muts)

	createCount := 0
	for _, m := range muts {
		if m.Type == engine.MutCreateElement {
			createCount++
		}
	}
	if createCount == 0 {
		t.Fatalf("expected at least 1 create for duplicate, got 0")
	}
}

// Shrinking an unkeyed list must emit exactly one RemoveNode per removed
// subtree (regression: surplus children were removed twice).
func TestPositionalShrinkRemovesOnce(t *testing.T) {
	old := []engine.Node{
		&engine.ElementNode{Tag: "li", Children: []engine.Node{&engine.TextNode{Value: "a"}}},
		&engine.ElementNode{Tag: "li", Children: []engine.Node{&engine.TextNode{Value: "b"}}},
		&engine.ElementNode{Tag: "li", Children: []engine.Node{&engine.TextNode{Value: "c"}}},
	}
	r := New()
	parent := &engine.ElementNode{Tag: "ul", Children: old}
	renderFx(r, parent)

	newKids := []engine.Node{
		&engine.ElementNode{Tag: "li", Children: []engine.Node{&engine.TextNode{Value: "a"}}},
	}
	var muts []engine.Mutation
	r.diffChildren(parent.ID, old, newKids, 0, &muts)

	removes := map[int]int{}
	for _, m := range muts {
		if m.Type == engine.MutRemoveNode {
			removes[m.NodeID]++
		}
	}
	for id, n := range removes {
		if n != 1 {
			t.Errorf("node %d removed %d times, want exactly 1", id, n)
		}
	}
}

// The heart of the Solid "components run once" model: a component nested in a
// scope must keep its identity — setup and effects run exactly once — even
// when the scope re-renders for an unrelated reason. Regression for the old
// behavior where every scope re-render tore down and re-ran all nested
// components.
func TestComponentPreservedAcrossScopeReRender(t *testing.T) {
	other := engine.NewSignal(0)
	setups, effectRuns, cleanups := 0, 0, 0

	scope := &engine.ScopeNode{
		Deps: []engine.SignalAccessor{other},
		Render: func() engine.Node {
			return &engine.ElementNode{Tag: "div", Children: []engine.Node{
				engine.Component("Stable", func() engine.Node {
					setups++
					hooks.OnMount(func() func() {
						effectRuns++
						return func() { cleanups++ }
					})
					return &engine.ElementNode{Tag: "span"}
				}),
				&engine.TextNode{Value: fmt.Sprintf("%d", other.Get())},
			}}
		},
	}

	r := New()
	renderFx(r, scope)
	if setups != 1 || effectRuns != 1 || cleanups != 0 {
		t.Fatalf("after mount want 1/1/0, got setups=%d effectRuns=%d cleanups=%d", setups, effectRuns, cleanups)
	}

	other.Set(1) // re-render the scope for an unrelated reason
	flushFx(r)
	if setups != 1 || effectRuns != 1 || cleanups != 0 {
		t.Fatalf("component churned on unrelated re-render: setups=%d effectRuns=%d cleanups=%d, want 1/1/0", setups, effectRuns, cleanups)
	}

	other.Set(2)
	flushFx(r)
	if setups != 1 || effectRuns != 1 || cleanups != 0 {
		t.Fatalf("component churned on 2nd re-render: setups=%d effectRuns=%d cleanups=%d, want 1/1/0", setups, effectRuns, cleanups)
	}
}

// Component added to / removed from a scope mounts (setup once) / unmounts
// (cleanup once); re-showing mounts a fresh instance.
func TestComponentMountUnmountInScope(t *testing.T) {
	shown := engine.NewSignal(true)
	setups, cleanups := 0, 0

	scope := &engine.ScopeNode{
		Deps: []engine.SignalAccessor{shown},
		Render: func() engine.Node {
			if shown.Get() {
				return engine.Component("C", func() engine.Node {
					setups++
					hooks.OnMount(func() func() { return func() { cleanups++ } })
					return &engine.ElementNode{Tag: "p"}
				})
			}
			return &engine.FragmentNode{}
		},
	}

	r := New()
	renderFx(r, scope)
	if setups != 1 || cleanups != 0 {
		t.Fatalf("after mount want 1/0, got %d/%d", setups, cleanups)
	}

	shown.Set(false) // unmount
	flushFx(r)
	if setups != 1 || cleanups != 1 {
		t.Fatalf("after unmount want 1/1, got %d/%d", setups, cleanups)
	}

	shown.Set(true) // remount, fresh instance
	flushFx(r)
	if setups != 2 || cleanups != 1 {
		t.Fatalf("after remount want 2/1, got %d/%d", setups, cleanups)
	}
}

// A fragment-rooted list (what For produces) nested in an element must attach
// its rows to that element — on initial render and on later inserts — not to
// the root. Regression for fragments orphaning / attaching to node 0.
func TestFragmentListAttachesToParent(t *testing.T) {
	order := engine.NewSignal([]int{1, 2})
	scope := &engine.ScopeNode{
		Deps: []engine.SignalAccessor{order},
		Render: func() engine.Node {
			var kids []engine.Node
			for _, id := range order.Get() {
				kids = append(kids, &engine.ElementNode{Tag: "li", Key: id})
			}
			return &engine.FragmentNode{Children: kids}
		},
	}
	ul := &engine.ElementNode{Tag: "ul", Children: []engine.Node{scope}}
	r := New()
	initMuts, _ := renderFx(r, ul)

	appended := 0
	for _, m := range initMuts {
		if m.Type == engine.MutAppendChild && m.NodeID == ul.ID {
			appended++
		}
	}
	if appended != 3 { // two rows, then the scope's end anchor
		t.Fatalf("want 2 <li> + anchor appended under <ul> on init, got %d (muts=%v)", appended, initMuts)
	}

	order.Set([]int{1, 2, 3}) // append a third
	muts := flushFx(r)
	insertedUnderUl := false
	for _, m := range muts {
		if m.Type == engine.MutInsertBefore && m.NodeID == ul.ID {
			insertedUnderUl = true
		}
		if (m.Type == engine.MutInsertBefore || m.Type == engine.MutAppendChild) && m.NodeID == 0 {
			t.Fatalf("list row wrongly placed under root: %+v", m)
		}
	}
	if !insertedUnderUl {
		t.Fatalf("expected new <li> inserted under <ul>, got %v", muts)
	}
}

// Reordering a keyed list of *components* must reuse each component (setup and
// effects run once, output DOM reused) and reorder within the real parent —
// the whole point of keyed matching for component rows.
func TestKeyedComponentListReorderPreservesIdentity(t *testing.T) {
	order := engine.NewSignal([]int{1, 2, 3})
	setups := map[int]int{}
	cleanups := map[int]int{}

	scope := &engine.ScopeNode{
		Deps: []engine.SignalAccessor{order},
		Render: func() engine.Node {
			var kids []engine.Node
			for _, id := range order.Get() {
				id := id
				c := engine.Component("Row", func() engine.Node {
					setups[id]++
					hooks.OnMount(func() func() { return func() { cleanups[id]++ } })
					return &engine.ElementNode{Tag: "li"}
				})
				c.Key = id
				kids = append(kids, c)
			}
			return &engine.FragmentNode{Children: kids}
		},
	}
	ul := &engine.ElementNode{Tag: "ul", Children: []engine.Node{scope}}
	r := New()
	initMuts, _ := renderFx(r, ul)

	outID := map[int]int{}
	for _, n := range scope.Prev.(*engine.FragmentNode).Children {
		c := n.(*engine.ComponentNode)
		outID[c.Key.(int)] = firstRoot(c.Prev)
	}
	for id := 1; id <= 3; id++ {
		if setups[id] != 1 || outID[id] == 0 {
			t.Fatalf("mount id=%d: setups=%d outID=%d", id, setups[id], outID[id])
		}
	}
	appended := map[int]bool{}
	for _, m := range initMuts {
		if m.Type == engine.MutAppendChild && m.NodeID == ul.ID {
			appended[m.ChildID] = true
		}
	}
	for id := 1; id <= 3; id++ {
		if !appended[outID[id]] {
			t.Fatalf("component row %d (node %d) not attached under <ul> on init", id, outID[id])
		}
	}

	order.Set([]int{3, 1, 2}) // reorder
	muts := flushFx(r)

	for id := 1; id <= 3; id++ {
		if setups[id] != 1 {
			t.Fatalf("component %d re-mounted on reorder: setups=%d, want 1", id, setups[id])
		}
		if cleanups[id] != 0 {
			t.Fatalf("component %d unmounted on reorder: cleanups=%d, want 0", id, cleanups[id])
		}
	}
	for _, m := range muts {
		if m.Type == engine.MutCreateElement {
			t.Fatalf("reorder created a node (should reuse all): %+v", m)
		}
	}
	// Identity preserved: each key still maps to its original output node.
	for _, n := range scope.Prev.(*engine.FragmentNode).Children {
		c := n.(*engine.ComponentNode)
		if got := firstRoot(c.Prev); got != outID[c.Key.(int)] {
			t.Fatalf("component %v output changed %d -> %d (identity lost)", c.Key, outID[c.Key.(int)], got)
		}
	}
	reorderedUnderUl := false
	for _, m := range muts {
		if m.Type == engine.MutInsertBefore && m.NodeID == ul.ID {
			reorderedUnderUl = true
		}
	}
	if !reorderedUnderUl {
		t.Fatalf("expected reorder InsertBefore under <ul>, got %v", muts)
	}
}

// The same guarantee as above, but driven through the public h.For helper and
// covering the shapes a real list UI hits: appending and removing items, not
// just reordering them. A row's component state (and its effects) must survive
// any list change that keeps its key, and a removed row must dispose exactly
// once. h/flow.go once documented the opposite as a limitation — this test
// exists so that claim can't quietly become true again.
func TestForRowComponentStateSurvivesListChanges(t *testing.T) {
	items := engine.NewSignal([]int{1, 2, 3})
	setups := map[int]int{}
	cleanups := map[int]int{}
	counts := map[int]*engine.Signal[int]{}

	tree := &engine.ElementNode{Tag: "ul", Children: []engine.Node{
		h.For(items, func(i int) int { return i }, func(i int) engine.Node {
			return engine.Component("Row", func() engine.Node {
				setups[i]++
				count, _ := hooks.UseState(0)
				counts[i] = count
				hooks.OnMount(func() func() { return func() { cleanups[i]++ } })
				return &engine.ElementNode{Tag: "li"}
			})
		}),
	}}

	r := New()
	renderFx(r, tree)
	counts[2].Set(42) // give row 2 some state to lose

	items.Set([]int{1, 2, 3, 4}) // append
	flushFx(r)
	for _, id := range []int{1, 2, 3} {
		if setups[id] != 1 || cleanups[id] != 0 {
			t.Fatalf("append churned row %d: setups=%d cleanups=%d, want 1/0", id, setups[id], cleanups[id])
		}
	}
	if got := counts[2].Get(); got != 42 {
		t.Fatalf("append lost row 2 state: got %d, want 42", got)
	}

	items.Set([]int{1, 3, 4}) // remove the middle row
	flushFx(r)
	if cleanups[2] != 1 {
		t.Fatalf("removed row 2 disposed %d times, want 1", cleanups[2])
	}
	for _, id := range []int{1, 3, 4} {
		if setups[id] != 1 || cleanups[id] != 0 {
			t.Fatalf("remove churned surviving row %d: setups=%d cleanups=%d, want 1/0", id, setups[id], cleanups[id])
		}
	}

	items.Set([]int{4, 1, 3}) // reorder
	flushFx(r)
	for _, id := range []int{1, 3, 4} {
		if setups[id] != 1 || cleanups[id] != 0 {
			t.Fatalf("reorder churned row %d: setups=%d cleanups=%d, want 1/0", id, setups[id], cleanups[id])
		}
	}
}

// A row that owns an inner scope (the expand/collapse shape) keeps that scope's
// state across list changes too — the case that pushed app authors to hoist row
// state out of For.
func TestForRowInnerScopeStateSurvivesListChanges(t *testing.T) {
	items := engine.NewSignal([]int{1, 2})
	setups := map[int]int{}
	open := map[int]*engine.Signal[bool]{}

	tree := &engine.ElementNode{Tag: "ul", Children: []engine.Node{
		h.For(items, func(i int) int { return i }, func(i int) engine.Node {
			return engine.Component("Row", func() engine.Node {
				setups[i]++
				expanded, _ := hooks.UseState(false)
				open[i] = expanded
				return &engine.ElementNode{Tag: "li", Children: []engine.Node{
					h.Show(expanded, func() engine.Node {
						return &engine.ElementNode{Tag: "p"}
					}),
				}}
			})
		}),
	}}

	r := New()
	renderFx(r, tree)
	open[1].Set(true) // expand row 1
	flushFx(r)

	items.Set([]int{1, 2, 3})
	flushFx(r)
	if setups[1] != 1 {
		t.Fatalf("row 1 setup re-ran on append: %d", setups[1])
	}
	if !open[1].Get() {
		t.Fatalf("row 1 lost its expanded state across a list change")
	}
}

// A component nested inside a keyed element row (rather than being the row
// root) is preserved by the row's reuse.
func TestNestedComponentInKeyedRowPreserved(t *testing.T) {
	items := engine.NewSignal([]int{1, 2, 3})
	setups := map[int]int{}
	cleanups := map[int]int{}

	tree := &engine.ElementNode{Tag: "ul", Children: []engine.Node{
		h.For(items, func(i int) int { return i }, func(i int) engine.Node {
			return &engine.ElementNode{Tag: "li", Children: []engine.Node{
				engine.Component("Inner", func() engine.Node {
					setups[i]++
					hooks.OnMount(func() func() { return func() { cleanups[i]++ } })
					return &engine.ElementNode{Tag: "span"}
				}),
			}}
		}),
	}}

	r := New()
	renderFx(r, tree)
	items.Set([]int{1, 2, 3, 4})
	flushFx(r)
	items.Set([]int{4, 2, 1}) // drops 3, reorders the rest
	flushFx(r)

	for _, id := range []int{1, 2, 4} {
		if setups[id] != 1 || cleanups[id] != 0 {
			t.Fatalf("row %d churned: setups=%d cleanups=%d, want 1/0", id, setups[id], cleanups[id])
		}
	}
	if cleanups[3] != 1 {
		t.Fatalf("removed row 3 disposed %d times, want 1", cleanups[3])
	}
}

// Multiple signal writes in one frame must produce a single scope re-render,
// not one per write (dirty-scope batching).
func TestSchedulerBatchesScopeReRenders(t *testing.T) {
	a := engine.NewSignal(0)
	b := engine.NewSignal(0)
	renders := 0
	scope := &engine.ScopeNode{
		Deps: []engine.SignalAccessor{a, b},
		Render: func() engine.Node {
			renders++
			return &engine.ElementNode{Tag: "div", Attrs: []engine.Attr{
				{Name: "data-v", Value: fmt.Sprintf("%d-%d", a.Get(), b.Get())},
			}}
		},
	}
	r := New()
	renderFx(r, scope)
	if renders != 1 {
		t.Fatalf("initial renders=%d, want 1", renders)
	}

	a.Set(1)
	a.Set(2)
	b.Set(5)
	if renders != 1 {
		t.Fatalf("re-render happened before flush (not batched): renders=%d", renders)
	}

	muts := flushFx(r)
	if renders != 2 {
		t.Fatalf("3 writes should batch into 1 re-render (renders=2), got renders=%d", renders)
	}
	// And the single write reflects the final state, coalesced.
	setV := 0
	for _, m := range muts {
		if m.Type == engine.MutSetAttribute && m.Key == "data-v" {
			setV++
			if m.Val() != "2-5" {
				t.Fatalf("data-v should reflect final state 2-5, got %v", m.Val())
			}
		}
	}
	if setV != 1 {
		t.Fatalf("expected a single coalesced data-v write, got %d", setV)
	}
}

// A parent scope that re-renders and removes a dirty child in the same frame
// must cancel the child's pending re-render (no re-render of a removed subtree).
func TestParentReRenderCancelsDirtyChild(t *testing.T) {
	show := engine.NewSignal(true)
	inner := engine.NewSignal(0)
	childRenders := 0

	childScope := &engine.ScopeNode{
		Deps: []engine.SignalAccessor{inner},
		Render: func() engine.Node {
			childRenders++
			return &engine.ElementNode{Tag: "span", Attrs: []engine.Attr{
				{Name: "v", Value: fmt.Sprintf("%d", inner.Get())},
			}}
		},
	}
	parent := &engine.ScopeNode{
		Deps: []engine.SignalAccessor{show},
		Render: func() engine.Node {
			if show.Get() {
				return &engine.ElementNode{Tag: "div", Children: []engine.Node{childScope}}
			}
			return &engine.ElementNode{Tag: "p"}
		},
	}
	root := &engine.ElementNode{Tag: "main", Children: []engine.Node{parent}}
	r := New()
	renderFx(r, root)
	if childRenders != 1 {
		t.Fatalf("initial child renders=%d, want 1", childRenders)
	}

	// Same frame: dirty the child, and remove it via the parent.
	inner.Set(1)
	show.Set(false)
	flushFx(r)

	if childRenders != 1 {
		t.Fatalf("child re-rendered after parent removed it: childRenders=%d, want 1", childRenders)
	}
}

func TestSVGNamespacePropagation(t *testing.T) {
	// <section><svg><g><path/></g></svg><div/></section>: the svg and its
	// descendants carry the SVG namespace on CreateElement; the div does not.
	tree := &engine.ElementNode{Tag: "section", Children: []engine.Node{
		&engine.ElementNode{Tag: "svg", Namespace: engine.SVGNamespace, Children: []engine.Node{
			&engine.ElementNode{Tag: "g", Children: []engine.Node{
				&engine.ElementNode{Tag: "path"},
			}},
		}},
		&engine.ElementNode{Tag: "div"},
	}}

	muts, _ := New().Render(tree)
	ns := map[string]string{}
	for _, m := range muts {
		if m.Type == engine.MutCreateElement {
			ns[m.Val().(string)] = m.NS
		}
	}
	for _, tag := range []string{"svg", "g", "path"} {
		if ns[tag] != engine.SVGNamespace {
			t.Errorf("<%s> should carry SVG namespace, got %q", tag, ns[tag])
		}
	}
	if ns["section"] != "" || ns["div"] != "" {
		t.Errorf("HTML elements must not be namespaced: section=%q div=%q", ns["section"], ns["div"])
	}
}

func TestRefIDSetOnRender(t *testing.T) {
	ref := &engine.Ref{}
	el := &engine.ElementNode{Tag: "input", Ref: ref}
	New().Render(el)
	if ref.ID == 0 || ref.ID != el.ID {
		t.Fatalf("ref.ID=%d should equal rendered el.ID=%d", ref.ID, el.ID)
	}
}

func TestPortalEmitsPortalAppend(t *testing.T) {
	portal := &engine.PortalNode{Target: "#modal", Children: []engine.Node{
		&engine.ElementNode{Tag: "span", Children: []engine.Node{&engine.TextNode{Value: "hi"}}},
	}}
	muts, _ := New().Render(portal)
	var appended []int
	creates := 0
	for _, m := range muts {
		switch m.Type {
		case engine.MutPortalAppend:
			appended = append(appended, m.ChildID)
			if m.Val() != "#modal" {
				t.Fatalf("portal target=%v, want #modal", m.Val())
			}
		case engine.MutCreateElement:
			creates++
		}
	}
	// The span, then the portal's end anchor after it.
	if len(appended) != 2 || appended[1] != portal.Anchor {
		t.Fatalf("want the span then the anchor (%d) appended, got %v", portal.Anchor, appended)
	}
	if creates < 2 {
		t.Fatalf("want span+text created, got %d", creates)
	}
}

func TestPortalRendersFreshDuringHydration(t *testing.T) {
	portal := &engine.PortalNode{Target: "#modal", Children: []engine.Node{
		&engine.ElementNode{Tag: "div"},
	}}
	r := New()
	r.SetHydrating(true)
	muts, _ := renderFx(r, portal)
	sawCreate, sawHydrate := false, false
	for _, m := range muts {
		switch m.Type {
		case engine.MutCreateElement:
			sawCreate = true
		case engine.MutHydrate:
			sawHydrate = true
		}
	}
	if !sawCreate {
		t.Fatal("portal content must be created fresh during hydration")
	}
	if sawHydrate {
		t.Fatal("portal content must not emit a hydrate claim (server doesn't render portals)")
	}
}

func TestErrorBoundaryCatchesInitialPanic(t *testing.T) {
	b := &engine.ErrorBoundaryNode{
		Fallback: func(err any) engine.Node {
			return &engine.ElementNode{Tag: "p", Children: []engine.Node{&engine.TextNode{Value: "fallback"}}}
		},
		Child: engine.Component("Boom", func() engine.Node { panic("boom") }),
	}
	muts, id := New().Render(b) // must not panic
	if id == 0 {
		t.Fatal("expected a fallback root node id")
	}
	found := false
	for _, m := range muts {
		if m.Type == engine.MutSetProperty && m.Key == "textContent" && m.Val() == "fallback" {
			found = true
		}
	}
	if !found {
		t.Fatal("expected the fallback to render after catching the panic")
	}
}

func TestErrorBoundaryPassesThroughWhenOK(t *testing.T) {
	b := &engine.ErrorBoundaryNode{
		Fallback: func(err any) engine.Node { return &engine.ElementNode{Tag: "p"} },
		Child:    &engine.ElementNode{Tag: "span", Children: []engine.Node{&engine.TextNode{Value: "ok"}}},
	}
	muts, _ := New().Render(b)
	for _, m := range muts {
		if m.Type == engine.MutCreateElement && m.Val() == "p" {
			t.Fatal("fallback rendered despite no panic")
		}
	}
	ok := false
	for _, m := range muts {
		if m.Type == engine.MutSetProperty && m.Val() == "ok" {
			ok = true
		}
	}
	if !ok {
		t.Fatal("child content not rendered")
	}
}

func TestReRenderPanicIsContained(t *testing.T) {
	trigger := engine.NewSignal(false)
	scope := &engine.ScopeNode{
		Deps: []engine.SignalAccessor{trigger},
		Render: func() engine.Node {
			if trigger.Get() {
				panic("re-render boom")
			}
			return &engine.ElementNode{Tag: "div"}
		},
	}
	r := New()
	renderFx(r, scope) // initial render OK
	trigger.Set(true)
	defer func() {
		if rec := recover(); rec != nil {
			t.Fatalf("Flush should contain the re-render panic, but it propagated: %v", rec)
		}
	}()
	flushFx(r) // must not panic — contained + logged
}

// #161 (FuzzDiffer): a re-render that reuses an element but drops a binding
// clears what the binding set, unless the new render sets it another way.
func TestDiffClearsDroppedBindings(t *testing.T) {
	v := engine.NewSignal(0)
	cls, on := engine.NewSignal("b0"), engine.NewSignal(true)
	scope := &engine.ScopeNode{
		Deps: []engine.SignalAccessor{v},
		Render: func() engine.Node {
			switch v.Get() {
			case 0:
				return h.Span(h.ClassS(cls), h.CheckedS(on))
			case 1:
				return h.Span(h.Text("one"))
			}
			return h.Span(h.Class("static"))
		},
	}
	r := New()
	renderFx(r, scope)
	v.Set(1)
	got := map[string]engine.Mutation{}
	for _, m := range flushFx(r) {
		got[m.Key] = m
	}
	if m := got["class"]; m.Type != engine.MutRemoveAttribute {
		t.Fatalf("the bound class wasn't removed: %+v", got)
	}
	if m := got["checked"]; m.Type != engine.MutSetProperty || m.Value != false {
		t.Fatalf("the bound checked property wasn't reset: %+v", got)
	}
	v.Set(0)
	flushFx(r)
	v.Set(2) // bound class → static class: set, not removed
	for _, m := range flushFx(r) {
		if m.Key == "class" && m.Type == engine.MutRemoveAttribute {
			t.Fatal("a static class replacing a bound one was removed")
		}
	}
}

// A dropped targeted binding must clear only what it set: a toggled class
// stays a classList.toggle, and a single CSS property is cleared by name.
func TestDiffClearsDroppedTargetedBindings(t *testing.T) {
	v := engine.NewSignal(0)
	on := engine.NewSignal(true)
	scope := &engine.ScopeNode{
		Deps: []engine.SignalAccessor{v},
		Render: func() engine.Node {
			if v.Get() == 0 {
				return h.Span(h.Class("kept"), h.ClassIf("gone", on), h.StylePx("top", engine.NewSignal(4.0)))
			}
			return h.Span(h.Class("kept"))
		},
	}
	r := New()
	renderFx(r, scope)
	v.Set(1)
	var classCleared, styleCleared bool
	for _, m := range flushFx(r) {
		if m.Type == engine.MutToggleClass && m.Key == "gone" && m.Value == false {
			classCleared = true
		}
		if m.Type == engine.MutSetStyle && m.Key == "top" && m.Value == "" {
			styleCleared = true
		}
		if m.Type == engine.MutRemoveAttribute && m.Key == "class" {
			t.Fatal("dropping a targeted binding removed the whole class attribute")
		}
	}
	if !classCleared || !styleCleared {
		t.Fatalf("dropped targeted bindings not cleared: class=%v style=%v", classCleared, styleCleared)
	}
}

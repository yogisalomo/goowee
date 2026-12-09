package h

import (
	"github.com/yogisalomo/goowee/core"
	"github.com/yogisalomo/goowee/hooks"
	"github.com/yogisalomo/goowee/internal/engine"
)

// El builds an element with any tag name. The named constructors (Div, Span,
// Button, …) call it; use it for tags that have none, such as custom elements.
func El(tag string, items ...core.Item) core.Node { return el(tag, items...) }

func el(tag string, items ...core.Item) *engine.ElementNode {
	el := &engine.ElementNode{Tag: tag}
	for _, it := range items {
		if it != nil {
			it.Apply(el)
		}
	}
	return el
}

// Fragment groups nodes without a wrapper element: its children render in its
// place. Fragment() with no children renders nothing; Empty is the same node
// under a name that says so.
func Fragment(children ...core.Node) core.Node {
	return &engine.FragmentNode{Children: children}
}

// Empty is a node that renders nothing — the "nothing here" return value of a
// function that returns core.Node:
//
//	func badge(n int) core.Node {
//	    if n == 0 {
//	        return Empty()
//	    }
//	    return Span(Class("badge"), Textf("%d", n))
//	}
//
// It is Fragment() with no children. (Group returns a core.Item, which isn't
// a core.Node.)
func Empty() core.Node { return &engine.FragmentNode{} }

// Ref creates a handle to an element's DOM node. Attach it with RefTo and call
// ref.Focus()/Blur()/Click()/ScrollIntoView() from handlers or effects.
func Ref() *core.Ref { return &core.Ref{} }

// RefTo attaches ref to an element (nil ref is a no-op).
func RefTo(ref *core.Ref) core.Item {
	if ref == nil {
		return nil
	}
	return refItem{ref}
}

type refItem struct{ ref *core.Ref }

func (r refItem) Apply(el *engine.ElementNode) { el.Ref = r.ref }

// Portal renders children into a different DOM container (a modal or tooltip
// outside the current subtree). target is a CSS selector, e.g. "#modal-root".
// Portals are client-side. On a re-render their content is reconciled like
// any children, so state inside a portal survives (ADR-017).
func Portal(target string, children ...core.Node) core.Node {
	return &engine.PortalNode{Target: target, Children: children}
}

// ErrorBoundary renders child, but if rendering it panics, renders
// fallback(err) instead so the failure doesn't blank the page. Use it around
// a feature or route subtree. See ADR-018 for what it does and doesn't catch.
//
//	h.ErrorBoundary(
//	    func(err any) core.Node { return P(Text("Something went wrong.")) },
//	    riskyView(),
//	)
func ErrorBoundary(fallback func(err any) core.Node, child core.Node) core.Node {
	return &engine.ErrorBoundaryNode{Fallback: fallback, Child: child}
}

func Key(k any) core.Item { return keyItem{k} }

type keyItem struct{ k any }

func (k keyItem) Apply(el *engine.ElementNode) { el.Key = k.k }

// Transition animates an element when it is inserted or removed by Show,
// Switch, For, a route change or any other reactive diff. The runtime adds the
// class "<name>-enter" on insertion (and removes it on the next frame) and
// "<name>-leave" before removing the element, waiting for transitionend or
// animationend (with a timeout) before it finally removes it. A leaving node
// is inert: it can't receive events. The user stylesheet defines what the two
// classes look like, e.g.
//
//	.fade-enter, .fade-leave { opacity: 0; transition: opacity 180ms; }
//
// Under prefers-reduced-motion the runtime removes nodes at once. gooweetest
// also removes at once and records the request via Screen.Transitions.
//
// Put Transition on the root element of the content that Show/Switch/For
// inserts or removes — the node whose lifetime is being animated:
//
//	Show(visible, func() core.Node {
//	    return Div(Transition("fade"), Text("panel"))
//	})
func Transition(name string) core.Item { return transitionItem{name} }

type transitionItem struct{ name string }

func (t transitionItem) Apply(el *engine.ElementNode) {
	if el == nil || t.name == "" {
		return
	}
	el.Transition = t.name
	attrItem{name: "data-goowee-transition", value: t.name}.Apply(el)
}

// Dynamic marks an element's subtree as non-deterministic between server and
// client (e.g. dates, locale, per-request content). Hydration then re-applies
// its attributes/properties/text so the client value wins, instead of trusting
// the server-rendered value. Use it sparingly — see ADR-016.
func Dynamic() core.Item { return dynamicItem{} }

type dynamicItem struct{}

func (dynamicItem) Apply(el *engine.ElementNode) { el.Dynamic = true }

func If(cond bool, item core.Item) core.Item {
	if cond {
		return item
	}
	return nil
}

func IfElse(cond bool, a, b core.Item) core.Item {
	if cond {
		return a
	}
	return b
}

// Group bundles items — attributes, props, events, children — into one item
// that applies them all, e.g. to return several from a helper. It is a
// core.Item, not a core.Node: to group nodes into one node, use Fragment, and
// to render nothing, Empty.
func Group(items ...core.Item) core.Item { return groupItem(items) }

type groupItem []core.Item

func (g groupItem) Apply(el *engine.ElementNode) {
	for _, it := range g {
		if it != nil {
			it.Apply(el)
		}
	}
}

func Map[T any](xs []T, fn func(T) core.Item) core.Item {
	g := make(groupItem, 0, len(xs))
	for _, x := range xs {
		g = append(g, fn(x))
	}
	return g
}

// Raw renders a pre-rendered HTML string into the DOM, inside a <div>,
// without parsing it into individual element nodes. Use for markdown output,
// CMS content, or other HTML generated elsewhere. Raw is static; RawS follows
// a signal.
//
// WARNING: The HTML is inserted as-is. Do not use with untrusted input without
// sanitization (e.g. bluemonday). The node does not participate in
// reconciliation — the entire content is replaced on re-render.
func Raw(html string) core.Node {
	return &engine.RawNode{HTML: html}
}

// RawS is Raw that follows sig: when sig changes, the wrapper <div> keeps its
// place and its content is replaced with the new HTML (nothing happens when
// the HTML is unchanged). Use it for HTML that changes after mount, such as a
// rendered message body whose state changes. The same warning as Raw applies:
// sanitize untrusted input.
func RawS(sig *core.Signal[string]) core.Node {
	return hooks.UseScope(func() core.Node { return Raw(sig.Get()) }, sig)
}

// Nodes adapts a []core.Node into items so a slice of already-built nodes
// can be spread into an element constructor: El("div", Nodes(children)...).
// Every core.Node is already a core.Item; this just changes the slice type.
func Nodes(ns []core.Node) []core.Item {
	items := make([]core.Item, len(ns))
	for i, n := range ns {
		items[i] = n
	}
	return items
}

type attrItem struct{ name, value string }

func (a attrItem) Apply(el *engine.ElementNode) {
	for i := range el.Attrs {
		if el.Attrs[i].Name == a.name {
			if a.name == "class" {
				el.Attrs[i].Value += " " + a.value
			} else {
				el.Attrs[i].Value = a.value
			}
			return
		}
	}
	el.Attrs = append(el.Attrs, engine.Attr{Name: a.name, Value: a.value})
}

type propItem struct {
	name  string
	value any
}

func (p propItem) Apply(el *engine.ElementNode) {
	el.Props = append(el.Props, engine.Prop{Name: p.name, Value: p.value})
}

type bindItem struct {
	target engine.BindTarget
	name   string
	sig    core.SignalAccessor
	unit   string
}

func (b bindItem) Apply(el *engine.ElementNode) {
	el.Binds = append(el.Binds, engine.Bind{Target: b.target, Name: b.name, Signal: b.sig, Unit: b.unit})
}

type handlerItem struct{ h engine.Handler }

func (hi handlerItem) Apply(el *engine.ElementNode) {
	el.Handlers = append(el.Handlers, hi.h)
}

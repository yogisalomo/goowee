package core

import "github.com/yogisalomo/goowee/internal/engine"

// Node is a piece of UI: an element, text, a fragment, a component, a control
// flow node such as h.Show or h.For. Build nodes with the h package and the
// functions here, and pass them around as Node. Nodes are opaque: only goowee
// creates and reads them.
//
// A Node can also stand where an Item goes, as a child of an element.
type Node = engine.Node

// Item is what an element constructor takes: an attribute, a property,
// a binding, an event handler, a key or a child node. The h package makes
// them.
type Item = engine.Item

// Component is a stateful piece of UI. render runs once, when the component
// mounts; the hooks it calls (hooks.UseState, hooks.UseEffect, …) belong to
// this instance and live until it unmounts. name identifies the component in
// dev tools and, with a key (SetKey), tells instances apart when a parent
// renders again.
//
//	func Counter() core.Node {
//	    return core.Component("Counter", func() core.Node {
//	        count, setCount := hooks.UseState(0)
//	        return h.Button(h.OnClick(func() { setCount(count.Get() + 1) }), h.TextS(count))
//	    })
//	}
func Component(name string, render func() Node) Node { return engine.Component(name, render) }

// ComponentWithProps is a component whose parent can hand it new inputs.
// render runs once, at mount, and receives the props as a signal. When a later
// render of the parent produces the same component (same name and key) with
// different props, the mounted instance is kept (its state and effects
// survive) and the props signal is set to the new value, so everything bound
// to it or derived from it updates:
//
//	func UserCard(u User) core.Node {
//	    return core.ComponentWithProps("UserCard", u, func(p *core.Signal[User]) core.Node {
//	        expanded, setExpanded := hooks.UseState(false) // survives prop changes
//	        name := core.Derive(p, func(u User) string { return u.Name })
//	        return h.Div(h.TextS(name), …)
//	    })
//	}
//
// A plain Component keeps whatever values it was called with at mount; use
// this when those values can change, or give the component a key to remount
// it. Props are compared like signal values: == for comparable types, and
// always "changed" for slices, maps and funcs (pass a comparable struct to
// avoid needless updates).
func ComponentWithProps[P any](name string, props P, render func(props *Signal[P]) Node) Node {
	return engine.ComponentWithProps(name, props, render)
}

// SetKey sets the reconciliation key on an element or a component and returns
// it, so a keyed node can be built inline:
//
//	return core.SetKey(Card(m), m.ID) // remounts when m.ID changes
//
// Other nodes have no key and are returned unchanged. h.For and h.VirtualList
// use it, so keyed rows keep their identity across reorders.
func SetKey(n Node, key any) Node { return engine.SetKey(n, key) }

// Context is a typed value that a subtree provides to everything below it, for
// dependencies that would otherwise be threaded through every component layer
// or kept in a package-level signal: the session, an API client, the theme,
// the locale.
//
//	var Session = core.NewContext(Session{Anonymous: true})
//
//	// near the root, per request on the server:
//	Session.Provide(core.NewSignal(current), App())
//
//	// anywhere below:
//	func Greeting() core.Node {
//	    return Session.Use(func(s *core.Signal[Session]) core.Node {
//	        return P(Textf("Hello, %s", core.Derive(s, func(s Session) string { return s.Name })))
//	    })
//	}
//
// Methods:
//   - Provide(value, children...) renders children with value as the
//     context's value for every consumer below them, until a nearer Provide of
//     the same context shadows it. Keep providing the same signal and change
//     its value to update consumers.
//   - Use(render) renders render with the signal the nearest Provide supplies,
//     or the default given to NewContext when there is none. The default is a
//     shared signal: read it, don't Set it.
//
// The value is a signal, so consumers bind it and update when it changes.
// Lookup happens in the renderer's walk, so concurrent server renders never
// see each other's values.
type Context[T any] = engine.Context[T]

// NewContext creates a context whose consumers get def when no provider is
// above them.
func NewContext[T any](def T) *Context[T] { return engine.NewContext(def) }

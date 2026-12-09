package walker

import (
	"github.com/yogisalomo/goowee/internal/engine"
	"github.com/yogisalomo/goowee/internal/runtime"
)

// Walker assigns sequential IDs and traverses a engine.Node tree, calling the
// Visitor for each node. Both DOM and SSR renderers use the same walker,
// guaranteeing identical node IDs by construction.
type Walker struct {
	ids *int     // the next id to allocate; shared by walkers that ShareIDs
	ctx *Context // context values in scope at this point of the walk
}

// Context is the chain of context values in scope at a point of a walk,
// innermost first. It is immutable, so a renderer can keep one (for a
// scope's later re-renders) and restore it with SetContext. nil is the root:
// nothing provided.
type Context struct {
	key, value any
	parent     *Context
}

// lookup is the nearest value provided for key, or def.
func (c *Context) lookup(key, def any) any {
	for ; c != nil; c = c.parent {
		if c.key == key {
			return c.value
		}
	}
	return def
}

// with is c plus p's value, innermost.
func (c *Context) with(p *engine.ContextValue) *Context {
	if p == nil {
		return c
	}
	return &Context{key: p.Key, value: p.Value, parent: c}
}

// Provided is a context chain holding only p: a value a renderer provides to
// the whole tree without a provider node (no scope, so no extra node id).
func Provided(p *engine.ContextValue) *Context { return (*Context)(nil).with(p) }

// Context returns the context values in scope at this point of the walk.
func (w *Walker) Context() *Context { return w.ctx }

// SetContext makes c the context values in scope, e.g. to re-render a scope
// where it was mounted.
func (w *Walker) SetContext(c *Context) { w.ctx = c }

// ScopeContent renders a scope's content: a context consumer's render with
// the nearest provided value, otherwise the scope's render.
func (w *Walker) ScopeContent(sn *engine.ScopeNode) engine.Node {
	if use := sn.Consumes; use != nil {
		return use.Render(w.ctx.lookup(use.Key, use.Default))
	}
	return engine.RenderScope(sn)
}

// WithProvided runs fn with sn's provided value (if any) in scope, restoring
// the previous values afterwards, panic or not.
func (w *Walker) WithProvided(sn *engine.ScopeNode, fn func()) {
	if sn.Provides == nil {
		fn()
		return
	}
	outer := w.ctx
	w.ctx = outer.with(sn.Provides)
	defer func() { w.ctx = outer }()
	fn()
}

func New() *Walker {
	next := 1
	return &Walker{ids: &next}
}

func (w *Walker) Reset() {
	*w.counter() = 1
	w.ctx = nil
}

// ShareIDs makes w allocate from other's id counter, so several renderers
// (one per mounted root) never hand out the same node id.
func (w *Walker) ShareIDs(other *Walker) { w.ids = other.counter() }

func (w *Walker) counter() *int {
	if w.ids == nil { // a zero Walker
		next := 1
		w.ids = &next
	}
	return w.ids
}

func (w *Walker) AllocID() int {
	c := w.counter()
	id := *c
	*c++
	return id
}

// NextID returns the id the next AllocID will hand out. Ids are sequential, so
// the ids allocated by a walk are exactly [NextID before, NextID after).
func (w *Walker) NextID() int { return *w.counter() }

// Visitor is implemented by DOM and SSR renderers. Each method receives the
// node (with its ID already set for element/text nodes) and a walkChild func
// that walks a single child node and returns its root ID.
// Reserver is an optional Visitor method: the walker calls Reserve with a
// component's or scope's content just before walking it, so a renderer can
// size its output for the whole subtree at once instead of growing it node
// by node (#203).
type Reserver interface {
	Reserve(n engine.Node)
}

type Visitor interface {
	VisitElement(id int, el *engine.ElementNode, walkChild func(engine.Node) int)
	VisitText(id int, tn *engine.TextNode)
	VisitFragment(fn *engine.FragmentNode, walkChild func(engine.Node) int)
	VisitPortal(pn *engine.PortalNode, walkChild func(engine.Node) int)
	VisitMetadata(mn *engine.MetadataNode, walkChild func(engine.Node) int)
	VisitErrorBoundary(ebn *engine.ErrorBoundaryNode, walkInner func() int) int
	VisitComponentEnter(cn *engine.ComponentNode)
	VisitComponentLeave(cn *engine.ComponentNode, innerID int)
	VisitScopeEnter(sn *engine.ScopeNode)
	// VisitScopeLeave runs after the scope's content is walked and its end
	// anchor id (sn.Anchor) allocated; its return value is the scope's id as
	// seen by the parent (0 when the visitor attached the content itself).
	VisitScopeLeave(sn *engine.ScopeNode, innerID int) int
	VisitRaw(id int, rn *engine.RawNode)
}

func (w *Walker) Walk(n engine.Node, v Visitor) int {
	n = engine.FlatTree(n)
	switch node := n.(type) {
	case *engine.ElementNode:
		if node == nil {
			return 0
		}
		id := w.AllocID()
		node.ID = id
		if node.Ref != nil {
			node.Ref.ID = id
		}
		v.VisitElement(id, node, func(child engine.Node) int {
			return w.Walk(child, v)
		})
		return id

	case *engine.TextNode:
		if node == nil {
			return 0
		}
		id := w.AllocID()
		node.ID = id
		v.VisitText(id, node)
		return id

	case *engine.FragmentNode:
		if node == nil {
			return 0
		}
		v.VisitFragment(node, func(child engine.Node) int {
			return w.Walk(child, v)
		})
		return 0

	case *engine.ComponentNode:
		if node == nil {
			return 0
		}
		v.VisitComponentEnter(node)
		frame := runtime.PushComponent()
		inner := engine.FlatTree(node.Render())
		if r, ok := v.(Reserver); ok {
			r.Reserve(inner)
		}
		id := w.Walk(inner, v)
		runtime.PopComponent()
		node.Prev = inner
		node.Frame = frame
		v.VisitComponentLeave(node, id)
		return id

	case *engine.ScopeNode:
		if node == nil {
			return 0
		}
		v.VisitScopeEnter(node)
		inner := engine.FlatTree(w.ScopeContent(node))
		if r, ok := v.(Reserver); ok {
			r.Reserve(inner)
		}
		var id int
		w.WithProvided(node, func() { id = w.Walk(inner, v) })
		node.Prev = inner
		// The end anchor is allocated after the content, in both renderers, so
		// SSR and client ids stay in parity.
		node.Anchor = w.AllocID()
		return v.VisitScopeLeave(node, id)

	case *engine.PortalNode:
		if node == nil {
			return 0
		}
		// The end anchor is allocated here, in both renderers, so ids after a
		// portal stay in SSR/client parity (the server renders no portal).
		node.Anchor = w.AllocID()
		v.VisitPortal(node, func(child engine.Node) int {
			return w.Walk(child, v)
		})
		return 0

	case *engine.MetadataNode:
		if node == nil {
			return 0
		}
		v.VisitMetadata(node, func(child engine.Node) int {
			return w.Walk(child, v)
		})
		return 0

	case *engine.ErrorBoundaryNode:
		if node == nil {
			return 0
		}
		return v.VisitErrorBoundary(node, func() int {
			return w.Walk(node.Child, v)
		})

	case *engine.RawNode:
		if node == nil {
			return 0
		}
		id := w.AllocID()
		node.ID = id
		v.VisitRaw(id, node)
		return id
	}
	return 0
}

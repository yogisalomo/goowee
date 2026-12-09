package engine

type Node interface {
	nodeMarker()
	Apply(el *ElementNode)
}

type ElementNode struct {
	ID       int
	Tag      string
	Key      any
	Ref      *Ref
	Attrs    []Attr
	Props    []Prop
	Binds    []Bind
	Handlers []Handler
	Children []Node
	// Dynamic marks a subtree as non-deterministic (its server and client
	// output may differ — dates, locale, random). During hydration the nodes
	// are still claimed, but their attributes/properties/text are re-applied
	// so the client value wins. See h.Dynamic and ADR-016.
	Dynamic bool
	// Namespace is the XML namespace URI for this element (e.g. SVG). Empty for
	// ordinary HTML. Descendants inherit it, so only the subtree root (e.g. the
	// <svg>) needs it set. The DOM backend creates namespaced elements with
	// createElementNS. See h.Svg.
	Namespace string
	// Transition names the enter/leave animation applied when this element is
	// inserted or removed by a reactive control flow node (Show/Switch/For).
	// The runtime adds "<name>-enter" on insert and "<name>-leave" before
	// removing the element. See h.Transition.
	Transition string
}

// SVGNamespace is the XML namespace URI for SVG elements.
const SVGNamespace = "http://www.w3.org/2000/svg"

func (e *ElementNode) nodeMarker() {}

type Attr struct {
	Name  string
	Value string
}

type Prop struct {
	Name  string
	Value any
}

type BindTarget int

const (
	BindToProp BindTarget = iota
	BindToAttr
	BindToClass       // a bool signal toggles one class, leaving others alone
	BindToStyle       // set one CSS property, leaving the others alone
	BindToSelectMulti // keep a <select multiple>'s selected options in sync
	BindToAttrText    // like BindToAttr, but false bools write "false" (old BindAttr behavior)
)

type Bind struct {
	Target BindTarget
	Name   string
	Signal SignalAccessor
	// Unit is appended to numeric style values by the DOM renderer ("px" for
	// StylePx). It is unused by the other targets.
	Unit string
}

type Handler struct {
	Event   string
	Fn      func(EventData)
	Options HandlerOptions
}

type HandlerOptions struct {
	PreventDefault  bool
	StopPropagation bool
	SelectOnFocus   bool // select all text when the element receives focus
	// PreventWhen cancels the event's default action when it matches, decided
	// by the browser runtime before Go runs (h.PreventDefaultWhen, #158).
	PreventWhen EventFilter
}

type Item interface {
	Apply(el *ElementNode)
}

func (e *ElementNode) Apply(parent *ElementNode) {
	if e == nil {
		return
	}
	parent.Children = append(parent.Children, e)
}

func (t *TextNode) Apply(parent *ElementNode) {
	if t == nil {
		return
	}
	parent.Children = append(parent.Children, t)
}

func (f *FragmentNode) Apply(parent *ElementNode) {
	if f == nil {
		return
	}
	parent.Children = append(parent.Children, f)
}

func (c *ComponentNode) Apply(parent *ElementNode) {
	if c == nil {
		return
	}
	parent.Children = append(parent.Children, c)
}

func (s *ScopeNode) Apply(parent *ElementNode) {
	if s == nil {
		return
	}
	parent.Children = append(parent.Children, s)
}

type TextNode struct {
	ID    int
	Value any
}

func (t *TextNode) nodeMarker() {}

type FragmentNode struct {
	Children []Node
}

func (f *FragmentNode) nodeMarker() {}

// PortalNode renders its children into a different container in the DOM — a
// modal or tooltip that lives outside the current subtree. Target is a CSS
// selector resolved at apply time. Portals are client-side: they are not
// server-rendered, and their content is created fresh (not hydrated). On a
// re-render the children are reconciled in place, like any child list, so
// components and DOM state inside a portal survive; a changed Target rebuilds
// the content in the new container. See ADR-017.
type PortalNode struct {
	Target   string
	Children []Node
	// Anchor is the id of the portal's end marker — an empty comment the
	// renderer keeps right after the portal's content in the target, so
	// re-rendered content lands in place even when several portals share a
	// container.
	Anchor int
}

func (p *PortalNode) nodeMarker() {}
func (p *PortalNode) Apply(el *ElementNode) {
	if p == nil {
		return
	}
	el.Children = append(el.Children, p)
}

// ErrorBoundaryNode renders Child, but if rendering Child panics it renders
// Fallback(err) instead — so a failure in one subtree shows a message rather
// than blanking the page. See h.ErrorBoundary / ADR-018. Update-time panics in
// the subtree are contained (the subtree keeps its previous state) but do not
// switch to the fallback; fallback is for render-time failures.
type ErrorBoundaryNode struct {
	Fallback func(err any) Node
	Child    Node
	Prev     Node // what is currently rendered (Child's tree, or the fallback)
}

func (e *ErrorBoundaryNode) nodeMarker() {}
func (e *ErrorBoundaryNode) Apply(parent *ElementNode) {
	if e == nil {
		return
	}
	parent.Children = append(parent.Children, e)
}

// MetadataNode collects children that should be injected into the document
// <head> (title, meta, link, script, etc.). It renders nothing in the body:
// SSR collects its children into a separate head HTML buffer; the DOM
// renderer injects them into document.head via mutations. Use h.Metadata.
type MetadataNode struct {
	Children []Node
}

func (m *MetadataNode) nodeMarker() {}
func (m *MetadataNode) Apply(parent *ElementNode) {
	if m == nil {
		return
	}
	parent.Children = append(parent.Children, m)
}

// ComponentFrame tracks a component's hook state, lifcycle disposers, and
// position in the component tree. Created by PushComponent / destroyed by
// PopComponent, which live in internal/runtime.
type ComponentFrame struct {
	Path        string
	Parent      *ComponentFrame
	Children    []*ComponentFrame
	RootNodeIDs []int
	Hooks       []any
	Disposers   []func()
}

type ComponentNode struct {
	Name   string
	Key    any // identity with Name: a different key remounts; nil = unkeyed
	Render func() Node
	Prev   Node
	Frame  *ComponentFrame

	// Set by ComponentWithProps: the props this node was built with, and (once
	// mounted) how to deliver new props to the mounted instance.
	props    any
	hasProps bool
	setProps func(any)
}

// HasProps reports whether the component was built with ComponentWithProps,
// i.e. whether a mounted instance can receive new props without remounting.
func (c *ComponentNode) HasProps() bool { return c != nil && c.hasProps }

// Adopt is used by renderers when a re-render of the parent produces c in the
// position of the mounted prev (same name and key): c takes over prev's frame
// and rendered tree, so setup does not run again. For a ComponentWithProps,
// c's props are delivered to the mounted instance through its props signal.
func (c *ComponentNode) Adopt(prev *ComponentNode) {
	c.Frame, c.Prev = prev.Frame, prev.Prev
	c.setProps = prev.setProps
	if c.hasProps && c.setProps != nil {
		c.setProps(c.props)
	}
}

// SetKey sets the reconciliation key on a node that carries one (elements and
// components) and returns n, so a keyed node can be built inline:
//
//	return core.SetKey(Card(m), m.ID) // remounts when m.ID changes
//
// Other node types have no key and are returned unchanged. List helpers (For,
// VirtualList) use it so keyed matching preserves identity across reorders
// regardless of whether rows are elements or components.
func SetKey(n Node, key any) Node {
	switch v := n.(type) {
	case *ElementNode:
		if v != nil {
			v.Key = key
		}
	case *ComponentNode:
		if v != nil {
			v.Key = key
		}
	}
	return n
}

func (c *ComponentNode) nodeMarker() {}

func Component(name string, render func() Node) *ComponentNode {
	return &ComponentNode{Name: name, Render: render}
}

type ScopeNode struct {
	Render func() Node
	Deps   []SignalAccessor
	Prev   Node
	Unsubs []func()
	// Anchor is the id of the scope's end marker — an empty comment node the
	// renderer keeps right after the scope's content, so re-rendered content
	// (even several roots, or none) is always inserted in the right place.
	Anchor int
	// Provides makes the scope a context provider (Context.Provide): its
	// content renders with Provides.Value in scope for Provides.Key.
	Provides *ContextValue
	// Consumes makes the scope a context consumer (Context.Use): its content
	// is Consumes.Render of the nearest provided value, in place of Render.
	Consumes *ContextUse
	// Patch, if set, is tried first when a dependency changes: it changes the
	// mounted content through p (mount one child, remove one, move one) and
	// returns true, or returns false, without touching p, to have the scope
	// rendered again as usual. h.ForList uses it (#140).
	Patch func(p ScopePatcher) bool
}

// ScopePatcher changes a mounted scope's content in place (ScopeNode.Patch).
// Indexes are positions among the content's children.
type ScopePatcher interface {
	Len() int
	Insert(index int, n Node) // mount n at index
	Remove(index int)         // unmount the child at index
	Move(from, to int)        // move the child at from so it ends up at to
}

func (s *ScopeNode) nodeMarker() {}

var VoidElements = map[string]bool{
	"br": true, "hr": true, "img": true, "input": true, "source": true,
	"track": true, "wbr": true, "area": true, "col": true, "embed": true,
	// Head void elements — rendered by h.Metadata; must self-close, not emit
	// a stray </meta>/</link>/</base>.
	"meta": true, "link": true, "base": true, "param": true,
}

// FlatTree collapses the fragments among n's children (recursively, for
// fragments nested in fragments) into n's own child list, so the renderer never
// has to place a fragment (which has no single DOM node). It is shallow: an
// element child is flattened when the renderer reaches it, so re-flattening a
// reused subtree (a cached list row) costs nothing. ComponentNode and ScopeNode
// pass through untouched: they are reconciled lazily by the renderer.
func FlatTree(n Node) Node {
	switch v := n.(type) {
	case *ElementNode:
		v.Children = flattenChildren(v.Children)
		return v
	case *FragmentNode:
		v.Children = flattenChildren(v.Children)
		return v
	case *PortalNode:
		v.Children = flattenChildren(v.Children)
		return v
	default:
		return n
	}
}

func flattenChildren(children []Node) []Node {
	flatAlready := true
	for _, c := range children {
		if _, frag := c.(*FragmentNode); frag || c == nil {
			flatAlready = false
			break
		}
	}
	if flatAlready {
		return children // the common case: no allocation
	}
	flat := make([]Node, 0, len(children))
	for _, child := range children {
		switch c := child.(type) {
		case nil:
		case *FragmentNode:
			if c != nil {
				flat = append(flat, flattenChildren(c.Children)...)
			}
		default:
			flat = append(flat, child)
		}
	}
	return flat
}

// RawNode holds a pre-rendered HTML string that is inserted verbatim into the
// DOM. It does not participate in child reconciliation — the entire content is
// replaced when the HTML changes. Use for markdown output, CMS content, or any
// HTML that doesn't need reactive updates.
type RawNode struct {
	HTML string
	ID   int
}

func (r *RawNode) nodeMarker() {}

func (r *RawNode) Apply(parent *ElementNode) {
	if r == nil {
		return
	}
	parent.Children = append(parent.Children, r)
}

// HookDisposer is a hook state that holds resources until its component
// unmounts (UseEffect's subscriptions and cleanup). RunFrameCleanup calls
// DisposeHook on every hook in the frame that implements it.
type HookDisposer interface{ DisposeHook() }

// DisposeFrameTree disposes f and every frame below it, children first. Used
// when a subtree is abandoned without a node tree to walk: an error boundary
// discarding the part of its child that rendered before a panic.
func DisposeFrameTree(f *ComponentFrame) {
	if f == nil {
		return
	}
	for _, c := range f.Children {
		DisposeFrameTree(c)
	}
	f.Children = nil
	RunFrameCleanup(f)
}

// RunFrameCleanup disposes a single frame's own resources: registered
// disposers (signal subscriptions from Computed and Watch, scope teardowns)
// and effect cleanups. It does not recurse into child frames: the renderer
// walks the node tree when unmounting a subtree and cleans each component
// frame it reaches, so recursing here would dispose twice.
func RunFrameCleanup(frame *ComponentFrame) {
	for _, disposer := range frame.Disposers {
		disposer()
	}
	frame.Disposers = nil
	for _, hook := range frame.Hooks {
		if d, ok := hook.(HookDisposer); ok {
			d.DisposeHook()
		}
	}
}

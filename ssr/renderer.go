package ssr

import (
	"fmt"
	"strings"

	"github.com/yogisalomo/goowee/core"

	"github.com/yogisalomo/goowee/internal/engine"
	"github.com/yogisalomo/goowee/internal/runtime"
	"github.com/yogisalomo/goowee/internal/walker"
)

// Renderer renders a node tree to HTML. Use one Renderer per render (they are
// cheap); separate renders may run concurrently (ADR-024).
type Renderer struct {
	walker.Walker
	headBuf strings.Builder
}

func New() *Renderer {
	return &Renderer{Walker: *walker.New()}
}

func (r *Renderer) Reset() {
	r.Walker.Reset()
	r.headBuf.Reset()
}

// Render returns the body HTML of n and the <head> HTML its Metadata produced.
// Effects don't run on the server, and no lock is held: concurrent requests
// render in parallel.
func (r *Renderer) Render(n core.Node) (body, head string) {
	return r.renderWith(n, nil)
}

// renderWith renders n with provided in scope for the whole tree, without a
// provider node, so node ids match a client that renders n alone.
func (r *Renderer) renderWith(n core.Node, provided *engine.ContextValue) (body, head string) {
	runtime.ServerRender(func() {
		r.Reset()
		if provided != nil {
			r.Walker.SetContext(walker.Provided(provided))
		}
		var buf strings.Builder
		// The marker says "goowee rendered this, hydrate it" (ADR-033): the
		// runtime looks for it as the container's first node and removes it.
		buf.WriteString(HydrationMarker)
		v := &ssrVisitor{r: r, buf: &buf, selected: make(map[int][]string)}
		r.Walker.Walk(n, v)
		body = buf.String()
		head = r.headBuf.String()
	})
	return
}

// HydrationMarker opens every server-rendered body. The client hydrates a
// container whose first node is this comment, claiming the server's nodes in
// document order (ADR-033), and renders from scratch otherwise.
const HydrationMarker = "<!--goowee-->"

// The other comments positional hydration needs (ADR-033). Everything else
// is claimed by position, so elements carry no ids and text no markers.
const (
	// textSeparator goes between two adjacent text nodes, which the HTML
	// parser would otherwise merge into one.
	textSeparator = "<!---->"
	// emptyText stands for an empty text node, which has no markup.
	emptyText = "<!--t-->"
	// scopeEnd is a scope's end anchor, which stays in the DOM.
	scopeEnd = "<!--/-->"
)

// rawTextElements hold text only: a comment inside one would be text.
var rawTextElements = map[string]bool{"textarea": true, "title": true, "script": true, "style": true, "xmp": true}

// ssrVisitor implements walker.Visitor for the SSR renderer.
type ssrVisitor struct {
	r        *Renderer
	buf      *strings.Builder
	silent   bool             // when true, VisitElement/VisitText don't write to buffer
	selectID int              // the <select> whose <option> children we're walking
	selected map[int][]string // select node id -> initially selected option values
	// lastText is set when the last thing written was a text node's text, so
	// a text node right after it needs a separator.
	lastText bool
	rawText  int // depth inside elements whose content is text only
}

var _ walker.Visitor = (*ssrVisitor)(nil)

// writeAttr writes one attribute, skipping invalid names and blocking script
// URLs (shared with the DOM renderer, so both sides agree).
func (v *ssrVisitor) writeAttr(name, value string) {
	if !runtime.ValidAttrName(name) {
		runtime.WarnInvalidAttr(name)
		return
	}
	v.buf.WriteByte(' ')
	v.buf.WriteString(name)
	v.buf.WriteString(`="`)
	v.buf.WriteString(escapeAttr(runtime.SafeURL(name, value)))
	v.buf.WriteByte('"')
}

func (v *ssrVisitor) writeBoolAttr(name string) {
	v.buf.WriteByte(' ')
	v.buf.WriteString(name)
}

// writeProp renders a property that has an attribute form (value, checked,
// disabled, …); other properties exist only on the live DOM node.
func (v *ssrVisitor) writeProp(name string, value any) {
	attrName, ok := propToAttr[name]
	if !ok {
		return
	}
	if attrName == "" {
		attrName = name
	}
	switch val := value.(type) {
	case bool:
		if val {
			v.writeBoolAttr(attrName)
		}
	case string:
		v.writeAttr(attrName, val)
	default:
		v.writeAttr(attrName, fmt.Sprint(val))
	}
}

func (v *ssrVisitor) VisitElement(id int, el *engine.ElementNode, walkChild func(core.Node) int) {
	if el == nil {
		return
	}
	prevSelect := v.selectID
	if el.Tag == "select" {
		v.selectID = id
	}
	defer func() { v.selectID = prevSelect }()

	if v.silent {
		for _, child := range el.Children {
			walkChild(child)
		}
		return
	}

	v.lastText = false
	v.buf.WriteString("<")
	v.buf.WriteString(el.Tag)

	writes, classes, styles := v.elementAttrs(id, el)
	seenClass, seenStyle := false, false
	for _, w := range writes {
		switch w.name {
		case "class":
			if seenClass {
				continue
			}
			seenClass = true
			v.writeAttr("class", strings.Join(classes, " "))
		case "style":
			if seenStyle {
				continue
			}
			seenStyle = true
			v.writeAttr("style", strings.Join(styles, ";"))
		default:
			if w.boolAttr {
				v.writeBoolAttr(w.name)
			} else {
				v.writeAttr(w.name, w.value)
			}
		}
	}
	if !seenClass && len(classes) > 0 {
		v.writeAttr("class", strings.Join(classes, " "))
	}
	if !seenStyle && len(styles) > 0 {
		v.writeAttr("style", strings.Join(styles, ";"))
	}
	if el.Tag == "option" {
		if values, ok := v.selected[v.selectID]; ok {
			if value, ok := optionValue(el); ok && contains(values, value) {
				v.writeBoolAttr("selected")
			}
		}
	}

	v.buf.WriteString(">")

	if engine.VoidElements[el.Tag] {
		return
	}
	switch el.Tag {
	case "pre", "textarea", "listing":
		// The parser drops one newline right after these start tags; write
		// one, so content that starts with a newline keeps it.
		v.buf.WriteByte('\n')
	}
	if rawTextElements[el.Tag] {
		v.rawText++
		defer func() { v.rawText-- }()
	}

	// A textContent property (static or bound) replaces the element's
	// children on the client; render it as the content here too.
	if text, ok := textContentOf(el); ok {
		v.buf.WriteString(escapeHTML(text))
		for _, child := range el.Children {
			v.silentWalk(walkChild, child)
		}
	} else {
		for _, child := range el.Children {
			walkChild(child)
		}
	}

	v.lastText = false
	v.buf.WriteString("</")
	v.buf.WriteString(el.Tag)
	v.buf.WriteString(">")
}

type ssrAttr struct {
	name, value string
	boolAttr    bool
}

// elementAttrs collects attributes and properties in source order, merging
// class and style tokens so static values, ClassIf and StyleProp produce one
// attribute each. The first class/style slot keeps its original position.
func (v *ssrVisitor) elementAttrs(id int, el *engine.ElementNode) (writes []ssrAttr, classes, styles []string) {
	hasClass, hasStyle := false, false
	add := func(name, value string) {
		switch name {
		case "class":
			classes = append(classes, value)
			if !hasClass {
				hasClass = true
				writes = append(writes, ssrAttr{name: name})
			}
		case "style":
			styles = append(styles, value)
			if !hasStyle {
				hasStyle = true
				writes = append(writes, ssrAttr{name: name})
			}
		default:
			writes = append(writes, ssrAttr{name: name, value: value})
		}
	}
	for _, a := range el.Attrs {
		add(a.Name, a.Value)
	}
	for _, p := range el.Props {
		switch p.Name {
		case "class", "style":
			add(p.Name, fmt.Sprint(p.Value))
		case "value", "checked", "disabled", "multiple", "selected", "readOnly", "required", "autofocus", "textContent":
			if attrName, ok := propToAttr[p.Name]; ok {
				if attrName == "" {
					attrName = p.Name
				}
				if on, ok := p.Value.(bool); ok {
					if on {
						writes = append(writes, ssrAttr{name: attrName, boolAttr: true})
					}
				} else {
					writes = append(writes, ssrAttr{name: attrName, value: fmt.Sprint(p.Value)})
				}
			}
		default:
			writes = append(writes, ssrAttr{name: p.Name, value: fmt.Sprint(p.Value)})
		}
	}
	for _, b := range el.Binds {
		switch b.Target {
		case engine.BindToAttr, engine.BindToAttrText:
			value := b.Signal.Value()
			if on, ok := value.(bool); ok {
				if on {
					add(b.Name, "true")
				} else if b.Target == engine.BindToAttrText {
					add(b.Name, "false") // old BindAttr behavior: ARIA state needs the text
				} // AttrS: false removes the attribute — write nothing
			} else {
				add(b.Name, fmt.Sprint(value))
			}
		case engine.BindToClass:
			if on, _ := b.Signal.Value().(bool); on {
				add("class", b.Name)
			}
		case engine.BindToStyle:
			add("style", b.Name+":"+runtime.StyleText(b.Signal.Value(), b.Unit))
		case engine.BindToSelectMulti:
			values, _ := b.Signal.Value().([]string)
			v.selected[id] = values
		default:
			value := b.Signal.Value()
			if attrName, ok := propToAttr[b.Name]; ok {
				if attrName == "" {
					attrName = b.Name
				}
				if on, ok := value.(bool); ok {
					if on {
						writes = append(writes, ssrAttr{name: attrName, boolAttr: true})
					}
				} else {
					writes = append(writes, ssrAttr{name: attrName, value: runtime.SafeURL(b.Name, fmt.Sprint(value))})
				}
			}
		}
	}
	return writes, classes, styles
}

func optionValue(el *engine.ElementNode) (string, bool) {
	for _, p := range el.Props {
		if p.Name == "value" {
			return fmt.Sprint(p.Value), true
		}
	}
	for _, a := range el.Attrs {
		if a.Name == "value" {
			return a.Value, true
		}
	}
	return "", false
}

func contains(values []string, want string) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}

func textContentOf(el *engine.ElementNode) (string, bool) {
	for _, b := range el.Binds {
		if b.Target == engine.BindToProp && b.Name == "textContent" {
			return runtime.TextValue(b.Signal.Value()), true
		}
	}
	for _, p := range el.Props {
		if p.Name == "textContent" {
			return runtime.TextValue(p.Value), true
		}
	}
	return "", false
}

// silentWalk walks a child for id parity without writing it.
func (v *ssrVisitor) silentWalk(walkChild func(core.Node) int, child core.Node) {
	old := v.silent
	v.silent = true
	walkChild(child)
	v.silent = old
}

func (v *ssrVisitor) VisitText(id int, tn *engine.TextNode) {
	if tn == nil || v.silent {
		return
	}
	var text string
	switch val := tn.Value.(type) {
	case string:
		text = val
	case core.SignalAccessor:
		text = runtime.TextValue(val.Value())
	}
	if v.rawText > 0 { // no comments in a textarea; its text is one node
		v.buf.WriteString(escapeHTML(text))
		return
	}
	switch {
	case text == "":
		v.buf.WriteString(emptyText)
		v.lastText = false
		return
	case v.lastText:
		v.buf.WriteString(textSeparator)
	}
	v.buf.WriteString(escapeHTML(text))
	v.lastText = true
}

func (v *ssrVisitor) VisitFragment(fn *engine.FragmentNode, walkChild func(core.Node) int) {
	if fn == nil {
		return
	}
	for _, child := range fn.Children {
		walkChild(child)
	}
}

func (v *ssrVisitor) VisitPortal(pn *engine.PortalNode, walkChild func(core.Node) int) {
	if pn == nil {
		return
	}
	// Portals are client-side: walk children for ID parity but suppress HTML
	// output so the server-rendered markup stays in the main tree.
	oldSilent := v.silent
	v.silent = true
	for _, child := range pn.Children {
		walkChild(child)
	}
	v.silent = oldSilent
}

func (v *ssrVisitor) VisitMetadata(mn *engine.MetadataNode, walkChild func(core.Node) int) {
	if mn == nil {
		return
	}
	// Walk children silently for ID parity with the client renderer.
	oldSilent := v.silent
	v.silent = true
	for _, child := range mn.Children {
		walkChild(child)
	}
	// Render head children into the head buffer.
	oldBuf := v.buf
	v.buf = &v.r.headBuf
	v.silent = false
	v.renderHeadChildren(mn.Children)
	v.buf = oldBuf
	v.silent = oldSilent
}

func (v *ssrVisitor) renderHeadChildren(children []core.Node) {
	for _, child := range children {
		switch n := child.(type) {
		case *engine.ElementNode:
			v.renderHeadElement(n)
		case *engine.TextNode:
			v.buf.WriteString(escapeHTML(runtime.TextValue(textOf(n))))
		case *engine.FragmentNode:
			// Flatten: metadata inside fragments (e.g. conditional groups).
			v.renderHeadChildren(n.Children)
		}
	}
}

func textOf(n *engine.TextNode) any {
	if s, ok := n.Value.(core.SignalAccessor); ok {
		return s.Value()
	}
	return n.Value
}

func (v *ssrVisitor) renderHeadElement(el *engine.ElementNode) {
	v.buf.WriteString("<")
	v.buf.WriteString(el.Tag)
	for _, a := range el.Attrs {
		v.writeAttr(a.Name, a.Value)
	}
	if engine.VoidElements[el.Tag] {
		v.buf.WriteString(">")
		return
	}
	v.buf.WriteString(">")
	v.renderHeadChildren(el.Children)
	v.buf.WriteString("</")
	v.buf.WriteString(el.Tag)
	v.buf.WriteString(">")
}

func (v *ssrVisitor) VisitErrorBoundary(ebn *engine.ErrorBoundaryNode, walkInner func() int) int {
	if ebn == nil {
		return 0
	}
	// Transparent on the server: render the child so IDs match the client's
	// happy path. The boundary catches *client* render panics; server-side
	// rendering is expected not to panic (ssr.Handler recovers per request).
	return walkInner()
}

func (v *ssrVisitor) VisitComponentEnter(cn *engine.ComponentNode) {}

func (v *ssrVisitor) VisitComponentLeave(cn *engine.ComponentNode, innerID int) {}

func (v *ssrVisitor) VisitScopeEnter(sn *engine.ScopeNode) {}

// VisitScopeLeave writes the scope's end anchor as a <!--/--> comment; the
// client claims it on hydration and inserts re-rendered content before it.
func (v *ssrVisitor) VisitScopeLeave(sn *engine.ScopeNode, innerID int) int {
	if !v.silent {
		v.buf.WriteString(scopeEnd)
		v.lastText = false
	}
	return innerID
}

func (v *ssrVisitor) VisitRaw(id int, rn *engine.RawNode) {
	if rn == nil || v.silent {
		return
	}
	// The client claims the wrapper and leaves its content alone.
	v.buf.WriteString("<div>")
	v.buf.WriteString(rn.HTML)
	v.buf.WriteString("</div>")
	v.lastText = false
}

var propToAttr = map[string]string{
	"value":    "value",
	"checked":  "",
	"disabled": "",
	"selected": "",
	"multiple": "",
	"required": "",
	"readOnly": "readonly",
	"href":     "href",
	"src":      "src",
}

func escapeAttr(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	s = strings.ReplaceAll(s, "\"", "&quot;")
	return s
}

func escapeHTML(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	return s
}

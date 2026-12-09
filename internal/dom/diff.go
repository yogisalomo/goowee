package dom

import (
	"strings"

	"github.com/yogisalomo/goowee/internal/engine"
	"github.com/yogisalomo/goowee/internal/runtime"
)

// Placement model. Every diff of a child list knows its DOM parent and an end
// reference: the DOM node that must stay right after the list (0 = the end of
// the parent). A scope's content is diffed with the scope's anchor as the end
// reference, so re-rendered content — several roots, or none — always lands in
// place. Children are diffed last-to-first so that, when a child is diffed,
// the nearest following child that was reused gives a stable reference for any
// placement it does internally; then a second pass inserts every fresh (or
// moved) child's roots before the root of the child after it.

// diffNode updates old in place to match nw, or replaces it. It reports fresh
// when nw was rendered from scratch (old removed): the caller must place
// rootIDs(nw). endRef is the stable DOM node after this child, used when the
// child is itself a sequence (a fragment or a boundary's fragment content).
func (r *DOMRenderer) diffNode(old, nw engine.Node, parentID, endRef int, muts *[]engine.Mutation) (fresh bool) {
	switch {
	case old == nil && nw == nil:
		return false
	case old == nil:
		r.renderFresh(nw, parentID, muts)
		return true
	case nw == nil:
		r.emitRemoveTree(old, muts)
		return false
	case old == nw:
		return false // the very same, already-mounted node: nothing changed
	}

	switch o := old.(type) {
	case *engine.ElementNode:
		n, ok := nw.(*engine.ElementNode)
		if !ok || o.Tag != n.Tag {
			return r.replace(old, nw, parentID, muts)
		}
		r.diffElement(o, n, muts)
		return false

	case *engine.TextNode:
		n, ok := nw.(*engine.TextNode)
		if !ok {
			return r.replace(old, nw, parentID, muts)
		}
		r.diffText(o, n, muts)
		return false

	case *engine.RawNode:
		n, ok := nw.(*engine.RawNode)
		if !ok {
			return r.replace(old, nw, parentID, muts)
		}
		n.ID = o.ID
		if o.HTML != n.HTML {
			*muts = append(*muts, engine.Mutation{
				Type: engine.MutSetProperty, NodeID: o.ID, Key: "innerHTML", Value: n.HTML,
			})
		}
		return false

	case *engine.FragmentNode:
		n, ok := nw.(*engine.FragmentNode)
		if !ok {
			return r.replace(old, nw, parentID, muts)
		}
		engine.FlatTree(n)
		r.diffChildren(parentID, o.Children, n.Children, endRef, muts)
		return false

	case *engine.ComponentNode:
		n, ok := nw.(*engine.ComponentNode)
		if !ok || o.Name != n.Name || !runtime.SafeEqual(o.Key, n.Key) {
			// A different component, or the same one under a different key:
			// unmount + mount.
			return r.replace(old, nw, parentID, muts)
		}
		// Same component: preserve it. Setup ran once at mount and the output
		// is a stable, self-updating subtree (bindings and inner scopes react
		// on their own), so we keep the frame and DOM untouched — this is what
		// gives components stable identity and state across scope re-renders.
		// A ComponentWithProps receives the new props through its signal.
		n.Adopt(o)
		if !n.HasProps() && n.Key == nil {
			warnPreservedPlainComponent(n.Name)
		}
		return false

	case *engine.ScopeNode:
		n, ok := nw.(*engine.ScopeNode)
		if !ok || r.scopes[o] == nil {
			return r.replace(old, nw, parentID, muts)
		}
		r.adoptScope(o, n, parentID, muts)
		return false

	case *engine.MetadataNode:
		n, ok := nw.(*engine.MetadataNode)
		if !ok {
			return r.replace(old, nw, parentID, muts)
		}
		// Head content is static; tear down the old tags and render the new.
		for _, c := range o.Children {
			r.emitRemoveTree(c, muts)
		}
		r.renderInto("head", n.Children, muts)
		return false

	case *engine.PortalNode:
		n, ok := nw.(*engine.PortalNode)
		if !ok || o.Target != n.Target || o.Anchor == 0 {
			// Another container: rebuild the content there (ADR-017).
			return r.replace(old, nw, parentID, muts)
		}
		r.diffPortal(o, n, muts)
		return false

	case *engine.ErrorBoundaryNode:
		n, ok := nw.(*engine.ErrorBoundaryNode)
		if !ok {
			return r.replace(old, nw, parentID, muts)
		}
		return r.diffBoundary(o, n, parentID, endRef, muts)
	}
	return r.replace(old, nw, parentID, muts)
}

// diffPortal reconciles a portal's content in place: the new children are
// diffed against the old inside the target container, with the portal's
// anchor as the end reference, so state inside the portal survives.
func (r *DOMRenderer) diffPortal(old, nw *engine.PortalNode, muts *[]engine.Mutation) {
	engine.FlatTree(nw)
	nw.Anchor = old.Anchor
	prevNS := r.currentNS
	r.currentNS = "" // as on mount: the target's namespace is unknown
	r.parentStack = append(r.parentStack, portalParent)
	r.diffChildren(portalParent, old.Children, nw.Children, old.Anchor, muts)
	r.parentStack = r.parentStack[:len(r.parentStack)-1]
	r.currentNS = prevNS
}

// replace removes old and renders nw fresh; the caller places it.
func (r *DOMRenderer) replace(old, nw engine.Node, parentID int, muts *[]engine.Mutation) bool {
	r.emitRemoveTree(old, muts)
	r.renderFresh(nw, parentID, muts)
	return true
}

func (r *DOMRenderer) diffElement(old, nw *engine.ElementNode, muts *[]engine.Mutation) {
	engine.FlatTree(nw) // flattening is shallow; children are flattened as reached
	nw.ID = old.ID
	if nw.Ref != nil {
		nw.Ref.ID = old.ID // a ref created by this render points at the reused node
	}

	// Attribute and property lists are short: linear scans, no maps (#137).
	for i, a := range nw.Attrs {
		if !runtime.ValidAttrName(a.Name) {
			runtime.WarnInvalidAttr(a.Name)
			continue
		}
		if lastAttr(nw.Attrs, a.Name) != i {
			continue // a later attribute of the same name wins
		}
		if ov, ok := attrValue(old.Attrs, a.Name); !ok || ov != a.Value {
			*muts = append(*muts, engine.Mutation{
				Type: engine.MutSetAttribute, NodeID: old.ID, Key: a.Name, Value: runtime.SafeURL(a.Name, a.Value),
			})
		}
	}
	for i, a := range old.Attrs {
		if _, kept := attrValue(nw.Attrs, a.Name); kept || firstAttr(old.Attrs, a.Name) != i {
			continue
		}
		if !runtime.ValidAttrName(a.Name) {
			continue // never set, so nothing to remove
		}
		*muts = append(*muts, engine.Mutation{
			Type: engine.MutRemoveAttribute, NodeID: old.ID, Key: a.Name,
		})
	}

	for i, p := range nw.Props {
		if lastProp(nw.Props, p.Name) != i {
			continue // a later property of the same name wins
		}
		// SafeEqual: a slice/map prop value must count as changed, not
		// panic the differ (which would freeze the subtree).
		if ov, ok := propValue(old.Props, p.Name); !ok || !runtime.SafeEqual(ov, p.Value) {
			*muts = append(*muts, engine.Mutation{
				Type: engine.MutSetProperty, NodeID: old.ID, Key: p.Name, Value: runtime.SafeURLValue(p.Name, p.Value),
			})
		}
	}
	for i, p := range old.Props {
		if _, kept := propValue(nw.Props, p.Name); kept || firstProp(old.Props, p.Name) != i {
			continue
		}
		ov, _ := propValue(old.Props, p.Name)
		var zero any = ""
		if _, isBool := ov.(bool); isBool {
			zero = false
		}
		*muts = append(*muts, engine.Mutation{
			Type: engine.MutSetProperty, NodeID: old.ID, Key: p.Name, Value: zero,
		})
	}

	r.Bindings.Update(old.ID, nw.Binds, muts)
	// A binding the new render dropped leaves its last value in the DOM:
	// clear it, unless the new render sets that attribute or property some
	// other way (#161, found by FuzzDiffer).
	for _, ob := range old.Binds {
		if droppedBinding(ob, nw) {
			*muts = append(*muts, clearBound(old.ID, ob))
		}
	}

	for _, hd := range nw.Handlers {
		if r.Registry.listenChanged(old.ID, hd) {
			*muts = append(*muts, listen(old.ID, hd.Event, true, hd.Options))
		}
		// Always re-registered: the new render's closure must replace the
		// old one (it may capture new values).
		r.Registry.RegisterHandler(old.ID, hd.Event, hd.Fn, hd.Options)
	}
	for _, hd := range old.Handlers {
		if !hasHandler(nw.Handlers, hd.Event) && r.Registry.Has(old.ID, hd.Event) {
			r.Registry.RemoveHandler(old.ID, hd.Event)
			*muts = append(*muts, listen(old.ID, hd.Event, false, engine.HandlerOptions{}))
		}
	}

	// Children created by this diff inherit the element's namespace, which is
	// its own or the one the diff inherited from where it is mounted.
	ns := nw.Namespace
	if ns == "" {
		ns = r.currentNS
	}
	prevNS := r.currentNS
	r.currentNS = childNS(nw.Tag, ns)
	r.parentStack = append(r.parentStack, old.ID)
	r.diffChildren(old.ID, old.Children, nw.Children, 0, muts)
	r.parentStack = r.parentStack[:len(r.parentStack)-1]
	r.currentNS = prevNS
}

func (r *DOMRenderer) diffText(old, nw *engine.TextNode, muts *[]engine.Mutation) {
	nw.ID = old.ID
	oldStr, oldIsStr := old.Value.(string)
	newStr, newIsStr := nw.Value.(string)
	if oldIsStr && newIsStr {
		if oldStr != newStr {
			*muts = append(*muts, engine.Mutation{
				Type: engine.MutSetProperty, NodeID: old.ID, Key: "textContent", Value: newStr,
			})
		}
		return
	}
	// A bound text node (TextS, Textf) keeps its binding when the signal is
	// the same, and sends its text only when it changed (#137).
	if newSig, ok := nw.Value.(engine.SignalAccessor); ok {
		bind := []engine.Bind{{Target: engine.BindToProp, Name: "textContent", Signal: newSig}}
		if !oldIsStr {
			r.Bindings.Update(old.ID, bind, muts)
			return
		}
		// Static text becoming bound: Update has no old binding to compare
		// with, so compare with the text the node shows.
		var sent []engine.Mutation
		r.Bindings.Update(old.ID, bind, &sent)
		if v := runtime.TextValue(newSig.Value()); v != oldStr {
			*muts = append(*muts, engine.Mutation{Type: engine.MutSetProperty, NodeID: old.ID, Key: "textContent", Value: v})
		}
		return
	}
	var shown any = oldStr
	if oldSig, ok := old.Value.(engine.SignalAccessor); ok {
		shown = runtime.TextValue(oldSig.Value())
	}
	r.Bindings.Unbind(old.ID)
	if newIsStr && shown != newStr {
		*muts = append(*muts, engine.Mutation{
			Type: engine.MutSetProperty, NodeID: old.ID, Key: "textContent", Value: newStr,
		})
	}
}

// diffBoundary updates a boundary on re-render by diffing its rendered subtree
// against the new child (preserving child state). If that panics, the partial
// work is released, the previous subtree removed, and the fallback rendered in
// its place — a half-applied diff can't be trusted to keep working. When the
// previous render was the fallback, a successful diff restores the child.
func (r *DOMRenderer) diffBoundary(old, nb *engine.ErrorBoundaryNode, parentID, endRef int, muts *[]engine.Mutation) (fresh bool) {
	baseStack := len(r.parentStack)
	frameDepth := runtime.SaveFrameStack()
	savedNS, savedDyn := r.currentNS, r.hydrateDynamic
	mark := r.beginRecoverable()
	owner := runtime.PushOwner()

	var childMuts []engine.Mutation
	var stack string
	rec := func() (rec any) {
		defer func() {
			if rec = recover(); rec != nil {
				stack = panicStack()
			}
		}()
		fresh = r.diffNode(old.Prev, nb.Child, parentID, endRef, &childMuts)
		return
	}()
	if rec != nil {
		r.parentStack = r.parentStack[:baseStack]
		runtime.RestoreFrameStack(frameDepth)
		r.currentNS, r.hydrateDynamic = savedNS, savedDyn
		r.abandon(mark, owner)
		engine.Log(engine.LogRecoverErrorBoundary, "panic during boundary update; rendering fallback", boundaryFields("update", rec, stack))
		r.emitRemoveTree(old.Prev, muts)
		fb := engine.FlatTree(nb.Fallback(rec))
		nb.Prev = fb
		r.renderFresh(fb, parentID, muts)
		return true
	}
	runtime.PopComponent() // owner
	r.endRecoverable()
	*muts = append(*muts, childMuts...)
	nb.Prev = nb.Child
	return fresh
}

// place inserts roots, in order, before ref (0 = at the end of parentID).
func place(parentID int, roots []int, ref int, muts *[]engine.Mutation) {
	for _, id := range roots {
		*muts = append(*muts, engine.Mutation{
			Type: engine.MutInsertBefore, NodeID: parentID, ChildID: id, RefID: ref,
		})
	}
}

func (r *DOMRenderer) diffChildren(parentID int, old, new []engine.Node, endRef int, muts *[]engine.Mutation) {
	if hasAnyKey(old) || hasAnyKey(new) {
		r.diffChildrenKeyed(parentID, old, new, endRef, muts)
		return
	}
	r.diffChildrenPositional(parentID, old, new, endRef, muts)
}

// keyOf returns a node's reconciliation key, if it carries one (elements and
// components). Keyed matching therefore works uniformly whether list rows are
// elements or components.
func keyOf(n engine.Node) (any, bool) {
	var k any
	switch v := n.(type) {
	case *engine.ElementNode:
		if v != nil {
			k = v.Key
		}
	case *engine.ComponentNode:
		if v != nil {
			k = v.Key
		}
	}
	if k == nil {
		return nil, false
	}
	if !runtime.Comparable(k) {
		// Keys index a map; an uncomparable key (slice, map, …) would panic.
		// Treat the row as unkeyed instead and say so once per key type.
		warnUncomparableKey(k)
		return nil, false
	}
	return k, true
}

func hasAnyKey(nodes []engine.Node) bool {
	for _, n := range nodes {
		if _, ok := keyOf(n); ok {
			return true
		}
	}
	return false
}

func (r *DOMRenderer) diffChildrenPositional(parentID int, old, new []engine.Node, endRef int, muts *[]engine.Mutation) {
	for i := len(new); i < len(old); i++ {
		r.emitRemoveTree(old[i], muts)
	}
	fresh := make([]bool, len(new))
	ref := endRef
	for i := len(new) - 1; i >= 0; i-- {
		var oldChild engine.Node
		if i < len(old) {
			oldChild = old[i]
		}
		fresh[i] = r.diffNode(oldChild, new[i], parentID, ref, muts)
		if !fresh[i] {
			if id := firstRoot(new[i]); id != 0 {
				ref = id
			}
		}
	}
	// Place fresh children. Reused children keep their position under
	// positional matching, so they never move.
	ref = endRef
	for i := len(new) - 1; i >= 0; i-- {
		if fresh[i] {
			place(parentID, rootIDs(new[i]), ref, muts)
		}
		if id := firstRoot(new[i]); id != 0 {
			ref = id
		}
	}
}

func (r *DOMRenderer) diffChildrenKeyed(parentID int, old, new []engine.Node, endRef int, muts *[]engine.Mutation) {
	oldByKey := map[any]int{}
	oldUnkeyed := []int{}
	for i, n := range old {
		if k, ok := keyOf(n); ok {
			if _, dup := oldByKey[k]; dup {
				engine.Log(engine.LogWarn, "duplicate key in keyed children; treating extra as unkeyed", map[string]any{
					"key": k,
				})
				continue
			}
			oldByKey[k] = i
		} else {
			oldUnkeyed = append(oldUnkeyed, i)
		}
	}

	paired := make([]bool, len(old))
	oldIndexForNew := make([]int, len(new))

	unkeyedIdx := 0
	for i, n := range new {
		oldIndexForNew[i] = -1
		if k, ok := keyOf(n); ok {
			if oldIdx, ok := oldByKey[k]; ok {
				if paired[oldIdx] {
					engine.Log(engine.LogWarn, "duplicate key in keyed children; treating extra as unkeyed", map[string]any{
						"key": k,
					})
					continue
				}
				paired[oldIdx] = true
				oldIndexForNew[i] = oldIdx
			}
		} else {
			for unkeyedIdx < len(oldUnkeyed) {
				oi := oldUnkeyed[unkeyedIdx]
				unkeyedIdx++
				if !paired[oi] && typeCompatible(old[oi], n) {
					paired[oi] = true
					oldIndexForNew[i] = oi
					break
				}
			}
		}
	}

	for i, n := range old {
		if !paired[i] {
			r.emitRemoveTree(n, muts)
		}
	}

	fresh := make([]bool, len(new))
	ref := endRef
	for i := len(new) - 1; i >= 0; i-- {
		var oldChild engine.Node
		if oldIndexForNew[i] >= 0 {
			oldChild = old[oldIndexForNew[i]]
		}
		fresh[i] = r.diffNode(oldChild, new[i], parentID, ref, muts)
		if !fresh[i] {
			if id := firstRoot(new[i]); id != 0 {
				ref = id
			}
		}
	}

	// LIS optimisation: compute which existing elements already appear in the
	// correct relative order and skip DOM moves for them. Only elements NOT in
	// the LIS, fresh ones, and reused slots whose node was replaced (fresh)
	// need inserting.
	needsMove := computeNeedsMove(oldIndexForNew)

	ref = endRef
	for i := len(new) - 1; i >= 0; i-- {
		if needsMove[i] || fresh[i] {
			place(parentID, rootIDs(new[i]), ref, muts)
		}
		if id := firstRoot(new[i]); id != 0 {
			ref = id
		}
	}
}

// computeNeedsMove returns a boolean slice parallel to oldIndexForNew where
// true means the element at that new position needs a DOM mutation. New
// elements (oldIdx == -1) always need a move; existing elements whose old
// index is NOT part of the longest increasing subsequence (by old index,
// ordered by new position) need a move; the rest stay in place.
func computeNeedsMove(oldIndexForNew []int) []bool {
	n := len(oldIndexForNew)
	needsMove := make([]bool, n)

	// Extract kept (existing) old indices in new-list order.
	kept := make([]int, 0, n)
	keptPos := make([]int, 0, n)
	for i, oldIdx := range oldIndexForNew {
		if oldIdx >= 0 {
			kept = append(kept, oldIdx)
			keptPos = append(keptPos, i)
		} else {
			needsMove[i] = true // new element, always needs a move
		}
	}
	if len(kept) == 0 {
		return needsMove
	}

	// LIS over kept old indices: which are already in the correct order?
	inLIS := lis(kept)

	for i, in := range inLIS {
		if !in {
			needsMove[keptPos[i]] = true
		}
	}
	return needsMove
}

// lis marks one longest strictly increasing subsequence of arr (the kept rows'
// old indices, in new order): true = the row is already in the right relative
// order and needn't move. O(n log n) patience sorting with predecessor links,
// plus an O(n) fast path for the common case where nothing moved (appends,
// removals, in-place edits).
func lis(arr []int) []bool {
	n := len(arr)
	in := make([]bool, n)
	if n == 0 {
		return in
	}
	sorted := true
	for i := 1; i < n; i++ {
		if arr[i] <= arr[i-1] {
			sorted = false
			break
		}
	}
	if sorted {
		for i := range in {
			in[i] = true
		}
		return in
	}
	tails := make([]int, 0, n) // tails[l] = index of the smallest tail of an increasing run of length l+1
	prev := make([]int, n)     // predecessor of arr[i] in its run, -1 at the start
	for i, v := range arr {
		lo, hi := 0, len(tails)
		for lo < hi {
			mid := (lo + hi) / 2
			if arr[tails[mid]] < v {
				lo = mid + 1
			} else {
				hi = mid
			}
		}
		prev[i] = -1
		if lo > 0 {
			prev[i] = tails[lo-1]
		}
		if lo == len(tails) {
			tails = append(tails, i)
		} else {
			tails[lo] = i
		}
	}
	for k := tails[len(tails)-1]; k >= 0; k = prev[k] {
		in[k] = true
	}
	return in
}

func typeCompatible(a, b engine.Node) bool {
	if a == nil || b == nil {
		return false
	}
	switch va := a.(type) {
	case *engine.ElementNode:
		vb, ok := b.(*engine.ElementNode)
		return ok && va.Tag == vb.Tag
	case *engine.TextNode:
		_, ok := b.(*engine.TextNode)
		return ok
	case *engine.RawNode:
		_, ok := b.(*engine.RawNode)
		return ok
	case *engine.FragmentNode:
		_, ok := b.(*engine.FragmentNode)
		return ok
	case *engine.ScopeNode:
		_, ok := b.(*engine.ScopeNode)
		return ok
	case *engine.ComponentNode:
		vb, ok := b.(*engine.ComponentNode)
		return ok && va.Name == vb.Name
	}
	return false
}

// attrValue is the value of the last attribute named name in attrs (later
// ones win, as with a map), and whether there is one.
func attrValue(attrs []engine.Attr, name string) (string, bool) {
	for i := len(attrs) - 1; i >= 0; i-- {
		if attrs[i].Name == name {
			return attrs[i].Value, true
		}
	}
	return "", false
}

func firstAttr(attrs []engine.Attr, name string) int {
	for i, a := range attrs {
		if a.Name == name {
			return i
		}
	}
	return -1
}

func propValue(props []engine.Prop, name string) (any, bool) {
	for i := len(props) - 1; i >= 0; i-- {
		if props[i].Name == name {
			return props[i].Value, true
		}
	}
	return nil, false
}

func firstProp(props []engine.Prop, name string) int {
	for i, p := range props {
		if p.Name == name {
			return i
		}
	}
	return -1
}

func hasHandler(hs []engine.Handler, event string) bool {
	for _, h := range hs {
		if h.Event == event {
			return true
		}
	}
	return false
}

func lastAttr(attrs []engine.Attr, name string) int {
	for i := len(attrs) - 1; i >= 0; i-- {
		if attrs[i].Name == name {
			return i
		}
	}
	return -1
}

func lastProp(props []engine.Prop, name string) int {
	for i := len(props) - 1; i >= 0; i-- {
		if props[i].Name == name {
			return i
		}
	}
	return -1
}

// droppedBinding reports whether nw no longer sets what binding b set.
func droppedBinding(b engine.Bind, nw *engine.ElementNode) bool {
	for _, nb := range nw.Binds {
		if nb.Target == b.Target && nb.Name == b.Name {
			return false
		}
	}
	switch b.Target {
	case engine.BindToAttr, engine.BindToAttrText:
		for _, a := range nw.Attrs {
			if a.Name == b.Name {
				return false
			}
		}
	case engine.BindToProp:
		for _, p := range nw.Props {
			if p.Name == b.Name {
				return false
			}
		}
	case engine.BindToClass:
		// A static class, or another binding toggling the same name, keeps
		// the class alive; otherwise classList.toggle(name, false) clears it.
		for _, a := range nw.Attrs {
			if a.Name == "class" && strings.Contains(" "+a.Value+" ", " "+b.Name+" ") {
				return false
			}
		}
	case engine.BindToStyle:
		for _, a := range nw.Attrs {
			if a.Name == "style" && strings.Contains(a.Value, b.Name+":") {
				return false
			}
		}
	}
	return true
}

// clearBound undoes what binding b left in the DOM: an attribute goes, a
// toggled class or CSS property is cleared, and a property goes back to empty
// (false for a boolean one).
func clearBound(id int, b engine.Bind) engine.Mutation {
	switch b.Target {
	case engine.BindToAttr, engine.BindToAttrText:
		return engine.Mutation{Type: engine.MutRemoveAttribute, NodeID: id, Key: b.Name}
	case engine.BindToClass:
		return engine.Mutation{Type: engine.MutToggleClass, NodeID: id, Key: b.Name, Value: false}
	case engine.BindToStyle:
		return engine.Mutation{Type: engine.MutSetStyle, NodeID: id, Key: b.Name, Value: ""}
	case engine.BindToSelectMulti:
		return engine.Mutation{Type: engine.MutSetSelected, NodeID: id, Value: []string{}}
	}
	var zero any = ""
	if _, isBool := b.Signal.Value().(bool); isBool {
		zero = false
	}
	return engine.Mutation{Type: engine.MutSetProperty, NodeID: id, Key: b.Name, Value: zero}
}

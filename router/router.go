package router

import (
	"sort"
	"strings"
	"sync"

	"github.com/yogisalomo/goowee/core"

	"github.com/yogisalomo/goowee/h"
	"github.com/yogisalomo/goowee/internal/engine"
)

type Router struct {
	Path  *core.Signal[string]
	Query *core.Signal[map[string]string] // the last value of each parameter; QueryValues has them all
	// Fragment is the URL's fragment without "#" ("" when there is none). It
	// follows Navigate, the browser's back and forward, and the page's URL
	// at BindHistory; query updates (SetQueryParam) keep it.
	Fragment *core.Signal[string]
	// rawQuery is the query part of the current URL, without "?", in the
	// URL's own order. QueryValues reads it; SetQueryParam rewrites it.
	rawQuery string

	params    *core.Signal[map[string]string]
	navFn     func(string) // Navigate — raw pushState callback (SetNavFn, or BindHistory)
	replaceFn func(string) // NavigateReplace / SetQueryParam — raw replaceState callback
	backFn    func()       // Back
	forwardFn func()       // Forward

	// pushStateFn and replaceStateFn, when set by BindHistory, wrap navFn and
	// replaceFn with scroll saving and the post-frame browser behaviour. They
	// receive the URL parts from before the change so the browser effect can
	// tell a route change from a query-only or fragment-only update. They are
	// separate so query-parameter updates can use the raw callbacks and stay
	// on the same page.
	pushStateFn    func(url, prevPath, prevFragment string)
	replaceStateFn func(url, prevPath, prevFragment string)
	navOptions     ScrollOptions
	linkPathSig    *core.Signal[string] // one shared computed for every NavLink

	// leaveGuards are registered by components through BeforeLeave. The map
	// lives on the render loop; beforeunload and navigation callbacks also run
	// there, so no lock is needed.
	leaveGuards map[int]func(string) bool
	nextGuard   int
	// base is the URL prefix the app is served under (e.g. "/goowee" on a
	// GitHub Pages project site), "" at the domain root. Internal paths
	// (Path, route patterns) are always base-relative; the base is added back
	// for the browser URL (Link hrefs, pushState) and stripped from it
	// (CurrentPath, popstate). Set by BindHistory from the page's <base>.
	base string

	// notFound is set by the last Route/SubRoute render that matched no
	// pattern (see NotFound).
	notFound bool
}

func New(initial string) *Router {
	return &Router{
		Path:     core.NewSignal(initial).Named("router.path"),
		Query:    core.NewSignal(map[string]string{}).WithEquals(sameParams).Named("router.query"),
		Fragment: core.NewSignal("").Named("router.fragment"),
		params:   core.NewSignal(map[string]string{}).WithEquals(sameParams).Named("router.params"),
	}
}

// NotFound reports whether the most recent Route render matched no pattern
// and fell through to the "/404" route (or the built-in not-found text), or a
// SubRoute under a matched prefix matched nothing. Servers use it after
// rendering to answer with HTTP 404 (see ssr.RoutedPage).
func (r *Router) NotFound() bool { return r.notFound }

// SetNavFn sets the browser-history callback for Navigate. Kept for backward
// compatibility; prefer BindHistory which sets all callbacks at once.
func (r *Router) SetNavFn(fn func(string)) {
	r.navFn = fn
	// A caller-provided callback replaces BindHistory's wrapped one; it owns
	// whatever browser behaviour it wants.
	r.pushStateFn = nil
}

// Navigate goes to target, a base-relative URL: "/rooms/2", or with a query
// and fragment, "/rooms/2?thread=20#latest". Path gets the path and Query the
// parsed query (a target without one clears it, as the browser's URL does);
// the history entry gets the whole URL. A target that is only "?query" keeps
// the current path, and only "#fragment" keeps the path and query.
func (r *Router) Navigate(target string) {
	if !r.canLeave(target) {
		return
	}
	prevPath, prevFragment := r.Path.Peek(), r.Fragment.Peek()
	url := r.setURL(target)
	if r.pushStateFn != nil {
		r.pushStateFn(url, prevPath, prevFragment)
	} else if r.navFn != nil {
		r.navFn(url)
	}
}

// NavigateReplace is Navigate without a new history entry (replaceState
// instead of pushState). Use it for non-destructive transitions — tab
// switches, search params, wizard steps where back should skip the
// intermediate step.
func (r *Router) NavigateReplace(target string) {
	if !r.canLeave(target) {
		return
	}
	prevPath, prevFragment := r.Path.Peek(), r.Fragment.Peek()
	url := r.setURL(target)
	if r.replaceStateFn != nil {
		r.replaceStateFn(url, prevPath, prevFragment)
	} else if r.replaceFn != nil {
		r.replaceFn(url)
	}
}

// setURL sets Path, Query and Fragment from target, together so dependents
// see one consistent URL, and returns the browser URL (base-prefixed) for
// history.
func (r *Router) setURL(target string) string {
	rest, fragment, _ := strings.Cut(target, "#")
	path, query, hasQuery := strings.Cut(rest, "?")
	if path == "" && target != "" {
		path = r.Path.Peek() // "?t=3" or "#top": same page
		if !hasQuery {
			query = r.rawQuery // "#top" keeps the query too
		}
	}
	core.Batch(func() {
		r.setQuery(query)
		r.Path.Set(path)
		r.Fragment.Set(fragment)
	})
	return r.url()
}

// setQuery makes raw (without "?") the current query.
func (r *Router) setQuery(raw string) {
	r.rawQuery = strings.TrimPrefix(raw, "?")
	r.Query.Set(parseQuery(r.rawQuery))
}

// url is the browser URL of the current state: base, path, then the query
// and fragment only when there are any (no bare "?" or "#").
func (r *Router) url() string {
	u := r.base + r.Path.Peek()
	if r.rawQuery != "" {
		u += "?" + r.rawQuery
	}
	if f := r.Fragment.Peek(); f != "" {
		u += "#" + f
	}
	return u
}

// syncURL sets the router from the browser's current location (popstate,
// BindHistory): path, query and fragment in one batch, so a Watch or
// UseEffect never sees the new path with the old query.
func (r *Router) syncURL(path, search, hash string) {
	core.Batch(func() {
		r.setQuery(search)
		r.Path.Set(path)
		r.Fragment.Set(strings.TrimPrefix(hash, "#"))
	})
}

// Back navigates backward in browser history. Only works after BindHistory.
// A BeforeLeave guard can veto it with the current URL as its target; the
// browser's own back button is not blockable in a same-document navigation.
func (r *Router) Back() {
	if !r.canLeave(r.url()) {
		return
	}
	if r.backFn != nil {
		r.backFn()
	}
}

// Forward navigates forward in browser history. Only works after BindHistory.
func (r *Router) Forward() {
	if !r.canLeave(r.url()) {
		return
	}
	if r.forwardFn != nil {
		r.forwardFn()
	}
}

// Link renders an <a> that navigates in-app on a plain click. A click with a
// modifier key (cmd/ctrl/shift/alt) or a non-primary button is left to the
// browser, so "open in new tab/window" keeps working. items add attributes
// (Class, AriaCurrent, …) or children after the text.
func (r *Router) Link(to, text string, items ...core.Item) core.Node {
	return r.LinkTo(to, append([]core.Item{h.Text(text)}, items...)...)
}

// LinkTo is Link with arbitrary content: items are the anchor's attributes and
// children (an icon plus text, several spans, …). The href carries the base
// path, so copying the link or opening it in a new tab lands on the right URL.
//
//	r.LinkTo("/", h.Class("brand"), logo(), h.Text("goowee"))
func (r *Router) LinkTo(to string, items ...core.Item) core.Node {
	all := []core.Item{
		h.Href(r.base + to), // real URL carries the base; internal nav is base-relative
		// The runtime cancels a plain click's navigation itself (#158); a
		// modified click (new tab, download) stays the browser's.
		h.OnClickE(func(e core.EventData) {
			if !InAppClick(e) {
				return
			}
			r.Navigate(to)
		}, h.PreventDefaultWhen(h.PlainClick())),
	}
	return h.A(append(all, items...)...)
}

// InAppClick reports whether a click on a link should be handled as in-app
// navigation: the primary button, with no modifier key. Other clicks mean
// "open in a new tab/window" (cmd/ctrl/middle-click) or "download" (alt) and
// belong to the browser. Use it in custom link handlers.
func InAppClick(e core.EventData) bool {
	return e.Button() == 0 && !e.CtrlKey() && !e.MetaKey() && !e.ShiftKey() && !e.AltKey()
}

// BasePath returns the URL prefix the app is served under ("" at the root).
func (r *Router) BasePath() string { return r.base }

// SetBasePath sets the URL prefix the app is served under ("/goowee", or "" at
// the domain root; a trailing slash is ignored). In the browser BindHistory
// reads it from the page's <base href>; a server rendering under a prefix, or
// a test, sets it here so links carry it.
func (r *Router) SetBasePath(base string) { r.base = strings.TrimSuffix(base, "/") }

// Param returns the value of a URL param captured by the currently matched
// route ("" if absent). This is a snapshot — good for event handlers and
// one-shot reads. To update a still-mounted component when only the param
// changes (e.g. /todos/1 -> /todos/2, where the same component is preserved),
// bind reactively with ParamSignal instead.
func (r *Router) Param(name string) string {
	return r.params.Peek()[name]
}

// Params is the reactive signal of the current route's params.
func (r *Router) Params() *core.Signal[map[string]string] {
	return r.params
}

// ParamSignal returns a derived signal of one param's value that updates as the
// route's params change. Bind it reactively, e.g. h.TextS(r.ParamSignal("id"))
// or h.Textf("Todo %s", r.ParamSignal("id")).
func (r *Router) ParamSignal(name string) *core.Signal[string] {
	return core.Computed([]core.SignalAccessor{r.params}, func() string {
		return r.params.Get()[name]
	})
}

func (r *Router) setParams(p map[string]string) {
	if p == nil {
		p = map[string]string{}
	}
	r.params.Set(p)
}

// QueryParam returns the value of a URL query parameter ("" if absent).
// This is a snapshot — good for event handlers and one-shot reads.
func (r *Router) QueryParam(name string) string {
	return r.Query.Peek()[name]
}

// QueryParamSignal returns a derived signal of one query parameter's value that
// updates when the URL changes. Bind it reactively, e.g. h.TextS(r.QueryParamSignal("tag")).
func (r *Router) QueryParamSignal(name string) *core.Signal[string] {
	return core.Computed([]core.SignalAccessor{r.Query}, func() string {
		return r.Query.Get()[name]
	})
}

// SetQueryParam updates a query parameter without navigating (replaceState).
// An empty value removes it. The URL keeps the path and fragment, lists the
// parameters sorted by name, and has no "?" when none are left.
func (r *Router) SetQueryParam(name, value string) {
	if r.updateQuery(name, value) && r.replaceFn != nil {
		r.replaceFn(r.url())
	}
}

// SetQueryParamPush is like SetQueryParam but pushes a history entry.
func (r *Router) SetQueryParamPush(name, value string) {
	if r.updateQuery(name, value) && r.navFn != nil {
		r.navFn(r.url())
	}
}

// updateQuery sets (or, with "", removes) one parameter, replacing all its
// values, and reports whether the URL changed.
func (r *Router) updateQuery(name, value string) bool {
	vals := parseValues(r.rawQuery)
	if value == "" {
		delete(vals, name)
	} else {
		vals[name] = []string{value}
	}
	raw := vals.encode() // sorted by key: the same state is always the same URL
	if raw == r.rawQuery {
		return false
	}
	r.setQuery(raw)
	return true
}

// QueryValues returns every value of a query parameter, in URL order:
// ["a", "b"] for "?tag=a&tag=b", where Query and QueryParam give the last.
// nil if absent. A snapshot, like QueryParam.
func (r *Router) QueryValues(name string) []string {
	return parseValues(r.rawQuery)[name]
}

// Route renders the handler whose pattern matches the current path. Patterns:
//
//	"/counter"        exact
//	"/todos/:id"      param — captures id, read via Param/ParamSignal
//	"/docs/*"         prefix wildcard — matches /docs and anything under it
//
// Exact paths win. Among the rest the most specific wins (more literal
// segments first, then non-wildcard over wildcard), so matching is
// deterministic regardless of Go's randomized map iteration. "/404" is the
// fallback if present.
func (r *Router) Route(routes map[string]func() core.Node) core.Node {
	matchers := compileRoutes(routes)
	return &engine.ScopeNode{
		Deps: []core.SignalAccessor{r.Path},
		Render: func() core.Node {
			path := r.Path.Get()
			r.notFound = false
			if fn, ok := routes[path]; ok {
				r.setParams(nil)
				return keyByRoute(fn(), path)
			}
			if fn, params, pattern, ok := matchPattern(matchers, path); ok {
				r.setParams(params)
				return keyByRoute(fn(), pattern)
			}
			r.setParams(nil)
			r.notFound = true
			if fn, ok := routes["/404"]; ok {
				return keyByRoute(fn(), "/404")
			}
			return h.P(h.Text("404 — page not found"))
		},
	}
}

// SubRoute creates a nested route group under prefix. When the current path
// starts with prefix, the prefix is stripped and routing continues against
// the sub-routes, with the same deterministic most-specific-first matching as
// Route. Returns nothing (empty FragmentNode) when the prefix doesn't match, so
// it can be placed inside a parent route handler that provides the surrounding
// layout.
//
// Params captured by a sub-route are merged into the parent route's params, so
// under "/org/:org/*" a sub-route "/:repo" exposes both Param("org") and
// Param("repo").
//
//	r.Route(map[string]func() core.Node{
//	    "/dashboard/*": func() core.Node {
//	        return h.Div(
//	            h.Nav(h.A(...)),
//	            r.SubRoute("/dashboard", map[string]func() core.Node{
//	                "/":         dashboardHome,
//	                "/settings": dashboardSettings,
//	            }),
//	        )
//	    },
//	})
func (r *Router) SubRoute(prefix string, routes map[string]func() core.Node) core.Node {
	matchers := compileRoutes(routes)
	// Keys this sub-route contributed on its last render, so a later render
	// can drop them before merging its own (no stale sub-params).
	var lastKeys []string
	merge := func(sub map[string]string) {
		if len(sub) == 0 && len(lastKeys) == 0 {
			return
		}
		merged := copyParams(r.params.Peek())
		for _, k := range lastKeys {
			delete(merged, k)
		}
		lastKeys = lastKeys[:0]
		for k, v := range sub {
			merged[k] = v
			lastKeys = append(lastKeys, k)
		}
		r.setParams(merged)
	}
	// A scope that re-matches the sub-routes whenever the path changes. It runs
	// on the render loop, so no locking is needed (ADR-010).
	return &engine.ScopeNode{
		Deps: []core.SignalAccessor{r.Path},
		Render: func() core.Node {
			path := r.Path.Get()
			var sub string
			switch {
			case path == prefix:
				sub = "/"
			case strings.HasPrefix(path, prefix+"/"):
				sub = path[len(prefix):]
			default:
				merge(nil)
				return &engine.FragmentNode{}
			}
			if fn, ok := routes[sub]; ok {
				merge(nil)
				return keyByRoute(fn(), sub)
			}
			if fn, params, pattern, ok := matchPattern(matchers, sub); ok {
				merge(params)
				return keyByRoute(fn(), pattern)
			}
			merge(nil)
			r.notFound = true
			if fn, ok := routes["/404"]; ok {
				return keyByRoute(fn(), "/404")
			}
			return &engine.FragmentNode{}
		},
	}
}

// compileRoutes compiles the non-exact patterns (params or prefix wildcards)
// once, ordered most-specific-first: more literal segments first, then
// non-wildcard over wildcard, then longer patterns, then the pattern text as a
// final tie-break — so matching never depends on Go's randomized map order.
func compileRoutes(routes map[string]func() core.Node) []routeMatcher {
	var matchers []routeMatcher
	for pattern, fn := range routes {
		if strings.Contains(pattern, ":") || strings.HasSuffix(pattern, "/*") {
			matchers = append(matchers, compileMatcher(pattern, fn))
		}
	}
	sort.Slice(matchers, func(i, j int) bool {
		a, b := matchers[i], matchers[j]
		if a.literals != b.literals {
			return a.literals > b.literals
		}
		if a.wildcard != b.wildcard {
			return !a.wildcard // non-wildcard is more specific
		}
		if len(a.segs) != len(b.segs) {
			return len(a.segs) > len(b.segs)
		}
		return a.pattern < b.pattern
	})
	return matchers
}

// matchCompiled returns the handler and params of the first (most specific)
// matcher that accepts path.
func matchCompiled(matchers []routeMatcher, path string) (func() core.Node, map[string]string, bool) {
	fn, params, _, ok := matchPattern(matchers, path)
	return fn, params, ok
}

// matchPattern is matchCompiled that also reports the pattern that matched.
func matchPattern(matchers []routeMatcher, path string) (func() core.Node, map[string]string, string, bool) {
	pathSegs := segsOf(path)
	for _, m := range matchers {
		if params, ok := m.match(pathSegs); ok {
			return m.fn, params, m.pattern, true
		}
	}
	return nil, nil, "", false
}

// routeKey keys a route's content by the pattern that matched it, so a
// change of route remounts the content even when both routes render a
// component of the same name (#124), while the same pattern with new params
// keeps it (ParamSignal follows the params). A key the app set is kept
// inside it.
type routeKey struct {
	pattern string
	key     any
}

func keyByRoute(n core.Node, pattern string) core.Node {
	switch v := n.(type) {
	case *engine.ElementNode:
		if v != nil {
			v.Key = routeKey{pattern, v.Key}
		}
	case *engine.ComponentNode:
		if v != nil {
			v.Key = routeKey{pattern, v.Key}
		}
	case *engine.FragmentNode:
		if v != nil {
			for _, c := range v.Children {
				keyByRoute(c, pattern)
			}
		}
	}
	return n
}

// Guard wraps a route handler with an access check. If check returns true,
// the route handler runs; otherwise fallback is rendered. Use it for auth
// guards, feature flags, or any conditional rendering at the route level.
//
//	r.Route(map[string]func() core.Node{
//	    "/admin": router.Guard(isAdmin, loginPage, adminPanel),
//	})
func Guard(check func() bool, fallback, route func() core.Node) func() core.Node {
	return func() core.Node {
		if check() {
			return route()
		}
		return fallback()
	}
}

// Lazy defers a route handler's initialization: load runs once, the first time
// the route is matched, and its result is cached for later matches. Everything
// ships in the one WASM binary, so this defers setup work (building the handler
// closure, one-time state), not code loading — there is no dynamic import.
func Lazy(load func() func() core.Node) func() core.Node {
	var (
		once sync.Once
		fn   func() core.Node
	)
	return func() core.Node {
		once.Do(func() { fn = load() })
		return fn()
	}
}

type routeMatcher struct {
	pattern  string
	segs     []string // pattern segments; a trailing "*" matches the rest
	wildcard bool     // last segment is "*"
	literals int      // count of fixed (non-param, non-wildcard) segments
	fn       func() core.Node
}

func compileMatcher(pattern string, fn func() core.Node) routeMatcher {
	m := routeMatcher{pattern: pattern, segs: segsOf(pattern), fn: fn}
	for _, s := range m.segs {
		switch {
		case s == "*":
			m.wildcard = true
		case strings.HasPrefix(s, ":"):
			// param segment
		default:
			m.literals++
		}
	}
	return m
}

// match returns captured params if pathSegs matches, else (nil, false).
func (m routeMatcher) match(pathSegs []string) (map[string]string, bool) {
	var params map[string]string
	for i, seg := range m.segs {
		if seg == "*" {
			return params, true // trailing wildcard consumes the rest
		}
		if i >= len(pathSegs) {
			return nil, false
		}
		if strings.HasPrefix(seg, ":") {
			if params == nil {
				params = map[string]string{}
			}
			params[seg[1:]] = pathSegs[i]
			continue
		}
		if seg != pathSegs[i] {
			return nil, false
		}
	}
	if len(m.segs) != len(pathSegs) {
		return nil, false
	}
	return params, true
}

func segsOf(path string) []string {
	var out []string
	for _, s := range strings.Split(path, "/") {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func sameParams(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

// copyParams returns a shallow copy of the map (or a fresh map if nil).
func copyParams(m map[string]string) map[string]string {
	if m == nil {
		return map[string]string{}
	}
	cp := make(map[string]string, len(m))
	for k, v := range m {
		cp[k] = v
	}
	return cp
}

// parseQuery parses a query string like "?a=1&b=2" into a map; a repeated
// key keeps its last value.
func parseQuery(raw string) map[string]string {
	q := map[string]string{}
	for k, vs := range parseValues(raw) {
		q[k] = vs[len(vs)-1]
	}
	return q
}

// values is a query's parameters, as url.Values without net/url (#126).
type values map[string][]string

// parseValues parses a query string into every value of every key, in order.
// Unlike url.ParseQuery it never fails: a malformed escape is kept as text.
func parseValues(raw string) values {
	vals := values{}
	raw = strings.TrimPrefix(raw, "?")
	if raw == "" {
		return vals
	}
	for _, pair := range strings.Split(raw, "&") {
		k, v, _ := strings.Cut(pair, "=")
		if k != "" {
			k = unescapeQuery(k)
			vals[k] = append(vals[k], unescapeQuery(v))
		}
	}
	return vals
}

// encode is url.Values.Encode: "a=1&b=2", sorted by key.
func (v values) encode() string {
	keys := make([]string, 0, len(v))
	for k := range v {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		ek := escapeQuery(k)
		for _, val := range v[k] {
			if b.Len() > 0 {
				b.WriteByte('&')
			}
			b.WriteString(ek)
			b.WriteByte('=')
			b.WriteString(escapeQuery(val))
		}
	}
	return b.String()
}

// encodeQuery encodes a map into a query string like "a=1&b=2", sorted by
// key so the same map always gives the same string.
func encodeQuery(m map[string]string) string {
	vals := make(values, len(m))
	for k, v := range m {
		vals[k] = []string{v}
	}
	return vals.encode()
}

const upperHex = "0123456789ABCDEF"

// escapeQuery is url.QueryEscape: everything but letters, digits and -_.~ is
// %XX-escaped, and a space becomes '+'.
func escapeQuery(s string) string {
	n := 0
	for i := 0; i < len(s); i++ {
		if !unreserved(s[i]) {
			n++
		}
	}
	if n == 0 {
		return s
	}
	b := make([]byte, 0, len(s)+2*n)
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case unreserved(c):
			b = append(b, c)
		case c == ' ':
			b = append(b, '+')
		default:
			b = append(b, '%', upperHex[c>>4], upperHex[c&15])
		}
	}
	return string(b)
}

func unreserved(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || c == '-' || c == '_' || c == '.' || c == '~'
}

// unescapeQuery decodes a query component (%XX escapes and '+' as space), as
// url.QueryUnescape does; a malformed escape falls back to the raw text.
func unescapeQuery(s string) string {
	if !strings.ContainsAny(s, "%+") {
		return s
	}
	b := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '+':
			b = append(b, ' ')
		case '%':
			if i+2 >= len(s) || !isHex(s[i+1]) || !isHex(s[i+2]) {
				return s
			}
			b = append(b, unhex(s[i+1])<<4|unhex(s[i+2]))
			i += 2
		default:
			b = append(b, s[i])
		}
	}
	return string(b)
}

func isHex(c byte) bool {
	return '0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F'
}

func unhex(c byte) byte {
	switch {
	case '0' <= c && c <= '9':
		return c - '0'
	case 'a' <= c && c <= 'f':
		return c - 'a' + 10
	}
	return c - 'A' + 10
}

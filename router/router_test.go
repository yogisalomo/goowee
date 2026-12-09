package router

import (
	"testing"

	"github.com/yogisalomo/goowee/core"

	"github.com/yogisalomo/goowee/h"
	"github.com/yogisalomo/goowee/internal/dom"
	"github.com/yogisalomo/goowee/internal/engine"
)

func TestNewRouter(t *testing.T) {
	r := New("/")
	if r.Path.Get() != "/" {
		t.Fatalf("expected /, got %s", r.Path.Get())
	}
}

func TestNavigate(t *testing.T) {
	r := New("/")
	r.Navigate("/counter")
	if r.Path.Get() != "/counter" {
		t.Fatalf("expected /counter, got %s", r.Path.Get())
	}
}

func TestNavigateCallsNavFn(t *testing.T) {
	r := New("/")
	var called string
	r.SetNavFn(func(path string) {
		called = path
	})
	r.Navigate("/about")
	if called != "/about" {
		t.Fatalf("expected /about, got %s", called)
	}
}

func TestLink(t *testing.T) {
	r := New("/")
	link := r.Link("/counter", "Counter").(*engine.ElementNode)
	if link.Tag != "a" {
		t.Fatalf("expected a, got %s", link.Tag)
	}
	if len(link.Attrs) == 0 || link.Attrs[0].Value != "/counter" {
		t.Fatalf("expected href /counter, got %v", link.Attrs)
	}
}

func TestRouteExactMatch(t *testing.T) {
	r := New("/counter")
	var rendered string
	scope := r.Route(map[string]func() core.Node{
		"/": func() core.Node {
			rendered = "home"
			return &engine.ElementNode{Tag: "h1"}
		},
		"/counter": func() core.Node {
			rendered = "counter"
			return &engine.ElementNode{Tag: "div"}
		},
	}).(*engine.ScopeNode)
	scope.Render()
	if rendered != "counter" {
		t.Fatalf("expected counter, got %s", rendered)
	}
}

func TestRouteNoMatchReturns404(t *testing.T) {
	r := New("/unknown")
	scope := r.Route(map[string]func() core.Node{
		"/": func() core.Node {
			return &engine.ElementNode{Tag: "h1"}
		},
	}).(*engine.ScopeNode)
	result := scope.Render()
	if result == nil {
		t.Fatal("expected non-nil 404 node")
	}
	if el, ok := result.(*engine.ElementNode); !ok || el.Tag == "h1" {
		t.Fatalf("expected 404 fallback, got %T", result)
	}
}

func TestRouterIntegration(t *testing.T) {
	r := New("/")
	r.Navigate("/about")
	if r.Path.Get() != "/about" {
		t.Fatalf("expected /about, got %s", r.Path.Get())
	}
}

// #67: a plain primary click navigates in-app and prevents the browser's
// navigation; a modifier or non-primary click is left to the browser (open in
// a new tab/window).
func TestLinkNavigatesOnlyOnPlainClick(t *testing.T) {
	cases := []struct {
		name     string
		data     string
		navigate bool
	}{
		{"plain", `{"button":0}`, true},
		{"meta", `{"button":0,"metaKey":true}`, false},
		{"ctrl", `{"button":0,"ctrlKey":true}`, false},
		{"shift", `{"button":0,"shiftKey":true}`, false},
		{"alt", `{"button":0,"altKey":true}`, false},
		{"middle", `{"button":1}`, false},
	}
	for _, c := range cases {
		r := New("/")
		rd := dom.New()
		rd.Render(r.Link("/counter", "Counter", h.Class("nav")))
		opts, handled := rd.Registry.Dispatch(1, "click", c.data)
		if !handled {
			t.Fatalf("%s: click not handled", c.name)
		}
		if got := r.Path.Get() == "/counter"; got != c.navigate {
			t.Fatalf("%s: navigated=%v, want %v", c.name, got, c.navigate)
		}
		if opts.PreventDefault != c.navigate {
			t.Fatalf("%s: preventDefault=%v, want %v", c.name, opts.PreventDefault, c.navigate)
		}
	}
}

func TestLinkAcceptsExtraItems(t *testing.T) {
	link := New("/").Link("/about", "About", h.Class("nav"), h.AriaCurrent("page")).(*engine.ElementNode)
	var class, current string
	for _, a := range link.Attrs {
		switch a.Name {
		case "class":
			class = a.Value
		case "aria-current":
			current = a.Value
		}
	}
	if class != "nav" || current != "page" {
		t.Fatalf("extra items not applied: %+v", link.Attrs)
	}
}

func TestRouteDeterministicPrefixMatch(t *testing.T) {
	newRoutes := func(hits map[string]int) map[string]func() core.Node {
		return map[string]func() core.Node{
			"/docs/*":     func() core.Node { hits["docs"]++; return &engine.ElementNode{Tag: "div"} },
			"/docs/api/*": func() core.Node { hits["api"]++; return &engine.ElementNode{Tag: "section"} },
			"/*":          func() core.Node { hits["root"]++; return &engine.ElementNode{Tag: "main"} },
		}
	}

	cases := map[string]string{
		"/docs/api/v1": "api",  // most specific prefix wins
		"/docs/readme": "docs", // less specific
		"/other":       "root", // catch-all
	}

	// Build the router fresh many times so different map-iteration orders all
	// resolve the same way (the old code iterated the map directly → random).
	for path, want := range cases {
		for i := 0; i < 50; i++ {
			hits := map[string]int{}
			r := New(path)
			r.Route(newRoutes(hits)).(*engine.ScopeNode).Render()
			if hits[want] != 1 {
				t.Fatalf("path %s: expected %q to match once, got %v", path, want, hits)
			}
			total := hits["docs"] + hits["api"] + hits["root"]
			if total != 1 {
				t.Fatalf("path %s: expected exactly one match, got %v", path, hits)
			}
		}
	}
}

func TestRouteExactBeatsPrefix(t *testing.T) {
	got := ""
	r := New("/docs")
	r.Route(map[string]func() core.Node{
		"/docs":   func() core.Node { got = "exact"; return &engine.ElementNode{Tag: "div"} },
		"/docs/*": func() core.Node { got = "prefix"; return &engine.ElementNode{Tag: "section"} },
	}).(*engine.ScopeNode).Render()
	if got != "exact" {
		t.Fatalf("expected exact match to win, got %q", got)
	}
}

func TestRouteParamMatch(t *testing.T) {
	got := ""
	r := New("/users/42/posts/7")
	r.Route(map[string]func() core.Node{
		"/users/:uid/posts/:pid": func() core.Node {
			got = "match"
			return &engine.ElementNode{Tag: "div"}
		},
	}).(*engine.ScopeNode).Render()
	if got != "match" {
		t.Fatal("expected param route to match")
	}
	if r.Param("uid") != "42" || r.Param("pid") != "7" {
		t.Fatalf("captured params uid=%q pid=%q", r.Param("uid"), r.Param("pid"))
	}
}

func TestRouteExactBeatsParam(t *testing.T) {
	got := ""
	r := New("/todos/new")
	r.Route(map[string]func() core.Node{
		"/todos/new": func() core.Node { got = "exact"; return &engine.ElementNode{Tag: "div"} },
		"/todos/:id": func() core.Node { got = "param"; return &engine.ElementNode{Tag: "span"} },
	}).(*engine.ScopeNode).Render()
	if got != "exact" {
		t.Fatalf("expected exact /todos/new to win, got %q", got)
	}
}

func TestRouteParamMoreLiteralsWin(t *testing.T) {
	got := ""
	r := New("/x/y")
	r.Route(map[string]func() core.Node{
		"/:a/:b": func() core.Node { got = "generic"; return &engine.ElementNode{Tag: "div"} },
		"/x/:b":  func() core.Node { got = "specific"; return &engine.ElementNode{Tag: "span"} },
	}).(*engine.ScopeNode).Render()
	if got != "specific" {
		t.Fatalf("more-literal route should win, got %q", got)
	}
}

func TestRouteParamSegmentCountMustMatch(t *testing.T) {
	got := "none"
	r := New("/users/1/extra")
	r.Route(map[string]func() core.Node{
		"/users/:id": func() core.Node { got = "match"; return &engine.ElementNode{Tag: "div"} },
	}).(*engine.ScopeNode).Render()
	if got != "none" {
		t.Fatalf("param route should not match a different segment count, got %q", got)
	}
}

func TestNavigateReplace(t *testing.T) {
	r := New("/")
	r.NavigateReplace("/settings")
	if r.Path.Get() != "/settings" {
		t.Fatalf("expected /settings, got %s", r.Path.Get())
	}
}

func TestNavigateReplaceCallsReplaceFn(t *testing.T) {
	r := New("/")
	var called string
	r.replaceFn = func(path string) { called = path }
	r.NavigateReplace("/replace")
	if called != "/replace" {
		t.Fatalf("expected /replace, got %s", called)
	}
}

func TestNavigateReplaceDoesNotCallNavFn(t *testing.T) {
	r := New("/")
	var navCalled bool
	r.navFn = func(path string) { navCalled = true }
	r.replaceFn = func(path string) {}
	r.NavigateReplace("/replace")
	if navCalled {
		t.Fatal("NavigateReplace should not call navFn (pushState)")
	}
}

func TestBackCallsBackFn(t *testing.T) {
	r := New("/")
	var called bool
	r.backFn = func() { called = true }
	r.Back()
	if !called {
		t.Fatal("expected backFn to be called")
	}
}

func TestForwardCallsForwardFn(t *testing.T) {
	r := New("/")
	var called bool
	r.forwardFn = func() { called = true }
	r.Forward()
	if !called {
		t.Fatal("expected forwardFn to be called")
	}
}

func TestSubRouteExactPrefix(t *testing.T) {
	r := New("/dashboard")
	sub := r.SubRoute("/dashboard", map[string]func() core.Node{
		"/": func() core.Node { return &engine.ElementNode{Tag: "div"} },
	})
	scope, ok := sub.(*engine.ScopeNode)
	if !ok {
		t.Fatalf("expected *engine.ScopeNode, got %T", sub)
	}
	result := scope.Render()
	if _, ok := result.(*engine.ElementNode); !ok {
		t.Fatal("expected SubRoute to render when path matches prefix")
	}
}

func TestSubRouteNestedPath(t *testing.T) {
	r := New("/dashboard/settings")
	var rendered string
	sub := r.SubRoute("/dashboard", map[string]func() core.Node{
		"/":         func() core.Node { rendered = "home"; return &engine.ElementNode{Tag: "div"} },
		"/settings": func() core.Node { rendered = "settings"; return &engine.ElementNode{Tag: "section"} },
	})
	scope, ok := sub.(*engine.ScopeNode)
	if !ok {
		t.Fatalf("expected *engine.ScopeNode, got %T", sub)
	}
	scope.Render()
	if rendered != "settings" {
		t.Fatalf("expected 'settings', got %q", rendered)
	}
}

func TestSubRouteNoMatchReturnsEmpty(t *testing.T) {
	r := New("/other")
	sub := r.SubRoute("/dashboard", map[string]func() core.Node{
		"/": func() core.Node { return &engine.ElementNode{Tag: "div"} },
	})
	scope, ok := sub.(*engine.ScopeNode)
	if !ok {
		t.Fatalf("expected *engine.ScopeNode, got %T", sub)
	}
	result := scope.Render()
	if _, ok := result.(*engine.FragmentNode); !ok {
		t.Fatalf("expected empty FragmentNode when prefix doesn't match, got %T", result)
	}
}

func TestSubRouteUpdatesOnPathChange(t *testing.T) {
	r := New("/dashboard")
	var rendered string
	sub := r.SubRoute("/dashboard", map[string]func() core.Node{
		"/":         func() core.Node { rendered = "home"; return &engine.ElementNode{Tag: "div"} },
		"/settings": func() core.Node { rendered = "settings"; return &engine.ElementNode{Tag: "section"} },
	})
	scope, ok := sub.(*engine.ScopeNode)
	if !ok {
		t.Fatalf("expected *engine.ScopeNode, got %T", sub)
	}
	scope.Render()
	if rendered != "home" {
		t.Fatalf("expected 'home', got %q", rendered)
	}

	r.Path.Set("/dashboard/settings")
	scope.Render()
	if rendered != "settings" {
		t.Fatalf("expected 'settings' after path change, got %q", rendered)
	}
}

func TestGuardPassesWhenTrue(t *testing.T) {
	var ran bool
	guarded := Guard(func() bool { return true }, func() core.Node {
		return &engine.ElementNode{Tag: "p"}
	}, func() core.Node {
		ran = true
		return &engine.ElementNode{Tag: "div"}
	})
	guarded()
	if !ran {
		t.Fatal("expected guarded route to run when check passes")
	}
}

func TestGuardFallsBackWhenFalse(t *testing.T) {
	var ran, fellBack bool
	guarded := Guard(func() bool { return false }, func() core.Node {
		fellBack = true
		return &engine.ElementNode{Tag: "p"}
	}, func() core.Node {
		ran = true
		return &engine.ElementNode{Tag: "div"}
	})
	guarded()
	if ran {
		t.Fatal("expected guarded route NOT to run when check fails")
	}
	if !fellBack {
		t.Fatal("expected fallback to render when check fails")
	}
}

func TestGuardWithRoute(t *testing.T) {
	// Integration: Guard wraps a route handler.
	r := New("/admin")
	authenticated := true
	var rendered string
	r.Route(map[string]func() core.Node{
		"/": func() core.Node { return &engine.ElementNode{Tag: "div"} },
		"/admin": Guard(func() bool { return authenticated },
			func() core.Node { rendered = "login"; return &engine.ElementNode{Tag: "div"} },
			func() core.Node { rendered = "admin"; return &engine.ElementNode{Tag: "div"} },
		),
	}).(*engine.ScopeNode).Render()
	if rendered != "admin" {
		t.Fatalf("expected 'admin', got %q", rendered)
	}
}

func TestLazyLoadsOnce(t *testing.T) {
	loadCount := 0
	lazy := Lazy(func() func() core.Node {
		loadCount++
		return func() core.Node { return &engine.ElementNode{Tag: "div"} }
	})

	lazy()
	if loadCount != 1 {
		t.Fatalf("expected loadCount=1 after first call, got %d", loadCount)
	}

	lazy()
	if loadCount != 1 {
		t.Fatalf("expected loadCount=1 after second call (cached), got %d", loadCount)
	}
}

func TestLazyWithRoute(t *testing.T) {
	var loaded bool
	r := New("/heavy")
	r.Route(map[string]func() core.Node{
		"/": func() core.Node { return &engine.ElementNode{Tag: "div"} },
		"/heavy": Lazy(func() func() core.Node {
			loaded = true
			return func() core.Node { return &engine.ElementNode{Tag: "section"} }
		}),
	}).(*engine.ScopeNode).Render()
	if !loaded {
		t.Fatal("expected Lazy route to load when matched")
	}
}

func TestParamSignalReactive(t *testing.T) {
	r := New("/todos/1")
	scope := r.Route(map[string]func() core.Node{
		"/todos/:id": func() core.Node { return &engine.ElementNode{Tag: "div"} },
	}).(*engine.ScopeNode)
	scope.Render() // match /todos/1
	id := r.ParamSignal("id")
	if id.Get() != "1" || r.Param("id") != "1" {
		t.Fatalf("initial id: signal=%q param=%q", id.Get(), r.Param("id"))
	}

	// Navigate to a new param value; the derived signal must update (this is
	// what lets a preserved component re-render on param change).
	r.Path.Set("/todos/2")
	scope.Render()
	if id.Get() != "2" {
		t.Fatalf("ParamSignal did not react to param change: %q", id.Get())
	}
	if r.Param("id") != "2" {
		t.Fatalf("Param snapshot not updated: %q", r.Param("id"))
	}
}

func TestStripBase(t *testing.T) {
	cases := []struct{ path, base, want string }{
		{"/counter", "", "/counter"}, // no base
		{"/goowee", "/goowee", "/"},  // base root → "/"
		{"/goowee/counter", "/goowee", "/counter"},
		{"/goowee/greet/alice", "/goowee", "/greet/alice"},
		{"/other", "/goowee", "/other"}, // outside base, unchanged
	}
	for _, c := range cases {
		if got := stripBase(c.path, c.base); got != c.want {
			t.Errorf("stripBase(%q,%q)=%q want %q", c.path, c.base, got, c.want)
		}
	}
}

func TestBasePathLinkAndNavigate(t *testing.T) {
	r := New("/")
	r.base = "/goowee"
	var pushed string
	r.navFn = func(url string) { pushed = url }

	link := r.Link("/counter", "Counter").(*engine.ElementNode)
	if link.Attrs[0].Value != "/goowee/counter" {
		t.Fatalf("Link href = %q, want /goowee/counter", link.Attrs[0].Value)
	}
	r.Navigate("/counter")
	if r.Path.Get() != "/counter" {
		t.Fatalf("internal Path = %q, want /counter (base-relative)", r.Path.Get())
	}
	if pushed != "/goowee/counter" {
		t.Fatalf("pushState url = %q, want /goowee/counter", pushed)
	}
}

// SubRoute used to range over its routes map, so overlapping patterns matched
// at random (#62). It must be as deterministic as Route: most specific wins.
func TestSubRouteMatchingIsDeterministic(t *testing.T) {
	for i := 0; i < 300; i++ {
		r := New("/users/42")
		var got string
		sub := r.SubRoute("/users", map[string]func() core.Node{
			"/:id":       func() core.Node { got = "param"; return &engine.ElementNode{Tag: "p"} },
			"/*":         func() core.Node { got = "wildcard"; return &engine.ElementNode{Tag: "p"} },
			"/:id/edit":  func() core.Node { got = "edit"; return &engine.ElementNode{Tag: "p"} },
			"/new/*":     func() core.Node { got = "new"; return &engine.ElementNode{Tag: "p"} },
			"/:a/:b/*":   func() core.Node { got = "deep"; return &engine.ElementNode{Tag: "p"} },
			"/:x/:y/:z/": func() core.Node { got = "three"; return &engine.ElementNode{Tag: "p"} },
		}).(*engine.ScopeNode)
		sub.Render()
		if got != "param" {
			t.Fatalf("run %d: /users/42 should match /:id, got %q", i, got)
		}
		if r.Param("id") != "42" {
			t.Fatalf("run %d: want id=42, got %q", i, r.Param("id"))
		}
		r.Path.Set("/users/new/x")
		sub.Render()
		if got != "new" {
			t.Fatalf("run %d: /users/new/x should match /new/* (a literal beats params), got %q", i, got)
		}
	}
}

// A sub-route's params merge into the parent route's instead of replacing them,
// and a later render drops the keys it no longer matches.
func TestSubRouteMergesAndClearsParams(t *testing.T) {
	r := New("/org/acme/widgets")
	var repo string
	route := r.Route(map[string]func() core.Node{
		"/org/:org/*": func() core.Node {
			return r.SubRoute("/org/"+r.Param("org"), map[string]func() core.Node{
				"/":      func() core.Node { repo = ""; return &engine.ElementNode{Tag: "p"} },
				"/:repo": func() core.Node { repo = r.Param("repo"); return &engine.ElementNode{Tag: "p"} },
			})
		},
	}).(*engine.ScopeNode)
	sub := route.Render().(*engine.ScopeNode)
	sub.Render()
	if r.Param("org") != "acme" || repo != "widgets" {
		t.Fatalf("want org=acme repo=widgets, got org=%q repo=%q", r.Param("org"), repo)
	}

	r.Path.Set("/org/acme")
	sub = route.Render().(*engine.ScopeNode)
	sub.Render()
	if r.Param("org") != "acme" || r.Param("repo") != "" {
		t.Fatalf("after leaving /:repo want org=acme and no repo, got %v", r.Params().Get())
	}

	// Without a parent Route resetting params, the sub-route still drops its
	// own stale keys.
	r2 := New("/users/7")
	s2 := r2.SubRoute("/users", map[string]func() core.Node{
		"/":    func() core.Node { return &engine.ElementNode{Tag: "p"} },
		"/:id": func() core.Node { return &engine.ElementNode{Tag: "p"} },
	}).(*engine.ScopeNode)
	s2.Render()
	if r2.Param("id") != "7" {
		t.Fatalf("want id=7, got %q", r2.Param("id"))
	}
	r2.Path.Set("/users")
	s2.Render()
	if r2.Param("id") != "" {
		t.Fatalf("stale sub-route param survived: %v", r2.Params().Get())
	}
}

func TestLinkToAndSetBasePath(t *testing.T) {
	r := New("/")
	r.SetBasePath("/goowee/")
	if r.BasePath() != "/goowee" {
		t.Fatalf("trailing slash should be trimmed, got %q", r.BasePath())
	}
	a := r.LinkTo("/tutorial", h.Class("brand"), h.Span(h.Text("x"))).(*engine.ElementNode)
	var href string
	for _, at := range a.Attrs {
		if at.Name == "href" {
			href = at.Value
		}
	}
	if href != "/goowee/tutorial" || len(a.Children) != 1 {
		t.Fatalf("LinkTo: href=%q children=%d", href, len(a.Children))
	}
	rd := dom.New()
	rd.Render(a)
	if opts, _ := rd.Registry.Dispatch(1, "click", `{"button":0}`); !opts.PreventDefault || r.Path.Get() != "/tutorial" {
		t.Fatal("a plain click navigates in-app (base-relative)")
	}
}

// #120: a target with a query (and fragment) sets Path and Query apart, and
// history gets the whole URL.
func TestNavigateSplitsQueryAndFragment(t *testing.T) {
	r := New("/")
	r.base = "/app"
	var pushed, replaced string
	r.navFn = func(url string) { pushed = url }
	r.replaceFn = func(url string) { replaced = url }
	var id, thread string
	view := r.Route(map[string]func() core.Node{
		"/r/:id": func() core.Node {
			id, thread = r.Param("id"), r.QueryParam("t")
			return &engine.ElementNode{Tag: "div"}
		},
	}).(*engine.ScopeNode)

	r.Navigate("/r/2?t=20&q=a%20b#latest")
	view.Render()
	if r.Path.Get() != "/r/2" || id != "2" || thread != "20" || r.QueryParam("q") != "a b" {
		t.Fatalf("Path %q, id %q, t %q, q %q", r.Path.Get(), id, thread, r.QueryParam("q"))
	}
	if pushed != "/app/r/2?t=20&q=a%20b#latest" {
		t.Fatalf("pushState url %q", pushed)
	}

	// No query: the old one doesn't linger.
	r.Navigate("/r/3")
	if r.Path.Get() != "/r/3" || len(r.Query.Get()) != 0 || pushed != "/app/r/3" {
		t.Fatalf("Path %q, Query %v, url %q", r.Path.Get(), r.Query.Get(), pushed)
	}

	// Query only: same page; fragment only: same page and query.
	r.NavigateReplace("?t=5")
	if r.Path.Get() != "/r/3" || r.QueryParam("t") != "5" || replaced != "/app/r/3?t=5" {
		t.Fatalf("query-only: Path %q, t %q, url %q", r.Path.Get(), r.QueryParam("t"), replaced)
	}
	r.NavigateReplace("#bottom")
	if r.Path.Get() != "/r/3" || r.QueryParam("t") != "5" || replaced != "/app/r/3?t=5#bottom" {
		t.Fatalf("fragment-only: Path %q, t %q, url %q", r.Path.Get(), r.QueryParam("t"), replaced)
	}
}

// QueryParamSignal and ParamSignal follow a link with a query, the way Dure
// opens a room with a thread (/r/<room>?t=<thread>).
func TestLinkWithQueryUpdatesSignals(t *testing.T) {
	r := New("/")
	view := r.Route(map[string]func() core.Node{
		"/":      func() core.Node { return &engine.ElementNode{Tag: "p"} },
		"/r/:id": func() core.Node { return &engine.ElementNode{Tag: "div"} },
	}).(*engine.ScopeNode)
	room, thread := r.ParamSignal("id"), r.QueryParamSignal("t")
	if href := r.Link("/r/7?t=42", "open").(*engine.ElementNode).Attrs[0].Value; href != "/r/7?t=42" {
		t.Fatalf("href %q", href)
	}
	r.Navigate("/r/7?t=42") // what a plain click on that link does
	view.Render()
	if room.Get() != "7" || thread.Get() != "42" {
		t.Fatalf("ParamSignal %q, QueryParamSignal %q", room.Get(), thread.Get())
	}
}

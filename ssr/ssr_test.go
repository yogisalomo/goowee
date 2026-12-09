package ssr

import (
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/yogisalomo/goowee/core"
	"github.com/yogisalomo/goowee/h"
	"github.com/yogisalomo/goowee/hooks"
	"github.com/yogisalomo/goowee/internal/dom"
	"github.com/yogisalomo/goowee/internal/engine"
	"github.com/yogisalomo/goowee/internal/hydratetest"
)

func TestSSRBindingHelpers(t *testing.T) {
	num := core.NewSignal(7)
	active := core.NewSignal(true)
	left := core.NewSignal(10.0)
	hidden := core.NewSignal(false)
	open := core.NewSignal(true)
	pressed := core.NewSignal(false)
	multi := core.NewSignal([]string{"b"})

	node := h.Div(
		h.Class("base"), h.ClassIf("active", active),
		h.StyleProp("color", core.NewSignal("red")), h.StylePx("left", left),
		h.Input(h.Type("number"), h.BindNumber(num)),
		h.Select(h.BindSelectMulti(multi),
			h.Option(h.Value("a"), h.Text("A")),
			h.Option(h.Value("b"), h.Text("B"))),
		h.Button(h.HiddenS(hidden), h.AriaExpandedS(open), h.Text("menu")),
		h.Button(h.BindAttr("aria-pressed", pressed), h.Text("toggle")),
	)
	body, _ := New().Render(node)
	for _, want := range []string{
		`class="base active"`,
		`style="color:red;left:10px"`,
		`value="7"`,
		`multiple`,
		`value="b" selected`,
		`aria-expanded="true"`,
		`aria-pressed="false"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("SSR output missing %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, `hidden`) {
		t.Errorf("hidden=false should not render the attribute:\n%s", body)
	}
}

func TestSSRRender(t *testing.T) {
	n := &engine.ElementNode{
		Tag:   "div",
		Attrs: []engine.Attr{{Name: "class", Value: "greeting"}},
		Children: []core.Node{
			&engine.TextNode{Value: "hello"},
		},
	}
	r := New()
	html, _ := r.Render(n)
	if !strings.HasPrefix(html, HydrationMarker) {
		t.Fatal("expected the hydration marker")
	}
	if !strings.Contains(html, "greeting") {
		t.Fatal("expected class")
	}
	if !strings.Contains(html, "hello") {
		t.Fatal("expected text")
	}
}

// A bound textContent is rendered as the element's content (the client sets
// it as a property; SSR used to leave the element empty until an update).
func TestSSRBoundTextContent(t *testing.T) {
	count := core.NewSignal(7)
	n := &engine.ElementNode{
		Tag:   "button",
		Attrs: []engine.Attr{{Name: "class", Value: "btn"}},
		Binds: []engine.Bind{{
			Target: engine.BindToProp, Name: "textContent", Signal: count,
		}},
	}
	html, _ := New().Render(n)
	if html != HydrationMarker+`<button class="btn">7</button>` {
		t.Fatalf("got %s", html)
	}
}

func TestSSRFragment(t *testing.T) {
	n := &engine.FragmentNode{
		Children: []core.Node{
			&engine.ElementNode{Tag: "span", Attrs: []engine.Attr{{Name: "class", Value: "a"}}},
			&engine.ElementNode{Tag: "span", Attrs: []engine.Attr{{Name: "class", Value: "b"}}},
		},
	}
	r := New()
	html, _ := r.Render(n)
	if !strings.HasPrefix(html, HydrationMarker) {
		t.Fatal("expected the hydration marker")
	}
}

func TestSSRTextNodeSignal(t *testing.T) {
	label := core.NewSignal("hello")
	n := &engine.ElementNode{
		Tag: "p",
		Children: []core.Node{
			&engine.TextNode{Value: label},
		},
	}
	html, _ := New().Render(n)
	if html != HydrationMarker+`<p>hello</p>` {
		t.Fatalf("got %s", html)
	}
}

func TestSSRComponentNode(t *testing.T) {
	comp := core.Component("MyComp", func() core.Node {
		return &engine.ElementNode{
			Tag:   "p",
			Attrs: []engine.Attr{{Name: "class", Value: "comp"}},
		}
	})
	r := New()
	html, _ := r.Render(comp)
	if !strings.HasPrefix(html, HydrationMarker) {
		t.Fatal("expected the hydration marker")
	}
	if !strings.Contains(html, "comp") {
		t.Fatal("expected class")
	}
}

func TestSSRScopeNode(t *testing.T) {
	comp := engine.ScopeNode{
		Render: func() core.Node {
			return &engine.ElementNode{
				Tag:   "p",
				Attrs: []engine.Attr{{Name: "class", Value: "scoped"}},
			}
		},
	}
	r := New()
	html, _ := r.Render(&comp)
	if !strings.Contains(html, "scoped") {
		t.Fatal("expected class from scope")
	}
	if !strings.HasPrefix(html, HydrationMarker) {
		t.Fatal("expected the hydration marker")
	}
}

// The client's hydrating render claims the server's markup node for node
// (ADR-033): the same tree, walked in the same order.
func TestSSRHydrationClaimsEveryNode(t *testing.T) {
	comp := func() core.Node {
		return core.Component("IDTest", func() core.Node {
			count, _ := hooks.UseState(0)
			return h.Div(
				&engine.ElementNode{
					Tag:   "span",
					Attrs: []engine.Attr{{Name: "class", Value: "test"}},
					Binds: []engine.Bind{{Target: engine.BindToProp, Name: "textContent", Signal: count}},
				},
				h.Text("a"), h.TextS(count), h.P(h.Text("b")),
			)
		})
	}
	html, _ := New().Render(comp())
	domR := dom.New()
	domR.SetHydrating(true)
	muts, _ := domR.Render(comp())
	claimed, mismatches := hydratetest.Claim(html, muts)
	if len(mismatches) > 0 || len(claimed) != 6 {
		t.Fatalf("claimed %d of 6: %v\n%s", len(claimed), mismatches, html)
	}
}

// #105: RawS server-renders like Raw (its HTML inside a <div>), and the client
// claims that div on hydration and updates it in place afterwards.
func TestSSRRawSHydrates(t *testing.T) {
	body := core.NewSignal("<b>pending</b>")
	app := func() core.Node { return h.Section(h.RawS(body)) }
	page, _ := New().Render(app())
	r := dom.New()
	r.SetHydrating(true)
	muts, _ := r.Render(app())
	rawID := 0
	for _, m := range muts {
		if m.Type == engine.MutSetProperty && m.Key == "innerHTML" {
			t.Fatalf("hydration rewrote the server's raw HTML: %v", m)
		}
		if m.Type == engine.MutHydrate && m.Val() == "div" {
			rawID = m.NodeID
		}
	}
	if rawID == 0 || !strings.Contains(page, `<section><div><b>pending</b></div><!--/--></section>`) {
		t.Fatalf("SSR %s, hydration claims div %d", page, rawID)
	}
	body.Set("<b>approved</b>")
	muts = r.Scheduler.Flush()
	if len(muts) != 1 || muts[0].NodeID != rawID || muts[0].Val() != "<b>approved</b>" {
		t.Fatalf("update after hydration: %v", muts)
	}
}

func TestSSREscapeHTML(t *testing.T) {
	n := &engine.TextNode{Value: "a < b & c > d"}
	r := New()
	html, _ := r.Render(n)
	if !strings.Contains(html, "&lt;") || !strings.Contains(html, "&amp;") || !strings.Contains(html, "&gt;") {
		t.Fatalf("expected escaped HTML, got %s", html)
	}
}

func TestAttrEscaping(t *testing.T) {
	n := &engine.ElementNode{
		Tag:   "div",
		Attrs: []engine.Attr{{Name: "title", Value: `he said "hello"`}},
	}
	r := New()
	html, _ := r.Render(n)
	if !strings.Contains(html, "&quot;") {
		t.Fatalf("expected escaped attribute value, got %s", html)
	}
}

func TestVoidElements(t *testing.T) {
	n := &engine.ElementNode{
		Tag: "br",
	}
	r := New()
	html, _ := r.Render(n)
	if strings.Contains(html, "</br>") {
		t.Fatalf("expected no closing tag for void element, got %s", html)
	}
	if !strings.HasSuffix(strings.TrimSpace(html), ">") {
		t.Fatalf("expected void element to end with >, got %s", html)
	}

	input := &engine.ElementNode{
		Tag:   "input",
		Attrs: []engine.Attr{{Name: "type", Value: "text"}},
	}
	html2, _ := r.Render(input)
	if strings.Contains(html2, "</input>") {
		t.Fatalf("expected no closing tag for void input, got %s", html2)
	}
}

func TestBoolPropsAsAttributes(t *testing.T) {
	n := &engine.ElementNode{
		Tag: "input",
		Props: []engine.Prop{
			{Name: "disabled", Value: true},
		},
	}
	r := New()
	html, _ := r.Render(n)
	if !strings.Contains(html, " disabled") {
		t.Fatalf("expected disabled attribute, got %s", html)
	}

	n2 := &engine.ElementNode{
		Tag: "input",
		Props: []engine.Prop{
			{Name: "disabled", Value: false},
		},
	}
	html2, _ := r.Render(n2)
	if strings.Contains(html2, "disabled") {
		t.Fatalf("expected no disabled attribute when false, got %s", html2)
	}

	n3 := &engine.ElementNode{
		Tag: "input",
		Props: []engine.Prop{
			{Name: "readOnly", Value: true},
		},
	}
	html3, _ := r.Render(n3)
	if !strings.Contains(html3, " readonly") {
		t.Fatalf("expected readonly attribute, got %s", html3)
	}
}

func TestBindSerialization(t *testing.T) {
	sig := core.NewSignal("hello")
	n := &engine.ElementNode{
		Tag: "div",
		Binds: []engine.Bind{{
			Target: engine.BindToAttr, Name: "title", Signal: sig,
		}},
	}
	r := New()
	html, _ := r.Render(n)
	if !strings.Contains(html, `title="hello"`) {
		t.Fatalf("expected title attribute with resolved value, got %s", html)
	}
}

// Concurrent server renders must not share the frame stack. With the old
// package-global renderStack this races (and can cross-wire frames); each
// render now runs under its own RenderContext. Run under -race.
func TestConcurrentServerRendersNoRace(t *testing.T) {
	build := func(n int) core.Node {
		return core.Component("Outer", func() core.Node {
			return &engine.ElementNode{Tag: "div", Children: []core.Node{
				core.Component("Inner", func() core.Node {
					return &engine.ElementNode{Tag: "span", Children: []core.Node{
						&engine.TextNode{Value: fmt.Sprintf("n=%d", n)},
					}}
				}),
			}}
		})
	}

	const goroutines = 64
	var wg sync.WaitGroup
	errs := make(chan string, goroutines)
	for i := 0; i < goroutines; i++ {
		i := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, _ := New().Render(build(i))
			if want := fmt.Sprintf("n=%d</span>", i); !strings.Contains(got, want) {
				errs <- fmt.Sprintf("render %d missing %q in %q", i, want, got)
			}
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Error(e)
	}
}

// Effects/OnMount must not execute during a server render (they'd leak a
// goroutine or subscription per request, never cleaned up server-side).
func TestServerRenderSkipsEffects(t *testing.T) {
	var ran int32
	comp := core.Component("Effectful", func() core.Node {
		hooks.OnMount(func() func() {
			atomic.AddInt32(&ran, 1)
			return nil
		})
		return &engine.ElementNode{Tag: "div", Children: []core.Node{&engine.TextNode{Value: "x"}}}
	})

	html, _ := New().Render(comp)
	if !strings.Contains(html, "x") {
		t.Fatalf("expected rendered content, got %q", html)
	}
	if atomic.LoadInt32(&ran) != 0 {
		t.Fatalf("OnMount ran during ssr.Render (ran=%d), should be skipped server-side", ran)
	}
}

func TestSSRMetadata(t *testing.T) {
	body, head := New().Render(
		h.Div(
			h.Metadata(
				h.Title("Test Page"),
				h.Meta(h.Name("description"), h.Content("A test page")),
				h.Link(h.Rel("canonical"), h.Href("https://example.com")),
			),
			h.P(h.Text("hello")),
		),
	)
	if !strings.Contains(head, `<title>Test Page</title>`) {
		t.Fatalf("expected <title> in head, got %q", head)
	}
	if !strings.Contains(head, `<meta name="description" content="A test page"`) {
		t.Fatalf("expected meta description in head, got %q", head)
	}
	if !strings.Contains(head, `<link rel="canonical" href="https://example.com"`) {
		t.Fatalf("expected canonical link in head, got %q", head)
	}
	if !strings.Contains(body, `hello`) {
		t.Fatalf("expected body content, got %q", body)
	}
	if strings.Contains(body, `<title>`) {
		t.Fatal("head content must not leak into body")
	}
}

func TestSSRMetadataLLM(t *testing.T) {
	_, head := New().Render(
		h.Div(
			h.Metadata(
				h.LLM("home page", "Welcome page of the Goowee framework", "go", "wasm", "ui"),
				h.JSONLD(map[string]any{"@context": "https://schema.org", "@type": "WebPage"}),
			),
		),
	)
	if !strings.Contains(head, `<meta name="llm" content="purpose=home page;context=Welcome page of the Goowee framework;keywords=go;keywords=wasm;keywords=ui"`) {
		t.Fatalf("expected llm meta in head, got %q", head)
	}
	if !strings.Contains(head, `<script type="application/ld+json">`) {
		t.Fatalf("expected JSON-LD script in head, got %q", head)
	}
	if !strings.Contains(head, `{"@context":"https://schema.org","@type":"WebPage"}`) {
		t.Fatalf("expected JSON-LD content in head, got %q", head)
	}
}

func TestSSRMetadataPage(t *testing.T) {
	_, head := New().Render(
		h.Div(
			h.Metadata(
				h.Page(h.PageMeta{
					Title:       "My Page",
					Description: "A test page",
					Canonical:   "https://example.com",
					Author:      "Test Author",
					Keywords:    []string{"go", "wasm", "ui"},
					Image:       "https://example.com/og.png",
					SiteName:    "Example",
				}),
			),
		),
	)
	tests := []struct{ name, substr string }{
		{"title", `<title>My Page</title>`},
		{"charset", `<meta charset="utf-8"`},
		{"viewport", `<meta name="viewport" content="width=device-width, initial-scale=1"`},
		{"description", `<meta name="description" content="A test page"`},
		{"canonical", `<link rel="canonical" href="https://example.com"`},
		{"author", `<meta name="author" content="Test Author"`},
		{"keywords", `<meta name="keywords" content="go, wasm, ui"`},
		{"og:title", `<meta property="og:title" content="My Page"`},
		{"og:description", `<meta property="og:description" content="A test page"`},
		{"og:image", `<meta property="og:image" content="https://example.com/og.png"`},
		{"og:locale", `<meta property="og:locale" content="en_US"`},
		{"og:site_name", `<meta property="og:site_name" content="Example"`},
		{"twitter:title", `<meta name="twitter:title" content="My Page"`},
		{"twitter:description", `<meta name="twitter:description" content="A test page"`},
		{"twitter:image", `<meta name="twitter:image" content="https://example.com/og.png"`},
		{"twitter:card", `<meta name="twitter:card" content="summary_large_image"`},
		{"JSON-LD", `<script type="application/ld+json">`},
		{"LLM", `<meta name="llm" content="purpose=My Page;context=A test page;keywords=go;keywords=wasm;keywords=ui"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !strings.Contains(head, tt.substr) {
				t.Errorf("expected %q in head, got %q", tt.substr, head)
			}
		})
	}
	// Body must not leak head content.
	if strings.Contains(head, `<div`) {
		t.Error("head must not contain body elements")
	}
}

func TestSSRMetadataPageMinimal(t *testing.T) {
	_, head := New().Render(
		h.Div(
			h.Metadata(h.Page(h.PageMeta{Title: "Minimal"})),
		),
	)
	if !strings.Contains(head, `<title>Minimal</title>`) {
		t.Fatalf("expected title, got %q", head)
	}
	if strings.Contains(head, `<meta name="description"`) {
		t.Fatal("expected no description when empty")
	}
	if !strings.Contains(head, `<meta property="og:locale" content="en_US"`) {
		t.Fatalf("expected og:locale default, got %q", head)
	}
	if !strings.Contains(head, `<meta name="llm"`) {
		t.Fatalf("expected LLM meta, got %q", head)
	}
}

func TestSSRMetadataMultiple(t *testing.T) {
	// Multiple Metadata blocks accumulate.
	_, head := New().Render(
		h.Div(
			h.Metadata(h.Title("Page")),
			h.Metadata(h.Meta(h.Name("description"), h.Content("Desc"))),
		),
	)
	if !strings.Contains(head, `<title>Page</title>`) {
		t.Fatalf("expected title, got %q", head)
	}
	if !strings.Contains(head, `<meta name="description" content="Desc"`) {
		t.Fatalf("expected meta, got %q", head)
	}
}

// #121: TitleS renders its signal's current value into the head.
func TestSSRTitleS(t *testing.T) {
	title := core.NewSignal("(2) dure")
	_, head := New().Render(h.Div(h.Metadata(h.TitleS(title)), h.P(h.Text("x"))))
	if !strings.Contains(head, "<title>(2) dure</title>") {
		t.Fatalf("head: %s", head)
	}
}

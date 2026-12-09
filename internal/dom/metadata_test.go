package dom

import (
	"fmt"
	"testing"

	"github.com/yogisalomo/goowee/h"
	"github.com/yogisalomo/goowee/internal/engine"
)

// metadataTree is a <div> holding a Metadata block (title + meta) followed by a
// body paragraph — the shape appLayout produces.
func metadataTree() engine.Node {
	return &engine.ElementNode{Tag: "div", Children: []engine.Node{
		&engine.MetadataNode{Children: []engine.Node{
			&engine.ElementNode{Tag: "title", Children: []engine.Node{&engine.TextNode{Value: "Test"}}},
			&engine.ElementNode{Tag: "meta", Attrs: []engine.Attr{
				{Name: "name", Value: "description"}, {Name: "content", Value: "d"},
			}},
		}},
		&engine.ElementNode{Tag: "p", Children: []engine.Node{&engine.TextNode{Value: "hello"}}},
	}}
}

func headAppends(muts []engine.Mutation) int {
	n := 0
	for _, m := range muts {
		if m.Type == engine.MutPortalAppend && m.Val() == "head" {
			n++
		}
	}
	return n
}

// A fresh (pure-client, no SSR) render creates the head tags and appends them
// to <head>.
func TestMetadataFreshRenderAppendsHead(t *testing.T) {
	muts, _ := New().Render(metadataTree())
	if got := headAppends(muts); got != 2 {
		t.Fatalf("fresh render: expected 2 head appends (title, meta), got %d", got)
	}
}

// Regression: on hydration the server has already rendered <head>, so the
// client must NOT re-create or re-append its tags — doing so duplicates every
// <meta>/<link>/… on the page. The <title> is the exception (#121): it is
// rendered for real so a TitleS binding has a node to update, and the runtime
// removes the server's copy. Body nodes must still hydrate.
func TestMetadataHydrationNoDuplicateHead(t *testing.T) {
	r := New()
	r.SetHydrating(true)
	muts, _ := r.Render(metadataTree())

	if got := headAppends(muts); got != 1 {
		t.Fatalf("hydration must append only the <title> to <head>, got %d appends", got)
	}
	for _, m := range muts {
		if m.Type == engine.MutCreateElement {
			if s, _ := m.Val().(string); s == "meta" {
				t.Fatalf("hydration must not re-create head element %q", s)
			}
		}
	}

	sawHydrate := false
	for _, m := range muts {
		if m.Type == engine.MutHydrate {
			sawHydrate = true
			break
		}
	}
	if !sawHydrate {
		t.Fatal("hydration should still claim body nodes via MutHydrate")
	}
}

// Node-id allocation must be identical whether hydrating or not, so that body
// nodes after a Metadata block hydrate against the right server nodes. The <p>
// and its text sit after the head's title/text and meta, so they must land on
// the same ids in both modes.
func TestMetadataHydrationIDParity(t *testing.T) {
	fresh, _ := New().Render(metadataTree())

	rh := New()
	rh.SetHydrating(true)
	hyd, _ := rh.Render(metadataTree())

	pFresh := createID(fresh, "p")
	pHyd := hydrateID(hyd, "p")
	if pFresh == 0 || pHyd == 0 {
		t.Fatalf("could not locate <p> id (fresh=%d hyd=%d)", pFresh, pHyd)
	}
	if pFresh != pHyd {
		t.Fatalf("<p> id diverged between fresh (%d) and hydration (%d): head walk broke id parity", pFresh, pHyd)
	}
}

func createID(muts []engine.Mutation, tag string) int {
	for _, m := range muts {
		if m.Type == engine.MutCreateElement {
			if s, _ := m.Val().(string); s == tag {
				return m.NodeID
			}
		}
	}
	return 0
}

func hydrateID(muts []engine.Mutation, tag string) int {
	for _, m := range muts {
		if m.Type == engine.MutHydrate {
			if s, _ := m.Val().(string); s == tag {
				return m.NodeID
			}
		}
	}
	return 0
}

// #121: on hydration a <title> is rendered for real (so a TitleS binding has a
// node to update) while other head tags stay the server's; ids stay in parity.
func TestHydratedTitleIsLive(t *testing.T) {
	title := engine.NewSignal("(0) dure")
	app := func() engine.Node {
		return h.Div(
			h.Metadata(h.TitleS(title), h.Meta(h.Name("description"), h.Content("chat"))),
			h.P(h.Text("body")),
		)
	}
	plain := New()
	plainMuts, _ := plain.Render(app())
	r := New()
	r.SetHydrating(true)
	muts, _ := r.Render(app())

	created := map[string]int{}
	textID := 0
	for _, m := range muts {
		if m.Type == engine.MutCreateElement {
			created[fmt.Sprint(m.Val())]++
			if m.Val() == "#text" {
				textID = m.NodeID
			}
		}
	}
	if created["title"] != 1 || created["#text"] != 1 || created["meta"] != 0 {
		t.Fatalf("hydration created %v: want the title and its text only", created)
	}
	appended := false
	for _, m := range muts {
		if m.Type == engine.MutPortalAppend && m.Val() == "head" {
			appended = true
		}
	}
	if !appended {
		t.Fatal("the title wasn't appended to <head>")
	}
	// The body's ids match a plain render's, so it claims the server's nodes.
	bodyID := func(ms []engine.Mutation, typ engine.MutationType) int {
		for _, m := range ms {
			if m.Type == typ && m.Val() == "p" {
				return m.NodeID
			}
		}
		return -1
	}
	if a, b := bodyID(plainMuts, engine.MutCreateElement), bodyID(muts, engine.MutHydrate); a != b || a < 0 {
		t.Fatalf("body <p> id %d when hydrating, %d otherwise", b, a)
	}
	title.Set("(3) dure")
	muts = r.Scheduler.Flush()
	if len(muts) != 1 || muts[0].NodeID != textID || muts[0].Val() != "(3) dure" {
		t.Fatalf("title update: %v (text node %d)", muts, textID)
	}
}

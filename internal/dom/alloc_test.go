//go:build !race

// Allocation-budget tests for the reconciliation hot path. See internal/engine/alloc_test.go
// for why these are !race and run in a dedicated non-race CI step.
package dom

import (
	"testing"

	"github.com/yogisalomo/goowee/internal/engine"
)

// A build+diff cycle of a 100-node tree must not regress into excessive
// allocation. The budget is generous headroom over today's ~720 (which
// includes rebuilding the new tree, matching BenchmarkDiffTree); it catches a
// ~1.4x blowup, e.g. an accidental per-node allocation added to the differ.
func TestAllocBudgetDiffTree(t *testing.T) {
	build := func(cls string) *engine.ElementNode {
		kids := make([]engine.Node, 100)
		for i := range kids {
			kids[i] = &engine.ElementNode{
				Tag:      "span",
				Attrs:    []engine.Attr{{Name: "class", Value: cls}},
				Children: []engine.Node{&engine.TextNode{Value: cls}},
			}
		}
		return &engine.ElementNode{Tag: "div", Children: kids}
	}
	r := New()
	old := build("a")
	r.Render(old)
	r.Scheduler.Flush()

	flip := 0
	avg := testing.AllocsPerRun(100, func() {
		flip++
		cls := "a"
		if flip%2 == 0 {
			cls = "b"
		}
		next := build(cls)
		var muts []engine.Mutation
		r.diffNode(old, next, 0, 0, &muts)
		old = next
	})
	const budget = 1000
	if avg > budget {
		t.Errorf("diffNode build+diff cycle (100-span tree): %.0f allocs/op, budget %d", avg, budget)
	}
}

// The binary encoder reuses its buffers: once warmed up, encoding a
// 5,000-mutation layout tick allocates nothing.
func TestAllocBudgetBatchEncode(t *testing.T) {
	r := New()
	g := layoutGraph(r, 500, 1000)
	g.tick(1)
	muts := r.Scheduler.Flush()
	var e BatchEncoder
	e.Encode(muts)
	if avg := testing.AllocsPerRun(20, func() { e.Encode(muts) }); avg > 0 {
		t.Errorf("BatchEncoder.Encode (layout tick): %.1f allocs/op, want 0", avg)
	}
}

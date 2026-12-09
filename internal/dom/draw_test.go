package dom

import (
	"testing"

	"github.com/yogisalomo/goowee/internal/engine"
)

func TestSplitDraws(t *testing.T) {
	muts := []engine.Mutation{
		{Type: engine.MutSetAttribute, NodeID: 1, Key: "a"},
		{Type: engine.MutDraw, NodeID: 2, Value: []uint32{1}},
		{Type: engine.MutAppendChild, NodeID: 0, ChildID: 1},
		{Type: engine.MutDraw, NodeID: 3, Value: []uint32{2}},
	}
	rest, draws := SplitDraws(muts)
	if len(rest) != 2 || rest[0].Key != "a" || rest[1].Type != engine.MutAppendChild {
		t.Fatalf("rest = %v", rest)
	}
	if len(draws) != 2 || draws[0].NodeID != 2 || draws[1].NodeID != 3 {
		t.Fatalf("draws = %v", draws)
	}

	plain := muts[:1]
	if n := testing.AllocsPerRun(100, func() {
		r, d := SplitDraws(plain)
		if len(r) != 1 || d != nil {
			t.Fatal("wrong split")
		}
	}); n != 0 {
		t.Fatalf("a batch without draws allocates %v times", n)
	}
}

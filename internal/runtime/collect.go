package runtime

import (
	"github.com/yogisalomo/goowee/internal/engine"
)

func CollectIDs(n engine.Node) []int {
	var ids []int
	switch v := n.(type) {
	case *engine.ElementNode:
		if v.ID > 0 {
			ids = append(ids, v.ID)
		}
		for _, child := range v.Children {
			ids = append(ids, CollectIDs(child)...)
		}
	case *engine.TextNode:
		if v.ID > 0 {
			ids = append(ids, v.ID)
		}
	case *engine.RawNode:
		if v.ID > 0 {
			ids = append(ids, v.ID)
		}
	case *engine.FragmentNode:
		for _, child := range v.Children {
			ids = append(ids, CollectIDs(child)...)
		}
	case *engine.PortalNode:
		for _, child := range v.Children {
			ids = append(ids, CollectIDs(child)...)
		}
		if v.Anchor > 0 {
			ids = append(ids, v.Anchor)
		}
	case *engine.ErrorBoundaryNode:
		if v.Prev != nil {
			ids = append(ids, CollectIDs(v.Prev)...)
		}
	case *engine.ComponentNode:
		if v.Prev != nil {
			ids = append(ids, CollectIDs(v.Prev)...)
		}
	case *engine.ScopeNode:
		if v.Prev != nil {
			ids = append(ids, CollectIDs(v.Prev)...)
		}
		if v.Anchor > 0 {
			ids = append(ids, v.Anchor)
		}
	}
	return ids
}

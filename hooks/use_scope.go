package hooks

import (
	"github.com/yogisalomo/goowee/core"
	"github.com/yogisalomo/goowee/internal/engine"
)

func UseScope(fn func() core.Node, deps ...core.SignalAccessor) core.Node {
	return &engine.ScopeNode{Render: fn, Deps: deps}
}

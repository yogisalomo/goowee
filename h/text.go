package h

import (
	"fmt"

	"github.com/yogisalomo/goowee/core"
	"github.com/yogisalomo/goowee/internal/engine"
)

func Text(s string) core.Node { return &engine.TextNode{Value: s} }

func TextS(sig core.SignalAccessor) core.Node {
	return &engine.TextNode{Value: sig}
}

// Textf formats text like fmt.Sprintf. Any argument implementing
// core.SignalAccessor is treated as reactive: its current value is
// substituted, and the text recomputes whenever that signal changes.
// With no signal arguments it is a plain static text node.
//
// Because signals stand in for the values their verbs format (a
// *Signal[int] for %d, etc.), args are resolved before formatting; the
// raw variadic is never forwarded to fmt, which also keeps `go vet`'s
// printf check from misreading signal arguments as type mismatches.
func Textf(format string, args ...any) core.Node {
	// An app that formats with fmt links it anyway: let bound composite
	// values (a slice, a struct) format with it too (core.FormatValue).
	core.UseFmt(fmt.Sprintf)
	var deps []core.SignalAccessor
	for _, a := range args {
		if s, ok := a.(core.SignalAccessor); ok {
			deps = append(deps, s)
		}
	}
	if len(deps) == 0 {
		return &engine.TextNode{Value: fmt.Sprintf(format, resolveArgs(args)...)}
	}
	compute := func() string {
		return fmt.Sprintf(format, resolveArgs(args)...)
	}
	return &engine.TextNode{Value: core.Computed(deps, compute)}
}

func resolveArgs(args []any) []any {
	out := make([]any, len(args))
	for i, a := range args {
		if s, ok := a.(core.SignalAccessor); ok {
			out[i] = s.Value()
		} else {
			out[i] = a
		}
	}
	return out
}

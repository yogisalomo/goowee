package dom

import (
	"runtime"
	"strings"
	"testing"

	"github.com/yogisalomo/goowee/h"
	"github.com/yogisalomo/goowee/hooks"
	"github.com/yogisalomo/goowee/internal/engine"
)

// withDevChecks turns dev checks on and captures dependency warnings.
func withDevChecks(t *testing.T) *[]engine.LogEntry {
	t.Helper()
	var warns []engine.LogEntry
	engine.SetDevChecks(true)
	engine.SetLogSink(func(e engine.LogEntry) {
		if e.Kind == engine.LogWarn && strings.Contains(e.Message, "declared dependency") {
			warns = append(warns, e)
		}
	})
	t.Cleanup(func() {
		engine.SetDevChecks(false)
		engine.SetLogSink(nil)
	})
	return &warns
}

type row struct{ ID int }

// #74: the classic miss — a For row reads a signal the For doesn't depend on.
func TestDevCheckFlagsUndeclaredReadInFor(t *testing.T) {
	warns := withDevChecks(t)
	items := engine.NewSignal([]row{{1}, {2}})
	selected := engine.NewSignal(1)
	mount(t, h.Ul(h.For(items, func(r row) int { return r.ID }, func(r row) engine.Node {
		cls := ""
		if selected.Get() == r.ID { // undeclared: For only depends on items
			cls = "on"
		}
		return h.Li(h.Class(cls))
	})))
	if len(*warns) != 1 {
		t.Fatalf("want one warning (once per read site), got %d: %+v", len(*warns), *warns)
	}
	// TinyGo has no runtime.Callers, so it has no read site to name.
	if read, _ := (*warns)[0].Fields["read"].(string); runtime.Compiler != "tinygo" && !strings.Contains(read, "devcheck_test.go:") {
		t.Fatalf("warning should point at the read site, got %q", read)
	}
}

// Peek is an intentional snapshot; declared deps and Computed internals are
// not reported.
func TestDevCheckNoFalsePositives(t *testing.T) {
	warns := withDevChecks(t)
	a, b := engine.NewSignal(1), engine.NewSignal(2)
	sum := engine.Computed([]engine.SignalAccessor{a, b}, func() int { return a.Get() + b.Get() })
	show := engine.NewSignal(true)
	r, d := mount(t, h.Div(
		hooks.UseScope(func() engine.Node {
			return h.P(h.Text(string(rune('0' + sum.Get() + a.Peek())))) // sum declared; a peeked
		}, sum),
		h.Show(show, func() engine.Node { return h.Span(h.Textf("%d", b)) }),
	))
	a.Set(5)
	flush(r, d)
	if len(*warns) != 0 {
		t.Fatalf("unexpected warnings: %+v", *warns)
	}
}

// A Computed that reads an undeclared signal is flagged too.
func TestDevCheckFlagsComputed(t *testing.T) {
	warns := withDevChecks(t)
	a, b := engine.NewSignal(1), engine.NewSignal(2)
	c := engine.Computed([]engine.SignalAccessor{a}, func() int { return a.Get() + b.Get() })
	c.Get()
	if len(*warns) != 1 || (*warns)[0].Fields["in"] != "Computed" {
		t.Fatalf("want one Computed warning, got %+v", *warns)
	}
}

// With dev checks off nothing is tracked or reported.
func TestDevCheckOffByDefault(t *testing.T) {
	var warns int
	engine.SetLogSink(func(e engine.LogEntry) {
		if strings.Contains(e.Message, "declared dependency") {
			warns++
		}
	})
	defer engine.SetLogSink(nil)
	a, b := engine.NewSignal(1), engine.NewSignal(2)
	engine.Computed([]engine.SignalAccessor{a}, func() int { return a.Get() + b.Get() }).Get()
	if warns != 0 {
		t.Fatal("dev checks must be off unless enabled")
	}
}

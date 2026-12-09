package dom

import (
	"testing"

	"github.com/yogisalomo/goowee/internal/engine"
)

func TestErrorBoundaryLogsStructuredRecover(t *testing.T) {
	var entry engine.LogEntry
	engine.SetLogSink(func(e engine.LogEntry) { entry = e })
	defer engine.SetLogSink(nil)

	b := &engine.ErrorBoundaryNode{
		Fallback: func(err any) engine.Node {
			return &engine.TextNode{Value: "fallback"}
		},
		Child: engine.Component("Boom", func() engine.Node { panic("boom") }),
	}
	if _, id := New().Render(b); id == 0 {
		t.Fatal("expected fallback root id")
	}
	if entry.Kind != engine.LogRecoverErrorBoundary {
		t.Fatalf("kind = %q, want %q", entry.Kind, engine.LogRecoverErrorBoundary)
	}
	if entry.Fields["phase"] != "render" {
		t.Fatalf("phase = %v", entry.Fields["phase"])
	}
}

func TestEventHandlerLogsStructuredRecover(t *testing.T) {
	var entry engine.LogEntry
	engine.SetLogSink(func(e engine.LogEntry) { entry = e })
	defer engine.SetLogSink(nil)

	r := New()
	n := &engine.ElementNode{
		Tag: "button",
		Handlers: []engine.Handler{{
			Event: "click",
			Fn:    func(engine.EventData) { panic("handler boom") },
		}},
	}
	r.Render(n)
	if _, handled := r.Registry.Dispatch(1, "click", `{}`); !handled {
		t.Fatal("expected handler to run despite panic")
	}
	if entry.Kind != engine.LogRecoverEventHandler {
		t.Fatalf("kind = %q, want %q", entry.Kind, engine.LogRecoverEventHandler)
	}
	if entry.Fields["event"] != "click" {
		t.Fatalf("event = %v", entry.Fields["event"])
	}
}

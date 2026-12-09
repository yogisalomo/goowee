package core

import "github.com/yogisalomo/goowee/internal/engine"

// LogKind says what a log entry is about. goowee logs a recovered panic under
// one of the "recover." kinds, a signal update loop as LogSignalCycle and
// a likely mistake as LogWarn.
type LogKind = engine.LogKind

const (
	LogRecoverEventHandler  = engine.LogRecoverEventHandler
	LogRecoverErrorBoundary = engine.LogRecoverErrorBoundary
	LogRecoverReRender      = engine.LogRecoverReRender
	LogRecoverRender        = engine.LogRecoverRender
	LogRecoverRead          = engine.LogRecoverRead
	LogRecoverScheduled     = engine.LogRecoverScheduled
	LogRecoverEffect        = engine.LogRecoverEffect
	LogRecoverFrame         = engine.LogRecoverFrame
	LogSignalCycle          = engine.LogSignalCycle
	LogWarn                 = engine.LogWarn
)

// LogEntry is one structured log entry: its Kind, a Message, and Fields with
// the details. devtools.Logs returns the recent ones.
type LogEntry = engine.LogEntry

// Log writes a structured entry to the browser console (or stderr outside the
// browser) and to the dev tools' log.
func Log(kind LogKind, message string, fields map[string]any) { engine.Log(kind, message, fields) }

// FormatValue formats v as fmt's %v does, without linking fmt, for what bound
// text and attributes carry: strings, bools, integers and floats (named types
// too), a fmt.Stringer or error, and nil. Anything else (a slice, a map,
// a struct) goes through fmt when it is linked: host builds always have it,
// and in the browser h.Textf or UseFmt installs it. Without it, such a value
// is written as its type name and a warning is logged once per type.
func FormatValue(v any) string { return engine.FormatValue(v) }

// UseFmt makes FormatValue format composite values (slices, maps, structs)
// with fmt.Sprintf, as %v does. Host builds always do; in the browser, call it
// from main (core.UseFmt(fmt.Sprintf)) if bound text or attributes carry such
// values, or format them into a string yourself. h.Textf calls it. Passing
// fmt.Sprintf links fmt into the app, about 110 KB brotli of WASM, which is
// why it isn't the default.
func UseFmt(sprintf func(format string, a ...any) string) { engine.UseFmt(sprintf) }

// UseJSON gives goowee a JSON marshaler (json.Marshal) for values it can't
// write itself: a struct or a typed slice as a property value or a Ref.Call
// argument, a log field. Strings, numbers, bools, []any and map[string]any
// need none. Host builds always have encoding/json; in the browser, without
// it, such a value is dropped with a warning. Passing json.Marshal links
// encoding/json into the app, about 220 KB brotli of WASM.
func UseJSON(marshal func(any) ([]byte, error)) { engine.UseJSON(marshal) }

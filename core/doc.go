// Package core is goowee's reactive API: signals, components, context,
// events and refs.
//
// Build pages with the h package and state with hooks; this package holds what
// both of them pass around:
//
//   - Signals: NewSignal, Computed, Derive, Derive2 and Deps; Batch, Schedule,
//     NextFrame, AfterFrame and Coalesce to control when updates run; List for
//     a keyed list that records its changes.
//   - Composition: Node (what every element, text and component is), Item (an
//     attribute, property, binding or handler), Component, ComponentWithProps,
//     SetKey, and Context for values a subtree provides to everything below it.
//   - Events: EventData, File, Touch, TimeRange, EventFilter and Modifier.
//   - Refs: Ref, a handle to a rendered element.
//   - Logging and formatting: Log, LogKind, LogEntry, FormatValue, UseFmt and
//     UseJSON.
//
// Several types here are aliases of goowee's internal engine, so `go doc`
// lists their methods under the alias's comment rather than one by one.
// Nodes are opaque: build them with h and pass them around as Node.
package core

# API stability & the public/internal boundary

goowee is **v0 (experimental)**. This document defines what is part of the public
API, what is off-limits, and what "v0" promises about breaking changes.

## Stability policy (v0)

- **v0 means breaking changes are allowed** between minor releases (`v0.x`), but
  they will be called out in the [CHANGELOG](../CHANGELOG.md) and, where a rename
  is involved, the old name will be kept for one minor release with a
  `// Deprecated:` comment pointing at the replacement.
- Anything **not** listed as public below may change or disappear at any time
  without notice, even in a patch release.
- When goowee reaches **v1**, the public surface below is frozen under semver:
  no breaking change without a major-version bump.

## Public packages

These are the supported API. Import them freely.

| Package | What you use it for |
|---------|--------------------|
| `h`       | The typed DSL: elements, attributes, events, control flow (`Show`/`For`/`Switch`), `Svg`, `Ref`/`Portal`, `ErrorBoundary`. |
| `hooks`   | `UseState`, `UseEffect`, `Watch`, `OnMount`, `UseResource`, `UseScope`, `UsePersist`. |
| `router`  | `Route`, params (`ParamSignal`), navigation, guards, sub-routes, base path. |
| `net`     | `Fetch` (incl. `Form` uploads), `Dial` (WebSocket) and `Subscribe` (server-sent events) on the browser's own APIs; `Transport`/`SetTransport` to swap the network. |
| `storage` | `Local` and `Session`: the browser's storage, in memory outside the browser. |
| `canvas`  | `View` and its options, `Ctx` (recording), `Decode`/`Command` (tests). The buffer format is internal to goowee and versioned with the runtime. |
| `ssr`     | Server-side rendering: `ssr.Handler`, `ssr.RoutedPage`, `ssr.New().Render(node)`. |
| `web`     | Browser assets that match the build: `web.RuntimeJS()`, `web.Version`, `web.Handler()`, `web.WasmExecJS()`; the `goowee assets` command. |
| `bridge`  | The client entry point: `bridge.Run(node)`. |
| `devtools`| Optional dev-mode inspector: `devtools.Enable()`, `devtools.Snapshot()`, `devtools.Changes()`. |
| `gooweetest` | Headless component tests: `gooweetest.Render(t, node)` → a `Screen` to find, click, type, flush; `NewFakeNet` fakes `net`. |
| `core`    | Signals (`Signal`, `NewSignal`, `Computed`, `Derive`, `Batch`, `Schedule`, …), `Node`, `Item`, `Component`, `ComponentWithProps`, `SetKey`, `Context`, `List`, `EventData`, `File`, `EventFilter`, `Ref`, `Log`, `FormatValue`, `UseFmt`, `UseJSON`. |

### Nodes are opaque

`core.Node` and `core.Item` are interfaces that only goowee implements. Build
nodes with `h` (and `core.Component`, `core.ComponentWithProps`), keep them as
`core.Node`, and pass them on: `h`'s constructors, `router`'s links and routes,
and `hooks.UseScope` all return `core.Node`. The structs behind them, with the
fields the renderers read, are in `internal/engine`.

## Internal — do not import

Everything under `internal/` is closed to other modules: the Go toolchain
**prevents** importing it. That includes `internal/engine` (the reactive core,
the scheduler and its mutations, component frames, the node structs) and
`internal/dom` (the DOM renderer, diff/reconciliation, hydration, and event
registry). There is no supported way to drive the renderer
directly; go through `bridge.Run` on the client, `ssr` on the server, and
`gooweetest` in tests.

`runtime/goowee.js` is the JS bridge that applies mutations and forwards events.
It is an implementation detail of the client and not a stable interface.

## The one entry point you need

```go
//go:build js && wasm
package main

import (
    "github.com/yogisalomo/goowee/bridge"
    "github.com/yogisalomo/goowee/router"
    "yourmodule/app"
)

func main() {
    r := router.New(router.CurrentPath())
    r.BindHistory()
    bridge.Run(app.App(r)) // mounts, hydrates if server-rendered, runs the loop
}
```

`bridge.Run` replaces the old `dom.New()` / `renderer.Render` / `bridge.Init`
sequence, which required reaching into renderer internals (`renderer.Scheduler`,
`renderer.Registry`) that are now hidden.

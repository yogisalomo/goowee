# Building apps with goowee — a guide for coding agents

This file tells a coding agent how to build a UI with **goowee** (a Go→WebAssembly
reactive framework) correctly on the first try. If you are working in a project
that depends on `github.com/yogisalomo/goowee`, read this before writing UI code.
See [`docs/canonical/adr.md`](docs/canonical/adr.md) for the *why* behind these rules.

> Copy this file into your project (as `AGENTS.md` or `CLAUDE.md`), or add a line
> to your existing agent instructions: *"This project uses goowee — follow its
> AGENTS.md."* The **Golden rules** below are the ones that prevent wasted iterations.

---

## Mental model (internalize this first)

goowee is **not React**. The single most important fact:

> **A component's function body runs ONCE, when it mounts.** It is setup, not render.
> It does not re-run when state changes.

State lives in **signals**. When a signal changes, goowee updates *only* the exact
DOM text/attribute/list bound to it — there is no re-render pass and no virtual DOM.
So you never "re-render a component"; you bind parts of the DOM to signals and let
those parts update.

```go
func Counter() core.Node {
    return core.Component("Counter", func() core.Node {
        count, setCount := hooks.UseState(0) // signal + setter

        // This runs ONCE. `Textf` binds the signal, so only the text updates.
        return Div(
            P(Textf("Count: %d", count)),
            Button(OnClick(func() { setCount(count.Get() + 1) }), Text("increment")),
        )
    })
}
```

If you find yourself expecting the function body to run again on a click — stop.
Bind a signal instead.

---

## Golden rules (each prevents a common mistake)

1. **Static vs reactive display.** `Text("x")`, `Class("x")`, `Value("x")` are
   **static** — they never update. To make display track a signal, use the
   reactive forms: `TextS(sig)`, `Textf("...", sig)` (any signal arg is reactive),
   and the `-S`-suffixed attribute/prop helpers (`ClassS`, `ValueS`, `DisabledS`, …).
2. **Read/write signals** with `sig.Get()` / `setter(v)` (from `UseState`) or
   `sig.Set(v)`. In markup, pass the **signal itself** to reactive helpers
   (`Textf("%d", count)`), not `count.Get()` (which captures a one-time value).
3. **Effects declare their deps explicitly** — there is no auto-tracking (dev
   mode, `?goowee-dev`, warns about signals read in a region/Computed but not
   declared; use `sig.Peek()` for an intentional snapshot):
   - `hooks.UseEffect([]core.SignalAccessor{a, b}, func() func() { ...; return cleanup })`
   - `hooks.Watch([]core.SignalAccessor{a}, func() { ... })` (no cleanup)
   - `hooks.OnMount(func() func() { ...; return cleanup })` (runs once, **after**
     mount — the DOM exists, refs are set; **client only** — never during SSR; use
     it for timers, subscriptions, fetches, measuring, and JS-library setup via
     `bridge.Element(ref)`). No `core.Schedule` needed to wait for the element.
4. **Off the render loop → `core.Schedule`.** Any code running outside the render
   loop (a `time.Ticker`, `go func`, a fetch/network callback, a channel receive)
   **must not call a setter or `sig.Set` directly** — that races the renderer.
   Wrap the update: `core.Schedule(func() { setCount(n) })`. Inside `Schedule` you
   read/write signals normally. (`goowee/net` socket callbacks already run on the
   render loop: no `Schedule` there.)
5. **Lists → `For` with a stable key.** `For(sig, func(x T) K { return x.ID }, func(x T) core.Node { ... })`.
   The key must be unique and stable per item so reordering preserves identity.
   For component rows whose item can change, build the row with
   `core.ComponentWithProps` (keeps row state) — a plain `core.Component` row is
   remounted when its item changes.
5b. **A component keeps the plain values it was first called with.** If a parent
   re-render can pass different data, pass signals, use
   `core.ComponentWithProps(name, props, func(p *core.Signal[P]) core.Node)`, or
   key it (`return core.SetKey(Card(id), id)` — it returns the node) to remount.
6. **Conditionals → `Show` / `ShowElse` / `ShowWhen` / `Switch`** (not an `if` in
   the body, which only runs once): `ShowElse(flag, then, else)`; for a condition
   on another signal, `ShowWhen(sig, func(v T) bool {...}, then)` avoids a
   hand-written `Computed`.
7. **Derived values → `core.Derive` / `Derive2`**, not recomputation in the body:
   `total := core.Derive(items, func(xs []Item) int { ... })`,
   `full := core.Derive2(first, last, func(f, l string) string { ... })`.
   Use `core.Computed(core.Deps(a, b, c), fn)` for three or more dependencies;
   keep `Computed` for the many-dependency case.
8. **SSR must be deterministic.** If you server-render, the client must produce the
   same markup. For content that legitimately differs per request (dates, locale,
   auth), either wrap it in `h.Dynamic()` (client value wins on hydration) or render
   a placeholder and fill it in from `OnMount` (client-only).
9. **Imperative DOM → refs; overlays → portals.** `ref := h.Ref()`, attach with
   `h.RefTo(ref)`, then `ref.Focus()`/`Blur()`/`Click()`/`ScrollIntoView()` from a
   handler/effect; `ref.Call("setSelectionRange", at, at)` for methods with
   arguments (applied after the frame's DOM updates; offsets are UTF-16 units:
   `len(utf16.Encode([]rune(s)))`, not `len(s)`). `h.Portal("#modal-root", …)`
   renders outside the current subtree.
10. **Build nodes with `h`.** Nodes are opaque: make them with `h`'s element,
    attribute and event constructors (and `core.Component`), and pass them
    around as `core.Node`.
11. **Head metadata → `Metadata` + `Page`.** Wrap `<title>`, `<meta>`, `<link>`,
    `<script>` etc. in `Metadata(...)` anywhere in the tree; they're collected and
    injected into `<head>` by both SSR and DOM renderers. For the full set of
    SEO/social/structured-data tags, use `Page(PageMeta{...})` which expands a
    single config into title, OG, Twitter Cards, JSON-LD, and LLM elements.
    A single `Page(PageMeta{Title: "…"})` is enough for most pages. The document
    title can follow a signal: `Metadata(TitleS(sig))` (an unread count); the first
    title in the tree wins, so set it once (root layout) and drive it from a signal.

---

**Check the rules statically.** `gooweevet` is a `go vet` analyzer for rules
1, 3 and 4: a `sig.Get()` passed to a static helper in a component body, a
`Computed`/`UseEffect`/`Watch`/`UseScope` reading a signal its deps don't
list, and a signal written from a goroutine without `core.Schedule`. Run it
after changing app code, and fix what it reports:

```sh
go install github.com/yogisalomo/goowee/tools/gooweevet@latest
go vet -vettool=$(which gooweevet) ./...
```

## API cheat sheet

Import the DSL with a dot import; keep `core`, `hooks`, `router` qualified:

```go
import (
    "github.com/yogisalomo/goowee/core"
    . "github.com/yogisalomo/goowee/h"
    "github.com/yogisalomo/goowee/hooks"
    "github.com/yogisalomo/goowee/net" // fetch + WebSocket, when needed
    "github.com/yogisalomo/goowee/router"
)
```

**Context** (`core`) — a tree-scoped value instead of prop drilling or a global:
- `var Theme = core.NewContext("light")`; `Theme.Provide(themeSig, children...)` near the root
  (per request on the server); below it, `Theme.Use(func(t *core.Signal[string]) core.Node { … })`.
  Nearest provider wins; bind `t` to follow changes; SSR-safe per request.

**State & reactivity** (`core`, `hooks`)
- `count, setCount := hooks.UseState(0)` → `*core.Signal[int]`, `func(int)`
- `sig.Get()`, `sig.Set(v)`, `core.NewSignal(v)`, `sig.WithEquals(eq)`, `sig.Named("cart")`
  (a label in dev mode's inspector and change log: `?goowee-dev`, then `goowee.changes()`)
- `core.Derive(sig, func(T) R)`, `core.Derive2(a, b, func(T1, T2) R)` — typed derived signals
- `core.Deps(a, b, c)` — `[]core.SignalAccessor` for `Computed`/effects; `core.Computed(deps, compute) *Signal[T]` for 3+ deps
- `hooks.UseEffect(deps, func() func())`, `hooks.Watch(deps, func())`, `hooks.Watch1(sig, func(T))`, `hooks.OnMount(func() func())`
- `hooks.UseResource(deps, func(ctx) (T, error)) *Resource[T]` — async load (`Data`/`Loading`/`Err` + `Refetch`; ctx cancelled on refetch/unmount)
- `hooks.UseComputed(deps, compute) *Signal[T]` — re-export of `core.Computed`
- `core.Schedule(func())` — run an update on the render loop from off-loop code
- `core.Batch(func())` — group signal writes so dependents run once (handlers,
  `Schedule` callbacks and effects are already batched)

**Elements & content** (`h`, dot-imported)
- Elements: `Div`, `Span`, `P`, `H1`–`H6`, `Button`, `Input`, `Form`, `Label`,
  `Ul`/`Li`, `Nav`, `Main`, `Footer`, `A`, `Img`, … and `El("tag", …)` for anything else.
- Raw HTML: `Raw(html)` — inserts pre-rendered HTML verbatim (sanitize untrusted input!);
  `RawS(sig)` replaces it when the `*core.Signal[string]` changes.
- Nothing: `Empty()` is the node that renders nothing (`return Empty()` from a
  func returning `core.Node`). `Fragment(nodes...)` groups nodes without a wrapper.
  `Group(items...)` is an **Item**, not a Node — it bundles attrs/events/children.
- Text: `Text("static")`, `TextS(sig)`, `Textf("Count: %d", count)` (reactive args).
- Attrs: `Class`, `ID`, `Href`, `Type`, `Name`, `Placeholder`, `Style`, `Attr(name, val)`,
  ARIA (`AriaLabel`, `AriaHidden(true)`, `AriaCurrent("page")`, …). Reactive: add `S`
  (`ClassS(sig)`, `StyleS(sig)`).
- Props: `Value`, `Checked`, `Disabled`, `Required`, … and reactive `ValueS`, `DisabledS`, …
- Control flow: `Show(cond, then)`, `ShowElse(cond, then, else)`,
  `ShowWhen(sig, func(T) bool, then)`, `Switch(sig, map[T]func()core.Node, default)`,
  `For(sig, keyFn, render)`.
  Put `Transition("name")` on a row's root element to animate insert/remove
  (runtime adds `<name>-enter`/`<name>-leave`; reduced motion skips it).
- Async rendering: `ShowResource(res, loadingFn, errFn, dataFn)` — handles loading/error/data states.
- SVG: `Svg(...)` roots a namespaced subtree; shapes `Path`, `Circle`, `Rect`, `G`,
  `Line`, `Polyline`, `Polygon`, `Ellipse`; arbitrary attrs via `Attr("viewBox", …)`.
- Refs/portals: `Ref()`, `RefTo(ref)`, `Portal(target, …)`.
- Error boundary: `ErrorBoundary(func(err any) core.Node { … }, child)` — renders
  the fallback if rendering `child` panics (a mount-time failure), so it doesn't
  blank the page.
- Head metadata: `Metadata(Title("…"), Meta(…), Link(…), JSONLD(…), …)` —
  wraps head elements; collected and injected into `<head>` by both renderers.
  For a single-config expansion: `Page(PageMeta{Title: "…", Description: "…"})`
  generates `<title>`, OG/Twitter tags, JSON-LD, and LLM meta automatically.

**Events** (`h`)
- Simple: `OnClick(func())`, `OnInput(func(string))`, `OnChange(func(string))`,
  `OnSubmit(func(map[string]string))`, `OnFocus`, `OnBlur`, `OnKeyDown`, …
- Full event data / options: `OnClickE(func(core.EventData), PreventDefault(), StopPropagation())`.
- Two-way binding: `BindValue(strSig)`, `BindChecked(boolSig)`, `BindSelect(strSig)`,
  `BindValueLazy(strSig)` (commits on change).

**Networking** (`goowee/net` — imported as `net`; don't use `net/http`, +7 MB)
- `resp, err := net.Fetch(ctx, net.Request{Method: "POST", URL: "/api/x", JSON: v, Header: …})`
  — blocks, so call it from a goroutine (`UseResource`'s fetch runs in one);
  `ctx` aborts it. `err` is a network failure only; `resp.JSON(&out)` decodes
  and returns a `*net.StatusError` for a non-2xx status (`resp.OK()`, `resp.Text()`).
- `sock := net.Dial("/ws", net.SocketOptions{OnOpen, OnMessage: func(m net.Message), OnClose,
  Reconnect: true, ReconnectURL: func() string})` → `sock.Send(text)`, `sock.SendBinary(b)`,
  `sock.Close()`. Callbacks run **on the render loop** (set signals directly).
  Dial in `OnMount` and `return sock.Close`.
- Upload a picked/pasted file without copying it through Go: `net.Request{Method: "POST",
  URL: "/up", Form: new(net.Form).Add("caption", c).AddFile("photo", f)}`.
- Server-sent events: `sub := net.Subscribe("/events", net.SubscribeOptions{Events: []string{"presence"},
  OnEvent: func(e net.Event), OnError: func(reconnecting bool)})` → `sub.Close()`; the browser
  reconnects itself (Last-Event-ID). Callbacks on the render loop.
- Tests: `n := gooweetest.NewFakeNet(t)` before `Render`; `n.Handle("GET /api/x",
  func(r net.Request) (net.Response, error) { return gooweetest.JSONResponse(200, v) })`
  (net/http.ServeMux patterns: `"POST /api/"`, `"/rooms/{id}"`, `"/"` = catch-all,
  `gooweetest.Status(204)`); `ws := s.WaitForSocket(n, "/ws"); ws.Send("…"); s.Flush()`;
  `ws.Received()`, `ws.Close(1006, "")`; `n.SetReconnectDelay(0)` for reconnect tests.

**Browser storage** (`goowee/storage`): `storage.Local` / `storage.Session` →
`Get(key) (string, bool)`, `Set(key, v) error`, `Remove`, `Clear`, `Keys`. Read it in `OnMount`
(empty during SSR); in memory under gooweetest (seed before `Render`). To keep a signal across
reloads: `hooks.UsePersist(sig, "key")` (JSON; loads once mounted, so hydration matches the
server; `hooks.PersistOptions{Store: storage.Session}` for the tab only).

**Canvas** (`goowee/canvas`): `canvas.View(canvas.Size(w, h), canvas.Label("…"),
canvas.Draw(deps, func(c *canvas.Ctx) { c.FillStyle("#00add8"); c.FillRect(x, y, w, h) }))` —
redrawn when a dep changes; CSS-pixel coordinates; one path + one `Fill` per color; bulk
`c.Segments/Circles/Rects/Polyline/FillRects([]float32)` for many marks. Never `syscall/js`
per drawing call. Tests: `el.Canvas()` → `[]canvas.Command` (`cmd.String()`), `el.DrawCount()`.

**Router** (`router`)
- `r := router.New(router.CurrentPath())`; `r.BindHistory()` (browser back/forward).
- `r.Route(map[string]func() core.Node{ "/": home, "/todos/:id": todo, "/404": notFound })`
  — exact wins; `:param` and `/*` supported; most-specific match is deterministic.
- Params: `r.Param("id")` (snapshot), `r.ParamSignal("id")` (reactive — bind this),
  `r.Params()`.
- Query params: `r.QueryParam("tag")` (snapshot), `r.QueryParamSignal("tag")` (reactive),
  `r.SetQueryParam("tag", "value")` (replaceState), `r.SetQueryParamPush("tag", "value")` (pushState).
- Navigation: `r.Navigate(url)`, `r.NavigateReplace(url)` (a query and fragment are split off:
  `r.Navigate("/r/2?t=20")` sets Path "/r/2" and query t=20), `r.Back()`, `r.Forward()`,
  `r.Link(to, text, items...)` (cmd/ctrl/middle-click still opens a new tab).
- Nesting/util: `r.SubRoute(prefix, routes)`, `router.Guard(check, fallback, route)`,
  `router.Lazy(load)`.

---

## Project setup (WASM entry + build)

A goowee app compiles to WebAssembly. Minimal `main.go`:

```go
//go:build js && wasm

package main

import (
    "github.com/yogisalomo/goowee/bridge"
    "github.com/yogisalomo/goowee/router"
    "yourmodule/app" // your App(r) component
)

func main() {
    r := router.New(router.CurrentPath())
    r.BindHistory()
    // bridge.Run mounts the app, hydrates the server-rendered DOM when present
    // (claiming it instead of rebuilding), and drives the frame loop. It never
    // returns, keeping the WASM module alive to service events.
    bridge.Run(app.App(r))
}
```

Build and serve:

```sh
GOOS=js GOARCH=wasm go build -o web/main.wasm ./cmd/app     # your wasm entry
go run github.com/yogisalomo/goowee/cmd/goowee assets ./web  # matching JS loader + bridge
# Serve web/ with an index.html that loads: wasm_exec.js, goowee.js, main.wasm,
# and has a <div id="root"></div>. (See goowee's examples/counter for a template.)
```

`#root` belongs to the app: a placeholder inside it (`<div id="root"><div
class="splash">Loading…</div></div>`) shows while the WASM downloads and is
replaced by the app's first frame. Keep portal targets outside `#root`.

For **SSR + hydration**: on the server, serve pages with
`ssr.Handler(ssr.HandlerOptions{Page: ssr.RoutedPage(App), Document: shell, Fallback: indexHTML})`
(concurrent renders, real 404s via `router.NotFound`, panic → client fallback, gzip);
`Document` wraps the body in `<div id="root">…</div>` and loads the same wasm loader. The client detects the
server DOM (its `<!--goowee-->` marker) and hydrates it, claiming nodes by position. Keep server and client markup identical
(rule 8).

**Deployment:** goowee apps are SPAs — the server must serve `index.html` for
all paths that don't match a static file, or deep links return 404 before the
WASM loads. See [`docs/deployment.md`](docs/deployment.md) for host-specific
configs (Cloudflare Pages, Netlify, Vercel, GitHub Pages, nginx) and
[`docs/docker/`](docs/docker/) for a reference Docker image.

---

## Copy-paste patterns

**Async data — prefer `hooks.UseResource`** (it runs the fetch in a goroutine
and applies the result safely; don't hand-roll goroutine+Schedule for loads):
```go
func Greeting() core.Node {
    return core.Component("Greeting", func() core.Node {
        msg := hooks.UseResource(nil, func(ctx context.Context) (string, error) {
            var g struct{ Text string }
            resp, err := net.Fetch(ctx, net.Request{URL: "/api/greeting"})
            if err == nil {
                err = resp.JSON(&g) // a non-2xx status is an error too
            }
            return g.Text, err
        })
        return ShowResource(msg,
            func() core.Node { return P(Text("Loading…")) },
            func(err error) core.Node { return P(Textf("Error: %s", err)) },
            func(data *core.Signal[string]) core.Node { return P(TextS(data)) },
        )
    })
}
```
`Resource` exposes `Data`/`Loading`/`Err` signals + `Refetch()`; pass deps
(`UseResource([]core.SignalAccessor{id}, …)`) to refetch when they change. Pass
`fetch`'s `ctx` to your request: it is cancelled on refetch and unmount.
Fetching is client-side, so SSR renders the loading state. (For a one-off
side-effect that isn't a data load, use `OnMount` + a goroutine + `core.Schedule`
directly.)

**Live updates over a WebSocket** (callbacks run on the render loop):
```go
hooks.OnMount(func() func() {
    sock := net.Dial("/ws?since=0", net.SocketOptions{
        OnMessage:    func(m net.Message) { setMsgs(append(msgs.Get(), m.Text())) },
        Reconnect:    true, // backoff 1s → 30s
        ReconnectURL: func() string { return fmt.Sprintf("/ws?since=%d", len(msgs.Peek())) },
    })
    return sock.Close
})
```

**Controlled form:**
```go
email, setEmail := hooks.UseState("")
return Form(
    OnSubmit(func(vals map[string]string) { submit(vals["email"]) }),
    Input(Type("email"), Name("email"), BindValue(email)),
    Button(Text("Save")),
)
```

**Keyed list:**
```go
For(todos, func(t Todo) int { return t.ID }, func(t Todo) core.Node {
    return Li(Text(t.Title))
})
```

**Reactive param route:** `P(Textf("Todo %s", r.ParamSignal("id")))` — updates in place
as `/todos/1` → `/todos/2` (bind `ParamSignal`, don't read `Param` once in setup).

---

## Events

- Handlers bubble through ancestors (innermost first); `focus`, `blur`,
  `mouseenter`, `mouseleave`, `invalid`, `load`, `error` reach the target only.
- Decide per event inside the handler: `e.PreventDefault()`, `e.StopPropagation()`
  (e.g. Enter-to-send in a textarea).
- Paste and drop: `OnPasteE(func(e core.EventData))` / `OnDrop(…)` carry `e.Files()`
  (a pasted screenshot, dropped files; read with `f.Bytes()` in a goroutine),
  `e.DataText()` and `e.DataTypes()`. A drop zone needs `OnDragOver` calling
  `e.PreventDefault()` (check `slices.Contains(e.DataTypes(), "Files")`).
  `OnPaste(func(text string))` gets the pasted text.
- Typed data: `e.Key()`, `e.CtrlKey()`, `e.ClientX()`, `e.DeltaY()`,
  `e.PointerType()`, `e.Touches()`, … — see `core.EventData`.

## Testing

Unit-test components with `gooweetest` (no browser):

```go
s := gooweetest.Render(t, Counter())
s.Click(s.FindByText("Increment"))
if got := s.Find("p.count").Text(); got != "Count: 1" { t.Fatalf("got %q", got) }
s.Input(s.Find("input[name=title]"), "milk"); s.Submit(s.Find("form"))
s.WaitForText("Loaded")   // async UseResource results
```

Paste, drop and file inputs: `s.Paste(el, text, gooweetest.File{Name, Type, Data})`,
`s.Drop(el, files...)`, `s.SelectFiles(input, files...)`; `f.Bytes()` returns `Data`.
`el.Calls()` lists `ref.Call`s; `el.Prop("selectionStart")` is the caret.

**Keep `syscall/js` out of component packages** so tests can build them: use
`goowee/net`, `goowee/storage`, the router and refs; put anything else behind a
`_js.go` / `_other.go` seam ([docs/guides/testing.md](docs/guides/testing.md)).

Components that use `goowee/net` stay testable: install `gooweetest.NewFakeNet(t)`
before `Render`, answer requests with `n.Handle(pattern, fn)`, and drive sockets
from the server side with `n.Socket("/ws")` (see Networking above).

## Anti-patterns (do NOT do these)

- ❌ Expecting the component body to re-run on state change. It runs once.
- ❌ `P(Text(count.Get()))` for changing values → renders once, never updates.
  Use `Textf("%d", count)` / `TextS`.
- ❌ Calling a setter from `time.AfterFunc`, a goroutine, or a JS callback directly.
  Wrap in `core.Schedule`.
- ❌ `if cond { return A } else { return B }` in the body to switch UI reactively.
  Use `ShowElse`/`Switch`.
- ❌ A plain Go `for`/`append` to build a list from a signal. Use `For`.
- ❌ Non-deterministic SSR output (`time.Now()`, random) without `h.Dynamic()` or the
  placeholder-plus-`OnMount` pattern.
- ❌ Reaching into the DOM with `syscall/js` from app code. Use a `Ref` (`Focus`, etc.).
- ❌ `fetch`/`WebSocket`/`EventSource` through `syscall/js`, or `net/http` (+7 MB). Use `goowee/net`.
- ❌ `localStorage` through `syscall/js`. Use `goowee/storage` (testable, SSR-safe).
- ❌ `f.Bytes()` just to upload a file. Put it in a `net.Form` (zero-copy).
- ❌ `return Group()` for "nothing" in a func returning `core.Node` (Group is an
  Item). Use `Empty()`.

---

## Worktree pattern

When asked to draft work in an isolated worktree, create it under `.opencode/worktrees/`:

```sh
git worktree add -b <branch-name> .opencode/worktrees/<name> <base-branch>
```

This keeps worktrees inside the repo (and gitignored via `.opencode/`), avoiding
`/tmp` and keeping them discoverable. When done, `git worktree remove .opencode/worktrees/<name>` and delete the branch.

## graphify

This project has a knowledge graph at graphify-out/ with god nodes, community structure, and cross-file relationships.

When the user types `/graphify`, use the installed graphify skill or instructions before doing anything else.

Rules:
- For codebase questions, first run `graphify query "<question>"` when graphify-out/graph.json exists. Use `graphify path "<A>" "<B>"` for relationships and `graphify explain "<concept>"` for focused concepts. These return a scoped subgraph, usually much smaller than GRAPH_REPORT.md or raw grep output.
- Dirty graphify-out/ files are expected after hooks or incremental updates; dirty graph files are not a reason to skip graphify. Only skip graphify if the task is about stale or incorrect graph output, or the user explicitly says not to use it.
- If graphify-out/wiki/index.md exists, use it for broad navigation instead of raw source browsing.
- Read graphify-out/GRAPH_REPORT.md only for broad architecture review or when query/path/explain do not surface enough context.
- After modifying code, run `graphify update .` to keep the graph current (AST-only, no API cost).

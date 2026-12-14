# Road to 1.0 — Production Readiness

*Authored 2026-07-05. Status refreshed 2026-09-26 after the second review
(issues #57–#83; see "Second review" below), on 2026-10-16 when the smaller
deferred items were closed (2.1, 2.3, 2.4, 3.1 brotli, 3.4, 3.5), and on
2026-12-14 after the third review (#126–#162; see "Third review" below). What
is left is in "What's left before 1.0" at the end.*

The core framework has been hardened end-to-end against the architecture review
(`docs/26-07-02-fable-review.md`, §1–§10): sound reactive core (token-based
subscriptions, reentrancy-safe notify), Solid-style run-once components with
reconciliation, keyed lists, dirty-scope render batching, request-safe SSR,
working claim-based hydration, typed events, `Computed`, deterministic routing
with params + history, plus benchmarks, a WASM size budget, CI, and a headless
browser E2E. That work makes goowee a legitimate **experimental (v0)** project.

This document is what stands between "shareable v0" and "others can build
production apps on it." Items are ordered by how much each blocks **production
usability** — do them top to bottom. Effort tags are rough (S/M/L).

---

## P0 — Adoptability (you can't use what you can't get, version, or learn)

**0.1 Distribution & versioning.** ✅ **Done at v0.1.0.** License + module path
(`github.com/yogisalomo/goowee`), semver adopted, the v0 stability/deprecation
policy written (`docs/api-stability.md`), and a `CHANGELOG.md` covering the
first-release surface. `v0.1.0` is the first tagged release, so downstreams (the
personal site, `goowee-markdown`) can now pin a version instead of a commit.
`v0.2.0` (2026-09-26) ships the second review, with an "Upgrading from 0.1"
guide in the CHANGELOG for its breaking changes; `v0.2.1` (2026-09-28) adds
`r.LinkTo`/`r.SetBasePath` and aligns the tutorial site; `v0.2.2` (2026-10-19)
closes the smaller deferred items (SVG re-renders, portal reconciliation, focus
across reorders, a faster encoder, brotli wasm, perf tracking); `v0.2.3`
(2026-11-06) ships the fixes a real app (Dure) needed: `goowee/net` (fetch +
WebSocket, ADR-026), a placeholder-replacing client mount, `RawS`/`Empty`/an
inline `SetKey`; `v0.2.4` (2026-11-06) adds paste/drop files and text and
`ref.Call` (#106); `v0.2.5` (2026-11-07) adds tree-scoped context (ADR-027),
the boot MIME fallback and FakeNet patterns (#109–#111, #114, #115); `v0.2.6`
(2026-11-07) adds zero-copy Form uploads, `net.Subscribe` and `goowee/storage`
(#99, #100); `v0.2.7` (2026-11-10) fixes `Navigate` with a query and makes
the app's title the document's, with `TitleS` (#120, #121); `v0.3.0`
(2026-11-18) adds `goowee/canvas`, `NextFrame` and `UsePersist`; `v0.4.0`
(2026-11-24) adds the `goowee` command line tool, server functions, forms,
server-loaded data, islands, static export and TinyGo support; `v0.5.0`
(2026-12-14) adds worker mode, transitions and browser-like navigation,
hydrates without ids in the markup, and makes `core` the public API only. **S**

**0.2 User-facing documentation.** ✅ **Done** (#39). Getting Started, a
Concepts guide, and an API reference, kept current with each change (the second
review corrected several snippets that had drifted from the code: `Render`'s
two results, `EventData` accessors, handler options, `Watch` timing). **M**

**0.3 Public vs internal API boundary.** ✅ **Done** (#160). `core` is now
only the public API, as type aliases and thin wrappers; the scheduler,
mutations, component frames and node structs live in `internal/engine`, and
nodes are opaque `core.Node` values. The boundary is enforced by the compiler.
The history below is kept for context.

*Before #160:* the public API was
now defined and the v0 stability/deprecation policy written (`docs/api-stability.md`):
public packages are `h`/`hooks`/`router`/`ssr`/`bridge` plus a named subset of
`core`. The **whole `dom` renderer moved to `internal/dom`** so external modules
can't import it, and a single client entry point `bridge.Run(node)` replaced the
old `dom.New()`/`renderer.Render`/`bridge.Init` dance that leaked
`renderer.Scheduler`/`Registry` (dead `NoopBridge`/`Bridge` removed). *Remaining:*
`core` still exports framework internals (scheduler, mutations, render context,
node structs) alongside its public subset — hiding those needs a `core` split
into public/internal halves (an L refactor, related to P4.1); for now the boundary
is documented rather than compiler-enforced. The public `core` subset now also
lists `Batch`, `Peek`, `ComponentWithProps` and `SetKey`. **M**

---

## P1 — Correctness footguns (silent breakage in real apps)

**1.1 Concurrency model.** ✅ **Done.** `core.Schedule(fn)` runs off-loop
updates (timers, network, channels) on the render loop via the scheduler's
mutex-guarded `Post` inbox, drained at flush; the client registers its
scheduler in `bridge.Init`. The rule — *touch signals only on the render loop;
from a goroutine, wrap the update in `core.Schedule`* — is documented (ADR-015)
and demonstrated by the stopwatch ticker. Covered by a `-race` test and the E2E
(the stopwatch advances via a goroutine). *Still a documented rule, not
type-enforced (ADR-015 consequences).*

**1.2 Hydration mismatch recovery.** ✅ **Mostly done** (ADR-016). The escape
hatch shipped: `h.Dynamic()` marks a non-deterministic subtree so hydration
claims the server nodes but re-applies the client's values (client wins), while
deterministic content keeps the boot optimization. Structural mismatches (wrong
tag / missing node) now log a clear `console.error` and best-effort recover
instead of silently corrupting. The hydration contract (deterministic markup)
and the placeholder-plus-`OnMount` pattern for client-only values are
documented. Scope end anchors (ADR-021) are claimed like other nodes, and the
E2E now fails on any hydration-mismatch console error. Hydration now claims
server nodes by position (ADR-033, #141), so the markup carries no ids and
text inside `<textarea>` and `<title>` hydrates too. *Remaining:* fully
**automatic** per-subtree render-and-replace on structural mismatch — deferred
(ADR-016). This is the one open item in the P0–P2 bar; see "What's left
before 1.0".

---

## P2 — Feature completeness for real UIs

**2.1 SVG / namespaced elements.** ✅ **Done.** `h.Svg()` carries the SVG
namespace; descendants inherit it (only the root is marked), the renderer emits
it on `CreateElement`, and the bridge creates namespaced nodes with
`createElementNS`. `h.SvgEl` + shape helpers (`Path`, `Circle`, `Rect`, `G`,
`Line`, `Polyline`, `Polygon`, `Ellipse`). The site logo is now inline SVG
(dogfood). Covered by a renderer unit test + an E2E `namespaceURI` check.
Re-renders keep the namespace: a scope records the namespace where it is
mounted and diffs carry it down, so rows a `For` adds inside an `<svg>` (and any
content a re-render creates under a reused SVG element) are SVG elements — they
used to be created as HTML elements and not render. `<foreignObject>` content
is HTML.

**2.2 Async data & error boundaries.** _Async data:_ ✅ **Done.**
`hooks.UseResource(deps, fetch)` returns a `Resource[T]` with `Data`/`Loading`/
`Err` signals + `Refetch`; the fetcher runs in a goroutine and its result is
applied on the render loop via `core.Schedule` (with a generation guard so a
stale fetch can't overwrite a newer one). Fetches on mount and on dep change;
client-side (server renders the loading state). The `/async` tutorial page
dogfoods it; unit tests (`-race`) + E2E. _Error boundaries:_ ✅ **Done**
(ADR-018). `h.ErrorBoundary(fallback, child)` catches a render-time panic in
the subtree and shows `fallback(err)` (rolling back renderer state so recovery
is clean); update-time panics are **contained** by a `recover` in
`reRenderScope` (the subtree keeps its previous state, logged) so a panicking
update never blanks the page. `/error` tutorial page dogfoods it; unit tests +
E2E. A panic while a re-render diffs through a boundary now shows the fallback,
and everything a failed walk set up is released (ADR-021, #61). `UseResource`
fetches take a cancellable `context.Context` (ADR-025, #75). Server-side
data: ✅ **Done** (ADR-030, #152). `hooks.Load(key, …)` is a keyed resource
that `ssr.Handler` and `ssr.Export` fetch in a first pass, render with in a
second, and embed in the page so the client hydrates without fetching again.

**2.3 Forms, inputs, focus.** ✅ **Mostly done.** `BindSelect` (change-based
`<select>`) and `BindValueLazy` (commit on change) join `BindValue`/
`BindChecked`; form/clipboard/focus events (`OnReset`, `OnInvalid`, `OnPaste`,
`OnCut`, `OnCopy`, `OnFocusIn`, `OnFocusOut`) and a `SelectOnFocus()` handler
option; and **caret preservation** — a `value` write to the focused text field
restores the selection instead of jumping to the end (programmatic updates
still apply). **Focus and selection survive keyed reorders:** the runtime
moves a live node with `moveBefore` where the browser has it (an atomic move
that keeps focus, selection, scroll and animations), and otherwise restores the
focused element and its selection after a batch that moved it — unless the
batch itself focused or blurred through a ref. E2E-checked on both paths.

**2.4 Refs / DOM escape hatch & portals.** ✅ **Done** (ADR-017, ADR-019).
`h.Ref`/`h.RefTo` give imperative command handles — `ref.Focus()`, `Blur()`,
`Click()`, `ScrollIntoView()` via a `MutInvoke` command to the bridge — and a
value channel back: `ref.Get(prop, fn)` rides the batch as a `MutRead`, is
answered after that frame's writes, and runs `fn` on the render loop
(measuring, `getBoundingClientRect`, selection). File inputs expose
`e.Files()` metadata and `File.Bytes()` for the contents (#51). The form
example dogfoods all three, E2E-checked. `h.Portal(target, …)` renders into
another container (client-side, rendered fresh under hydration).
`bridge.Element(ref)` hands the live element to a JavaScript library, and
`OnMount` runs after the DOM exists, so that works in one step (ADR-022, #53,
#60). Portal content is **reconciled** on re-render, not rebuilt: each portal
keeps an end anchor in its target and diffs its children against it like a
scope, so components, inputs and focus inside a modal survive a parent
re-render (ADR-017, amended 2026-10-16).

---

## P3 — Performance & footprint (adoption-deciding, not correctness)

**3.1 Bundle size.** ~4.7 MB raw / ~1.2 MB gzip for the example app today.
`docs/guides/serving.md` now warns that `net/http` alone adds ~7 MB (#54);
`goowee/net` (fetch + WebSocket, ~80 KB raw) replaces it (#103, ADR-026).
*TinyGo:* ✅ supported since TinyGo 0.43 brought `recover` with goroutines;
CI builds and smoke-tests a TinyGo binary (#128): 299 KB brotli for the example
against 989 KB (`docs/guides/serving.md`). *gzip/brotli serving:*
✅ **Done** — documented in `docs/guides/serving.md`; the reference SSR server
serves a pre-built `main.wasm.br` (`make brotli`: 914 KB, 5.2×, 27% smaller than
gzip) to browsers that accept brotli and otherwise gzips the wasm (3.8×), and it
gzips JS/CSS and SSR HTML; GitHub Pages gzips via its CDN. *Since the third
review:* client code no longer links `fmt` or `encoding/json` (#126), and a
`goowee_nodev` build drops the dev tools, so the smallest app is 660 KB
brotli (779 KB in v0.3.0). TinyGo is CI-tested on TinyGo 0.45, with unit tests
(#226), at about 160 KB brotli for the smallest app; `docs/guides/serving.md`
has current sizes. *Remaining:* explore route-level code splitting/lazy
loading. **L**

**3.2 Boot latency.** 🟡 **Measurement landed.** `make boot` records a
median TTI phase split (download+compile / go boot+render / hydrate) in headless
Chromium — see `docs/plans/boot-latency-measurement.md`. Baseline finding:
download+compile of the ~4 MB binary dominates TTI. The 3.7× gzip download cut it
surfaced is now served (see 3.1 / `docs/serving.md`), and `make boot` supports
`THROTTLE=4g|fast3g|slow3g` to measure it on an emulated network. An **FCP mark**
now lands in `bootTimings()` and the `make boot` report — it credits SSR (server
HTML paints before WASM boots, so SSR's FCP sits well below its TTI, while a
client render's FCP ≈ TTI). Allocation-budget gating is wired in CI (see 3.5),
and the WASM size budget already gates CI. Server-rendered pages can boot
lazily (`goowee.boot({when: "idle" | "visible" | "interaction"})`, #130,
#131), and `goowee.boot({worker: true})` runs the Go program in a Web Worker
so GC pauses and long handlers don't block input or painting (ADR-034, #158).
*Remaining:* a CI **TTI** budget stays deferred — headless-runner timing
variance makes an absolute TTI gate flaky. **M**

**3.3 Keyed-diff minimal moves.** ✅ **Done.** The keyed reconciler computes a
longest-increasing-subsequence over retained rows (`lis` / `computeNeedsMove` in
`internal/dom/diff.go`, now O(n log n) with an O(n) no-move fast path) and emits
`InsertBefore` only for rows outside it. `h.For` reuses unchanged rows as-is,
and removals send only subtree roots: appending to a 5,000-row list went from
14 ms to 1.3 ms (#70, #71).

**3.4 Mutation transport.** ✅ **Done (binary, 2026-11-06).** High-frequency
events (scroll/pointermove) are coalesced to one per frame per element (#31,
#68). The large-graph workload: a force-layout tick moving 500 circles and
1,000 lines is 5,000 attribute updates (`BenchmarkLayoutTickFrame`). Measured in
isolation in October, the JSON transport looked cheap once a hand-written
encoder replaced `json.Marshal` (6.1 → 1.9 ms in WASM, byte-identical output),
so a binary format was deferred. Measured end to end in November
(`node test/e2e/transport.mjs`: the graph as real WASM in Chrome, every frame
timed) the JSON frame cost 9–14 ms, most of it Go's GC: the frame allocated
~570 KB, and an allocation during a collection pays for marking. Batches now
cross in a binary format that encodes without allocating (ADR-029): 255 → 67
KiB per tick, the frame 63–67% faster (9.3 → 3.4 ms on an idle M1), the whole
update 10–31% faster, small frames 16–37% faster. JSON remains as a fallback (`goowee.boot({transport:
"json"})`, or automatically with an older `goowee.js`). The next lever is the
reactive pipeline: the tick's signal writes take 9–14 ms in Chrome but ~5 ms
with the GC off, so its 15k allocations (3 per updated attribute) are what to
cut. *Since then:* bound updates no longer allocate (#136), so a layout tick
makes 12 allocations instead of 15,050, and events and frames enter Go
through WebAssembly exports instead of `js.FuncOf` (ADR-031, #133). **M**

**3.5 Profiling & regression budgets.** ✅ **Done.** Benchmarks cover signal
fan-out, coalesce, list re-render, tree diff, and now deep trees
(`BenchmarkDeepTreeRender`). Allocation-budget tests (`testing.AllocsPerRun`,
tagged `!race`) guard the hot paths — O(1) signal notify (zero allocations;
notification itself went from O(N²) to O(N), #69), bounded coalesce, bounded
diff — and CI runs them in a dedicated non-race step. SSR renders run
concurrently (ADR-024, #72). **Release-over-release tracking:**
`make perf-record VERSION=vX.Y.Z` records the benchmark suite plus the example
wasm's raw/gzip/brotli bytes into `docs/perf/`, and `make perf-compare` diffs
the working tree against the latest release with benchstat
(`docs/perf/README.md`). Timings compare on one machine only, so there is no
hosted dashboard — shared CI runners are too noisy for one. **S–M**

---

## P4 — Maintainability & robustness

**4.1 Shared SSR/DOM walker.** ✅ **Done** (#41). `internal/walker` does one
traversal that assigns ids and calls a `Visitor`; the DOM renderer materializes
mutations and the SSR renderer materializes HTML, so id parity holds *by
construction*. `TestSSRDOMIDParity` stays as a belt-and-suspenders guard. **L**

**4.2 Observability / devtools.** ✅ **Done.** Consistent recover boundaries
emit structured `core.Log` entries (`recover.*`, `signal.cycle`, `warn` kinds);
the WASM bridge forwards them to `goowee.log()` → `console`. Dev-mode inspector
(`?goowee-dev` or `localStorage`) exposes `goowee.inspect()` for the
component/scope tree and signal graph. See `docs/devtools.md`. **M–L**

**4.3 Testing depth.** ✅ **Mostly done.** The headless-Chrome E2E now runs in
CI — an `e2e` job (`browser-actions/setup-chrome` + `make e2e`) covering
hydration, interactivity, routing/history, refs, async data, error boundary, the
off-loop stopwatch, and the devtools inspector. (Wiring it in also caught a
long-broken `devtools.mjs` — a duplicate `const` made it un-parseable.)
App authors get the same headless setup through the public `gooweetest`
package (#76), and property tests cover keyed lists between siblings and the
LIS. The differ is fuzzed against a fresh render, with `gooweetest`'s document
as the oracle (#161); the unit tests also run under TinyGo (#226), and every
E2E suite runs both on the main thread and in worker mode. *Remaining:*
cross-browser smoke. Every browser test runs in Chrome; nothing runs in
Firefox or Safari (WebKit). **M**

---

## P5 — DX polish

**5.1 Examples & scaffolding.** ✅ **Done.** `goowee new` scaffolds a
project (with `--ssr`, a server that serves the build precompressed and
cacheable, #166), `goowee dev` rebuilds and reloads, and `goowee build` writes
a hashed, compressed `dist/` (#145). `examples/graph` (10,000 nodes and
edges redrawn every frame on `goowee/canvas`) and `examples/notes` (server
functions and forms) join the tutorial site. A dev overlay (#148) and the
`gooweevet` analyzer (#147) round out the tooling. **M**
**5.2 Templates (gated).** The `.gwx` compiler from the ergonomics plan
(Phase 3) — *only* with LSP + formatter + editor support, per the Vugu lesson
that a template format without tooling is negative value. **L**
**5.3 Router & a11y.** ✅ **Mostly done.** `SubRoute` (nested groups),
`Guard(check, fallback, route)`, `Lazy` (deferred handler init), and
`NavigateReplace`/`Back`/`Forward`; a set of `Aria*` attribute helpers +
`AutoFocus`. `SubRoute` now matches deterministically and merges params (#62); `Link` leaves
modifier/middle clicks to the browser (#67); `Router.NotFound` drives real 404s
under SSR (#77). Navigation now behaves like the browser's (#155): scroll to
top, to a fragment, or back to the saved position; focus moves to the new
page's heading and an `aria-live` region announces its title; `NavLink` and
`BeforeLeave` guards.

---

## Second review (2026-09-26)

A fresh full review found silent-staleness, lifecycle, placement and event bugs
beneath the hardened surface; all were reproduced with tests and fixed:

| Area | Issues | Decision |
|---|---|---|
| Placement & ownership: scope anchors, adoption, lazy `Computed`, boundary cleanup | #58 #59 #61 #83 | ADR-021 |
| Lifecycle: effects after the DOM is applied; `bridge.Element` | #53 #56 #60 | ADR-022 |
| Stale props: `ComponentWithProps`, name + key identity, `For` item changes | #57 | ADR-001 amendment |
| Batching & signal performance | #69 #73 | ADR-020 |
| Events: bubbling, non-bubbling capture, per-event decisions, data | #65–#68 | ADR-023 |
| SSR: lock-free renders, `ssr.Handler`, script-URL blocking | #72 #77 #78 #79 | ADR-024 |
| Resources: cancellable fetch | #75 | ADR-025 |
| Dev-mode undeclared-dependency check | #74 | ADR-002 amendment |
| Smaller fixes (router, differ robustness, list perf, tests harness) | #62–#64 #70 #71 #76 | — |

## Third review (2026-11-14)

The third review focused on binary size and the cost of crossing between
WASM and JavaScript. Its 36 findings were filed as #126–#161 with an index in
#162, and all of them are closed. Highlights: the binary DOM transport
(ADR-029), calls through WebAssembly exports (ADR-031), allocation-free bound
updates, client code without `fmt` or `encoding/json`, TinyGo as a supported
target, the `goowee` command line tool, server functions, forms, server-side
data (ADR-030), islands, static export, position-based hydration (ADR-033),
transitions, a richer `VirtualList`, worker mode (ADR-034), differ fuzzing,
and the `core`/`internal/engine` split.

## What's left before 1.0

Of the 2026-09-26 list, server-side data, the `core` split, the scaffold
and second example, and differ fuzzing are done. In order:

1. **Let v0.5.0 soak.** It carries worker mode, transitions, the router's
   navigation behaviour and the breaking `core` split; they should be used
   in real apps before the API is frozen.
2. **Cross-browser smoke (4.3).** Run a subset of the E2E in Firefox and
   WebKit in CI. Worker mode, `moveBefore`, the binary transport and
   position-based hydration have only been exercised in Chrome.
3. **Decide the bar for automatic hydration recovery (1.2).** It is the only
   open item in the P0–P2 bar. The recommendation is to ship 1.0 with it
   documented as a limitation: `h.Dynamic` and the loud mismatch logging
   cover the practical cases, and repairing structure needs either a JS→Go
   round trip or live DOM access from the renderer (ADR-016).
4. **Write the 1.0 stability policy.** `docs/api-stability.md` describes the
   v0 policy; 1.0 needs what it guarantees, for how long, and how
   deprecations work after it.

Not required for 1.0: route-level code splitting (3.1), a CI TTI budget
(3.2), and templates (5.2).

## Definition of 1.0

1.0 should mean: a developer can `go get` a versioned release, follow the docs
to build a real SSR app with data loading, forms, SVG, and error handling;
signals are safe to update from timers/fetches; hydration survives realistic
content; bundle size and boot are documented and acceptable; and the public API
is stable with a deprecation policy. Everything through **P2** is the bar;
**P3** makes it competitive; **P4–P5** make it pleasant and durable.

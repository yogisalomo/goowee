package runtime

import (
	"sync"
	"sync/atomic"

	"github.com/yogisalomo/goowee/internal/engine"
)

type Env int

const (
	EnvClient Env = iota
	EnvServer
)

type RenderContext struct {
	Env   Env
	stack []*engine.ComponentFrame
}

func NewRenderContext(env Env) *RenderContext {
	return &RenderContext{Env: env}
}

func (c *RenderContext) push() *engine.ComponentFrame {
	parent := c.currentFrame()
	path := "/"
	if parent != nil {
		path = parent.Path + "/" + itoa(len(parent.Children))
	}
	node := &engine.ComponentFrame{Path: path, Parent: parent}
	if parent != nil {
		parent.Children = append(parent.Children, node)
	}
	c.stack = append(c.stack, node)
	return node
}

func (c *RenderContext) pop() {
	if len(c.stack) > 0 {
		c.stack = c.stack[:len(c.stack)-1]
	}
}

func (c *RenderContext) currentFrame() *engine.ComponentFrame {
	if len(c.stack) == 0 {
		return nil
	}
	return c.stack[len(c.stack)-1]
}

var (
	ambientMu sync.Mutex
	ambient   *RenderContext
	// defaultContext backs the ambient frame functions when no explicit
	// context is installed — i.e. the single-threaded client (WASM) and
	// direct test usage.
	defaultContext = NewRenderContext(EnvClient)
)

// serverRenders counts server renders in progress in this process.
var serverRenders atomic.Int32

// ServerRender runs fn as a server render. Hooks see EnvServer (effects,
// Watch and OnMount are skipped) and no component frames are tracked — the
// server never mounts or disposes anything, so there is nothing to own. It
// takes no lock: concurrent SSR requests render in parallel (ADR-024). A
// process that renders on the server doesn't also run the client renderer
// (that only runs in the browser, and in sequential host tests).
func ServerRender(fn func()) {
	serverRenders.Add(1)
	defer serverRenders.Add(-1)
	fn()
}

// untracked reports whether frames are not tracked: a server render with no
// explicit context installed.
func untracked() bool { return ambientCtx() == nil && serverRenders.Load() > 0 }

func ambientCtx() *RenderContext { return ambient }

// UseContext runs fn with ctx as the ambient render context. It serializes
// callers (the context is process-global); tests use it to render under an
// explicit EnvServer/EnvClient. Production SSR uses ServerRender instead.
func UseContext(ctx *RenderContext, fn func()) {
	ambientMu.Lock()
	defer ambientMu.Unlock()
	prev := ambient
	ambient = ctx
	defer func() { ambient = prev }()
	fn()
}

func activeContext() *RenderContext {
	if ambient != nil {
		return ambient
	}
	return defaultContext
}

func PushComponent() *engine.ComponentFrame {
	if untracked() {
		return &engine.ComponentFrame{Path: "/"} // a throwaway: the server tracks nothing
	}
	return activeContext().push()
}

func PopComponent() {
	if untracked() {
		return
	}
	activeContext().pop()
}

// PushOwner pushes an owner frame: a frame that is not a component but owns
// the hooks (Watch, UseEffect, OnMount, …) called while it is current — a
// scope's render function, or an error boundary's subtree. It is linked into
// the current frame's Children, so disposing an enclosing frame tree reaches
// it. Pop it with PopComponent.
func PushOwner() *engine.ComponentFrame { return activeContext().push() }

// NewOwner creates an owner frame under parent without linking it into
// parent.Children (a scope re-render replaces its owner every time; linking
// would grow the parent's list forever). Enter it with PushFrame.
func NewOwner(parent *engine.ComponentFrame) *engine.ComponentFrame {
	path := "/"
	if parent != nil {
		path = parent.Path
	}
	return &engine.ComponentFrame{Path: path, Parent: parent}
}

// PushFrame makes an existing frame current; pop it with PopComponent.
func PushFrame(f *engine.ComponentFrame) {
	c := activeContext()
	c.stack = append(c.stack, f)
}

func SaveFrameStack() int { return len(activeContext().stack) }
func RestoreFrameStack(depth int) {
	c := activeContext()
	if depth >= 0 && depth <= len(c.stack) {
		c.stack = c.stack[:depth]
	}
}

func CurrentComponent() *engine.ComponentFrame {
	return activeContext().currentFrame()
}

func CurrentEnv() Env {
	if untracked() {
		return EnvServer
	}
	return activeContext().Env
}

// effectQueue is the active client renderer's Scheduler.QueueEffect while it
// renders (set with SetEffectQueue around each walk); nil otherwise.
var effectQueue func(func())

// QueueEffect hands an effect's first run to the rendering scheduler, so it
// runs once the component's DOM exists. With no client renderer rendering —
// hooks used bare, in unit tests — it runs fn immediately.
func QueueEffect(fn func()) {
	if effectQueue != nil {
		effectQueue(fn)
		return
	}
	fn()
}

// SetEffectQueue installs q as the effect queue and returns the previous one,
// for the renderer to restore when its walk ends.
func SetEffectQueue(q func(func())) func(func()) {
	prev := effectQueue
	effectQueue = q
	return prev
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

func init() {
	engine.RegisterDisposer = func(fn func()) {
		if f := CurrentComponent(); f != nil {
			f.Disposers = append(f.Disposers, fn)
		}
	}
	engine.CurrentComponentPath = func() string {
		if f := CurrentComponent(); f != nil {
			return f.Path
		}
		return ""
	}
}

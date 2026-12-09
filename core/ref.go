package core

import "github.com/yogisalomo/goowee/internal/engine"

// Ref is a handle to a rendered element's DOM node. Create one with h.Ref,
// attach it with h.RefTo, then call its methods from event handlers or
// effects: focus a field after a validation error, scroll a message into view,
// measure an element.
//
// Methods:
//   - Focus, Blur, Click and ScrollIntoView make the matching DOM call.
//   - Call(method, args...) calls any DOM method, such as setSelectionRange.
//     args must encode to JSON.
//   - Get(prop, fn) reads a property (scrollTop, offsetWidth, value) or calls a
//     method with no arguments (getBoundingClientRect), and hands the result to
//     fn on the render loop, so fn may Set signals. Numbers arrive as float64,
//     objects as map[string]any.
//   - Draw(cmds) sends a goowee/canvas command buffer to a <canvas>; most apps
//     use canvas.View instead.
//
// Commands run on the next frame, after that frame's DOM updates, so a handler
// can change state and act on the result in one go. They do nothing before the
// element has rendered, and Get never calls fn when no client is running.
//
//	ref := h.Ref()
//	h.Input(h.RefTo(ref))
//	h.Button(h.OnClick(ref.Focus), h.Text("Edit"))
type Ref = engine.Ref

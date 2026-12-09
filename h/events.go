package h

import (
	"github.com/yogisalomo/goowee/core"
	"github.com/yogisalomo/goowee/internal/engine"
)

// HandlerOption changes how a handler made by On (or OnClick, OnInput, …)
// treats its event: PreventDefault, StopPropagation, PreventDefaultWhen and
// SelectOnFocus make one.
type HandlerOption struct{ apply func(*engine.HandlerOptions) }

// PreventDefault always cancels the event's default action. To decide per
// event, call e.PreventDefault() inside the handler instead.
func PreventDefault() HandlerOption {
	return HandlerOption{func(o *engine.HandlerOptions) { o.PreventDefault = true }}
}

// StopPropagation always stops the event from reaching ancestors' handlers
// (handlers run innermost first). To decide per event, call
// e.StopPropagation() inside the handler instead.
func StopPropagation() HandlerOption {
	return HandlerOption{func(o *engine.HandlerOptions) { o.StopPropagation = true }}
}

// PreventDefaultWhen cancels the event's default action when it matches f.
// The browser runtime decides it before any Go code runs, from the event
// alone, so it works where a handler's e.PreventDefault() can't take effect
// (an app running in a Web Worker, #158), and it reads as what it is:
//
//	A(Href(url), OnClick(open), PreventDefaultWhen(PlainClick())) // Ctrl/Cmd-click still opens a tab
//	Textarea(OnKeyDownE(send), PreventDefaultWhen(KeyIs("Enter").Without(core.ModShift)))
//	Div(OnDragOver(over), PreventDefaultWhen(CarriesFiles()))     // accept file drops
func PreventDefaultWhen(f core.EventFilter) HandlerOption {
	return HandlerOption{func(o *engine.HandlerOptions) { o.PreventWhen = f }}
}

// PlainClick, KeyIs and CarriesFiles build the conditions for
// PreventDefaultWhen; see core.EventFilter.
func PlainClick() core.EventFilter          { return engine.PlainClick() }
func KeyIs(keys ...string) core.EventFilter { return engine.KeyIs(keys...) }
func CarriesFiles() core.EventFilter        { return engine.CarriesFiles() }

func On(event string, fn func(core.EventData), opts ...HandlerOption) core.Item {
	h := engine.Handler{Event: event, Fn: fn}
	for _, o := range opts {
		if o.apply != nil {
			o.apply(&h.Options)
		}
	}
	return handlerItem{h}
}

func OnClick(fn func(), opts ...HandlerOption) core.Item {
	return On("click", func(core.EventData) { fn() }, opts...)
}

func OnClickE(fn func(core.EventData), opts ...HandlerOption) core.Item {
	return On("click", fn, opts...)
}

func OnDblClick(fn func(), opts ...HandlerOption) core.Item {
	return On("dblclick", func(core.EventData) { fn() }, opts...)
}

func OnDblClickE(fn func(core.EventData), opts ...HandlerOption) core.Item {
	return On("dblclick", fn, opts...)
}

func OnInput(fn func(value string), opts ...HandlerOption) core.Item {
	return On("input", func(e core.EventData) { fn(e.Value()) }, opts...)
}

func OnInputE(fn func(core.EventData), opts ...HandlerOption) core.Item {
	return On("input", fn, opts...)
}

func OnChange(fn func(value string), opts ...HandlerOption) core.Item {
	return On("change", func(e core.EventData) { fn(e.Value()) }, opts...)
}

func OnChangeE(fn func(core.EventData), opts ...HandlerOption) core.Item {
	return On("change", fn, opts...)
}

func OnSubmit(fn func(values map[string]string), opts ...HandlerOption) core.Item {
	return On("submit",
		func(e core.EventData) { fn(e.FormValues()) },
		append(opts, PreventDefault())...)
}

func OnKeyDown(fn func(key string), opts ...HandlerOption) core.Item {
	return On("keydown", func(e core.EventData) { fn(e.Key()) }, opts...)
}

func OnKeyDownE(fn func(core.EventData), opts ...HandlerOption) core.Item {
	return On("keydown", fn, opts...)
}

func OnKeyUp(fn func(key string), opts ...HandlerOption) core.Item {
	return On("keyup", func(e core.EventData) { fn(e.Key()) }, opts...)
}

func OnKeyUpE(fn func(core.EventData), opts ...HandlerOption) core.Item {
	return On("keyup", fn, opts...)
}

func OnFocus(fn func(), opts ...HandlerOption) core.Item {
	return On("focus", func(core.EventData) { fn() }, opts...)
}

func OnBlur(fn func(), opts ...HandlerOption) core.Item {
	return On("blur", func(core.EventData) { fn() }, opts...)
}

func OnScroll(fn func(scrollTop float64), opts ...HandlerOption) core.Item {
	return On("scroll", func(e core.EventData) { fn(e.ScrollTop()) }, opts...)
}

func OnScrollE(fn func(core.EventData), opts ...HandlerOption) core.Item {
	return On("scroll", fn, opts...)
}

func OnReset(fn func(), opts ...HandlerOption) core.Item {
	return On("reset", func(core.EventData) { fn() }, opts...)
}

func OnInvalid(fn func(), opts ...HandlerOption) core.Item {
	return On("invalid", func(core.EventData) { fn() }, opts...)
}

// OnPaste runs fn with the pasted plain text. For pasted files (a
// screenshot) or to decide whether to let the paste through, use OnPasteE.
func OnPaste(fn func(text string), opts ...HandlerOption) core.Item {
	return On("paste", func(e core.EventData) { fn(dataText(e)) }, opts...)
}

// OnPasteE handles a paste with its full data: e.DataText(), e.DataTypes()
// and e.Files() (pasted images). Call e.PreventDefault() to keep the browser
// from inserting the paste itself, e.g. when it is a file:
//
//	OnPasteE(func(e core.EventData) {
//	    if files := e.Files(); len(files) > 0 {
//	        e.PreventDefault()
//	        go upload(files) // File.Bytes blocks: read off the render loop
//	    }
//	})
func OnPasteE(fn func(core.EventData), opts ...HandlerOption) core.Item {
	return On("paste", fn, opts...)
}

// OnCut runs fn with the selected text being cut.
func OnCut(fn func(text string), opts ...HandlerOption) core.Item {
	return On("cut", func(e core.EventData) { fn(dataText(e)) }, opts...)
}

// OnCopy runs fn with the selected text being copied.
func OnCopy(fn func(text string), opts ...HandlerOption) core.Item {
	return On("copy", func(e core.EventData) { fn(dataText(e)) }, opts...)
}

// dataText is the event's clipboard text, or its value for a hand-built event
// that sets only "value" (as tests written before DataText did).
func dataText(e core.EventData) string {
	if t := e.DataText(); t != "" {
		return t
	}
	return e.Value()
}

// OnDragEnter, OnDragOver and OnDragLeave make a drop zone: the browser only
// allows a drop on an element whose dragover default is cancelled. For a file
// drop zone, give OnDragOver PreventDefaultWhen(CarriesFiles()); or call
// e.PreventDefault() after looking at e.DataTypes() ("Files" for files). The
// files themselves arrive with the drop.
func OnDragEnter(fn func(core.EventData), opts ...HandlerOption) core.Item {
	return On("dragenter", fn, opts...)
}

func OnDragOver(fn func(core.EventData), opts ...HandlerOption) core.Item {
	return On("dragover", fn, opts...)
}

func OnDragLeave(fn func(core.EventData), opts ...HandlerOption) core.Item {
	return On("dragleave", fn, opts...)
}

// OnDrop handles a drop: e.Files() (dropped files), e.DataText(),
// e.DataTypes(), and the pointer position. The drop's default (the browser
// opening a dropped file itself) must be cancelled, and the element must
// accept the drop with an OnDragOver whose default is cancelled for files:
//
//	Div(Class("dropzone"),
//	    OnDragOver(func(core.EventData) {}, PreventDefaultWhen(CarriesFiles())),
//	    OnDrop(func(e core.EventData) {
//	        go upload(e.Files())
//	    }, PreventDefault()),
//	)
func OnDrop(fn func(core.EventData), opts ...HandlerOption) core.Item {
	return On("drop", fn, opts...)
}

func OnFocusIn(fn func(), opts ...HandlerOption) core.Item {
	return On("focusin", func(core.EventData) { fn() }, opts...)
}

func OnFocusOut(fn func(), opts ...HandlerOption) core.Item {
	return On("focusout", func(core.EventData) { fn() }, opts...)
}

// SelectOnFocus returns a handler option that selects all text when the
// element receives focus — a common UX pattern for input and textarea fields.
func SelectOnFocus() HandlerOption {
	return HandlerOption{func(o *engine.HandlerOptions) { o.SelectOnFocus = true }}
}

// OnMouseEnter / OnMouseLeave fire when the pointer enters or leaves the
// element itself (they don't bubble — moving between its children doesn't
// fire them).
func OnMouseEnter(fn func(), opts ...HandlerOption) core.Item {
	return On("mouseenter", func(core.EventData) { fn() }, opts...)
}

func OnMouseLeave(fn func(), opts ...HandlerOption) core.Item {
	return On("mouseleave", func(core.EventData) { fn() }, opts...)
}

// OnPointerDown / OnPointerMove / OnPointerUp receive position, buttons,
// pointerId and pointerType (e.ClientX(), e.PointerType(), …). Pointer moves
// are coalesced to one per frame per element.
func OnPointerDown(fn func(core.EventData), opts ...HandlerOption) core.Item {
	return On("pointerdown", fn, opts...)
}

func OnPointerMove(fn func(core.EventData), opts ...HandlerOption) core.Item {
	return On("pointermove", fn, opts...)
}

func OnPointerUp(fn func(core.EventData), opts ...HandlerOption) core.Item {
	return On("pointerup", fn, opts...)
}

// OnWheel receives e.DeltaX()/DeltaY()/DeltaMode() and the pointer position.
func OnWheel(fn func(core.EventData), opts ...HandlerOption) core.Item {
	return On("wheel", fn, opts...)
}

// OnContextMenu fires on a right-click / long-press; call e.PreventDefault()
// to replace the browser's menu with your own.
func OnContextMenu(fn func(core.EventData), opts ...HandlerOption) core.Item {
	return On("contextmenu", fn, opts...)
}

// OnLoad / OnError fire when an <img>, <script>, <iframe>, or media element
// finishes loading or fails to. For the event's data (an image's
// e.NaturalWidth()/e.NaturalHeight() on load, a media element's
// e.MediaError() on error) use On("load", …) or On("error", …).
func OnLoad(fn func(), opts ...HandlerOption) core.Item {
	return On("load", func(core.EventData) { fn() }, opts...)
}

func OnError(fn func(), opts ...HandlerOption) core.Item {
	return On("error", func(core.EventData) { fn() }, opts...)
}

// OnScrollEnd runs fn with the final scroll position once scrolling settles
// (scrollend: after the user lifts their finger, or a smooth scroll arrives).
func OnScrollEnd(fn func(scrollTop float64), opts ...HandlerOption) core.Item {
	return On("scrollend", func(e core.EventData) { fn(e.ScrollTop()) }, opts...)
}

// OnBeforeInput fires before a text field changes: e.InputData() is the text
// about to be inserted and e.InputType() the kind of edit ("insertText",
// "deleteContentBackward", "insertFromPaste", …). Call e.PreventDefault() to
// reject the edit, e.g. a character a field doesn't allow.
func OnBeforeInput(fn func(core.EventData), opts ...HandlerOption) core.Item {
	return On("beforeinput", fn, opts...)
}

// OnToggle runs fn when a <details> element or a popover opens or closes,
// with its new state.
func OnToggle(fn func(open bool), opts ...HandlerOption) core.Item {
	return On("toggle", func(e core.EventData) { fn(e.NewState() == "open") }, opts...)
}

// OnClose runs fn when a <dialog> closes, with its returnValue: the value of
// the button that submitted its method="dialog" form, or what close(v) was
// given.
func OnClose(fn func(returnValue string), opts ...HandlerOption) core.Item {
	return On("close", func(e core.EventData) { fn(e.ReturnValue()) }, opts...)
}

// OnCancel fires when the user dismisses a modal <dialog> (Escape). Call
// e.PreventDefault() to keep it open, e.g. while a form has unsaved changes.
func OnCancel(fn func(core.EventData), opts ...HandlerOption) core.Item {
	return On("cancel", fn, opts...)
}

// OnTransitionEnd and OnAnimationEnd fire when a CSS transition or animation
// on the element (or, as they bubble, on a descendant) finishes:
// e.PropertyName() or e.AnimationName() says which one, e.ElapsedTime() how
// long it ran.
func OnTransitionEnd(fn func(core.EventData), opts ...HandlerOption) core.Item {
	return On("transitionend", fn, opts...)
}

func OnAnimationEnd(fn func(core.EventData), opts ...HandlerOption) core.Item {
	return On("animationend", fn, opts...)
}

// Media events on <video> and <audio>. Each carries the playback state at
// the moment it fired: e.CurrentTime(), e.Duration(), e.Paused(),
// e.Ended(), e.Volume(), e.Muted(), e.Buffered(), … Control playback through
// a Ref (ref.Call("play"), ref.Call("pause")) or BindProp("currentTime", sig).
// Other media events (waiting, playing, progress, ratechange, …) work the
// same way through On.
func OnPlay(fn func(core.EventData), opts ...HandlerOption) core.Item {
	return On("play", fn, opts...)
}

func OnPause(fn func(core.EventData), opts ...HandlerOption) core.Item {
	return On("pause", fn, opts...)
}

func OnEnded(fn func(core.EventData), opts ...HandlerOption) core.Item {
	return On("ended", fn, opts...)
}

// OnTimeUpdate fires as the playback position moves (about four times a
// second while playing) and after a seek.
func OnTimeUpdate(fn func(core.EventData), opts ...HandlerOption) core.Item {
	return On("timeupdate", fn, opts...)
}

func OnSeeked(fn func(core.EventData), opts ...HandlerOption) core.Item {
	return On("seeked", fn, opts...)
}

func OnVolumeChange(fn func(core.EventData), opts ...HandlerOption) core.Item {
	return On("volumechange", fn, opts...)
}

// OnLoadedMetadata fires once the media's duration and dimensions are known.
func OnLoadedMetadata(fn func(core.EventData), opts ...HandlerOption) core.Item {
	return On("loadedmetadata", fn, opts...)
}

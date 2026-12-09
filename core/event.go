package core

import "github.com/yogisalomo/goowee/internal/engine"

// EventData is what an event handler receives: the event type (Type), the id
// of the element whose handler is running (Target), and the event's payload.
//
// Typed accessors read the payload and return zero values for fields the event
// doesn't carry:
//   - keys: Key, Code, CtrlKey, AltKey, ShiftKey, MetaKey, IsComposing, Repeat;
//   - mouse and pointer: ClientX, ClientY, OffsetX, OffsetY, Button, Buttons,
//     PointerID, PointerType, Pressure;
//   - wheel: DeltaX, DeltaY, DeltaZ, DeltaMode; touch: Touches,
//     ChangedTouches;
//   - forms and input: Value, ValueAsNumber, Checked, SelectedValues,
//     FormValues, Files, InputType, InputData;
//   - clipboard and drag: DataText, DataTypes;
//   - media: CurrentTime, Duration, Paused, Ended, Seeking, Volume, Muted,
//     PlaybackRate, ReadyState, Buffered, MediaError;
//   - scrolling, animations and popovers: ScrollTop, ScrollLeft,
//     AnimationName, ElapsedTime, NewState, OldState.
//
// Field, Fields, String, Number and Bool read any other member of the
// payload.
// PreventDefault and StopPropagation cancel the event in the browser; to
// cancel it before any Go code runs, use h.PreventDefaultWhen.
type EventData = engine.EventData

// NewEventData builds the EventData a handler receives, for tests and custom
// dispatchers: typ is the event type, target the element's id and data the
// payload. Read what the handler decided with Decisions.
func NewEventData(typ string, target int, data map[string]any) EventData {
	return engine.NewEventData(typ, target, data)
}

// Touch is one point of contact in a touch event: ID, ClientX and ClientY.
type Touch = engine.Touch

// TimeRange is one buffered span of a media element, in seconds: Start and
// End.
type TimeRange = engine.TimeRange

// File describes one file the user gave the page: picked through an
// <input type="file">, pasted or dropped, as EventData.Files returns it. Its
// fields are Name, Size, Type (the MIME type, "" when unknown) and
// LastModified.
//
// The contents stay in the browser until Bytes reads them. Bytes blocks until
// the read completes, so call it from a goroutine, never inline in an event
// handler, and apply the result on the render loop with Schedule:
//
//	h.OnChangeE(func(e core.EventData) {
//	    for _, f := range e.Files() {
//	        go func() {
//	            data, err := f.Bytes()
//	            core.Schedule(func() { /* Set signals from data and err */ })
//	        }()
//	    }
//	})
//
// A file stays readable until the input's selection changes (for a paste or
// drop, until the next one on the same element) or the element is removed.
// Outside the browser, Bytes returns ErrNoFileReader. Handle is the browser's
// key for the contents, which goowee/net uses to upload a file without copying
// it through Go.
type File = engine.File

// ErrNoFileReader is what File.Bytes returns when no browser is there to read
// from: during SSR, or in tests that don't supply file contents.
var ErrNoFileReader = engine.ErrNoFileReader

// EventFilter is a condition on an event that the browser runtime checks by
// itself, before any Go code runs: h.PreventDefaultWhen uses one to cancel an
// event's default action without a round trip to Go. Build one with
// h.PlainClick, h.KeyIs or h.CarriesFiles, and narrow a key filter with With
// and Without:
//
//	h.Textarea(h.OnKeyDownE(send), h.PreventDefaultWhen(h.KeyIs("Enter").Without(core.ModShift)))
//
// Match reports whether an event matches, exactly as the runtime decides it.
// The zero value matches nothing.
type EventFilter = engine.EventFilter

// Modifier is a modifier key for EventFilter's With and Without.
type Modifier = engine.Modifier

const (
	ModCtrl  = engine.ModCtrl
	ModAlt   = engine.ModAlt
	ModShift = engine.ModShift
	ModMeta  = engine.ModMeta
)

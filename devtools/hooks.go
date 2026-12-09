package devtools

import (
	"github.com/yogisalomo/goowee/internal/engine"
)

func init() {
	engine.RegisterSignalHook = RegisterSignal
	engine.NameSignalHook = NameSignal
}

// wireHooks connects devtools to core after Enable so InspectID resolves.
func wireHooks() {
	engine.SetSignalInspectID(SignalID)
}

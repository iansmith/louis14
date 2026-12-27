package js

import "louis14/pkg/js/bindings"

// progressEvent is blink::ProgressEvent (core/events/progress_event.h @
// feb46ee808abee961e9321277b70b55697d3f8ad), reached through the generated
// binding of bindings.ProgressEvent.
type progressEvent struct {
	domEvent
	lengthComputable bool
	loaded, total    float64
}

var _ bindings.ProgressEvent = (*progressEvent)(nil)

// InterfaceName makes a progressEvent a jsbinding.ScriptWrappable.
func (ev *progressEvent) InterfaceName() string { return "ProgressEvent" }

func (ev *progressEvent) LengthComputableAttr() bool { return ev.lengthComputable }
func (ev *progressEvent) LoadedAttr() float64        { return ev.loaded }
func (ev *progressEvent) TotalAttr() float64         { return ev.total }

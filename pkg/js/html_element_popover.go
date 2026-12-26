package js

import (
	"slices"

	"github.com/dop251/goja"

	"louis14/pkg/html"
)

// This file is the Popover API of HTMLElement: the popover attribute, the
// methods showPopover(), hidePopover() and togglePopover(), and the
// beforetoggle and toggle events. It mirrors core/html/html_element.cc and
// core/dom/popover_data.h @ feb46ee808abee961e9321277b70b55697d3f8ad, with
// the features PopoverHintNewBehavior and PopoverHintNestedShowException on
// (both are stable there).
//
// louis14 has no top layer: an open popover paints as the fixed-position box
// its style makes it. ::backdrop, light dismiss, the popovertarget and
// command invokers, and the focus an opening popover takes are not
// implemented either.

// popoverValueType is a state of the popover attribute, spelled as the
// popover IDL attribute returns it (PopoverValueType, core/dom/popover_data.h
// @ feb46ee8).
type popoverValueType string

const (
	popoverNone   popoverValueType = ""
	popoverAuto   popoverValueType = "auto"
	popoverHint   popoverValueType = "hint"
	popoverManual popoverValueType = "manual"
)

// popoverTypeFromAttribute returns the state element's popover attribute is
// in: manual for a value that is not a keyword. Mirrors
// GetPopoverTypeFromAttributeValue (core/html/html_element.cc:1290-1304 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func popoverTypeFromAttribute(element *html.Node) popoverValueType {
	value, ok := element.GetAttribute("popover")
	if !ok {
		return popoverNone
	}
	switch t := popoverValueType(asciiLower(value)); t {
	case popoverAuto, popoverHint, popoverManual:
		return t
	case "":
		return popoverAuto
	}
	return popoverManual
}

// popoverData is the state of an element that has a popover attribute, less
// whether it is open, which selectors read: html.Node.IsPopoverOpen
// (PopoverData, core/dom/popover_data.h @
// feb46ee808abee961e9321277b70b55697d3f8ad).
type popoverData struct {
	popoverType popoverValueType
	// hidingThisPopover is whether HidePopoverInternal is running for it.
	hidingThisPopover bool
	// pendingToggleEventTask is the task that fires its toggle event, until
	// it runs, and pendingToggleEventStartedClosed whether the popover was
	// closed before the first of the changes the event stands for.
	pendingToggleEventTask          *postedTask
	pendingToggleEventStartedClosed bool
}

// popoverStack lists open popovers, each but the first opened after, and
// closed before, the one it follows (HTMLDocument::PopoverStack).
type popoverStack []*html.Node

func (s popoverStack) contains(popover *html.Node) bool {
	return slices.Contains(s, popover)
}

func (s popoverStack) top() *html.Node {
	if len(s) == 0 {
		return nil
	}
	return s[len(s)-1]
}

func (s *popoverStack) erase(popover *html.Node) {
	*s = slices.DeleteFunc(*s, func(p *html.Node) bool { return p == popover })
}

// documentPopovers is what Document keeps for its popovers
// (core/dom/document.h @ feb46ee808abee961e9321277b70b55697d3f8ad).
type documentPopovers struct {
	autoStack, hintStack popoverStack
	// hintStackParent is the auto popover the hint stack is nested in.
	hintStackParent *html.Node
	// allOpen has the manual popovers as well.
	allOpen popoverStack
	// showing is whether a popover is being shown, and hidingNestingCount
	// how many are being hidden.
	showing            bool
	hidingNestingCount int
}

// popoverDataOf returns element's popover data, nil when it is not a
// popover: HTMLElement::GetPopoverData, and ::IsPopover. The data of an
// element the parser made, or a clone, is made when it is first asked for.
func (ctx *domContext) popoverDataOf(element *html.Node) *popoverData {
	data := ctx.popoverData[element]
	if data == nil && element.IsHTMLElement() {
		if t := popoverTypeFromAttribute(element); t != popoverNone {
			data = &popoverData{popoverType: t}
			ctx.popoverData[element] = data
		}
	}
	return data
}

// popoversOf returns the popovers of document.
func (ctx *domContext) popoversOf(document *html.Document) *documentPopovers {
	popovers := ctx.documentPopovers[document]
	if popovers == nil {
		popovers = &documentPopovers{}
		ctx.documentPopovers[document] = popovers
	}
	return popovers
}

// updatePopoverAttribute follows a change of element's popover attribute: a
// change of its state closes the popover. Mirrors
// HTMLElement::UpdatePopoverAttribute (core/html/html_element.cc:1306-1372 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (ctx *domContext) updatePopoverAttribute(element *html.Node) {
	// Without data the element has not been a popover since it was last asked
	// for it, or was one that nothing opened: popoverDataOf reads the
	// attribute.
	data := ctx.popoverData[element]
	if data == nil || data.popoverType == popoverTypeFromAttribute(element) {
		return
	}
	if element.IsPopoverOpen {
		ctx.hidePopoverInternal(element, true, "")
	}
	// The listeners may have changed the attribute.
	if t := popoverTypeFromAttribute(element); t != popoverNone {
		ctx.popoverDataOf(element).popoverType = t
	} else {
		delete(ctx.popoverData, element)
	}
}

// popoverTriggerAction is what a popover has to be ready for
// (PopoverTriggerAction, core/dom/popover_data.h @ feb46ee8).
type popoverTriggerAction uint8

const (
	popoverToggle popoverTriggerAction = iota
	popoverShow
	popoverHide
)

// isPopoverReady reports whether action can be done to element. When it
// cannot, and the reason is an error, it throws the exception if
// exceptionContext, which starts its message, is not "".
//
// document is nil before a show or hide starts, and then, each time a
// listener may have changed the popover, the document it started in; the
// message says so when afterEvent is set. Mirrors HTMLElement::IsPopoverReady
// (core/html/html_element.cc:1478-1580 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (ctx *domContext) isPopoverReady(element *html.Node, action popoverTriggerAction, exceptionContext string, afterEvent bool, document *html.Document) bool {
	fail := func(name, message string) bool {
		if exceptionContext != "" {
			if afterEvent {
				message += ` This might have been the result of the "beforetoggle" event handler changing the state of this popover.`
			}
			ctx.throwNamedError(name, exceptionContext+message)
		}
		return false
	}
	const documentChanged = "Invalid when the document changes while showing or hiding a popover element."

	if ctx.popoverDataOf(element) == nil {
		return fail("NotSupportedError", "Not supported on elements that are not popovers.")
	}
	current := ctx.documentOf(element)
	if action == popoverHide {
		if !element.IsPopoverOpen {
			return false
		}
		if document != nil && current != document {
			return fail("InvalidStateError", documentChanged)
		}
		return true
	}
	if !isInActiveDocument(element) {
		return fail("InvalidStateError", "Invalid for popovers within documents that are not fully active.")
	}
	if action == popoverShow && element.IsPopoverOpen {
		return false
	}
	if current == nil || !isInDocument(element, current) {
		return fail("InvalidStateError", "Invalid on disconnected popover elements.")
	}
	if document != nil && current != document {
		return fail("InvalidStateError", documentChanged)
	}
	// There is no modal dialog to refuse: louis14 has no showModal().
	if document == nil && action == popoverShow {
		if popovers := ctx.popoversOf(current); popovers.showing || popovers.hidingNestingCount > 0 {
			return fail("InvalidStateError", "Invalid to show a popover during another show operation")
		}
	}
	return true
}

// togglePopover opens element, or closes it when it is open; force, when not
// nil, says which of the two to end up with. It returns whether it is open.
// Mirrors HTMLElement::togglePopover (core/html/html_element.cc:1958-1987 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (ctx *domContext) togglePopover(element *html.Node, force *bool, invoker *html.Node, exceptionContext string) bool {
	wasOpen := element.IsPopoverOpen
	open := !wasOpen
	if force != nil {
		open = *force
	}
	switch {
	case !open && wasOpen:
		ctx.hidePopoverInternal(element, true, exceptionContext)
	case open && !wasOpen:
		ctx.showPopoverInternal(element, invoker, exceptionContext)
	default:
		ctx.isPopoverReady(element, popoverToggle, exceptionContext, false, nil)
	}
	return element.IsPopoverOpen
}

// showPopoverInternal opens element: it fires beforetoggle, which can cancel
// that, closes the auto and hint popovers element is not nested in, unless it
// is a manual one, and queues toggle. invoker, which may be nil, is the
// element that asked for it. Mirrors HTMLElement::ShowPopoverInternal
// (core/html/html_element.cc:2002-2317 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (ctx *domContext) showPopoverInternal(element, invoker *html.Node, exceptionContext string) {
	if !ctx.isPopoverReady(element, popoverShow, exceptionContext, false, nil) {
		return
	}
	document := ctx.documentOf(element)
	popovers := ctx.popoversOf(document)
	// ScopedPopoverShowing: isPopoverReady saw that none was.
	popovers.showing = true
	defer func() { popovers.showing = false }()

	if ctx.dispatchToggleEvent(element, eventTypeBeforeToggle, true, popoverClosed, popoverOpen, invoker) {
		return // canceled
	}
	if !ctx.isPopoverReady(element, popoverShow, exceptionContext, true, document) {
		return
	}

	originalType := ctx.popoverDataOf(element).popoverType
	if originalType != popoverManual {
		// The beforetoggle listeners of a popover that closes may change
		// this one.
		stillValid := func(typeChanged string) bool {
			if data := ctx.popoverDataOf(element); data == nil || data.popoverType != originalType {
				ctx.throwNamedError("InvalidStateError", exceptionContext+typeChanged)
			}
			return ctx.isPopoverReady(element, popoverShow, exceptionContext, true, document)
		}
		appendTo := &popovers.hintStack
		parent := ctx.findTopmostPopoverAncestor(element, invoker, popovers)
		if parent != nil && popovers.hintStack.contains(parent) {
			// An auto popover in a hint one is a hint popover here.
			ctx.hideAllPopoversUntil(parent, popovers, true)
		} else {
			ctx.closeEntirePopoverStack(&popovers.hintStack, true)
			popovers.hintStackParent = nil
			if !stillValid("The value of the popover attribute was changed while hiding hint popovers.") {
				return
			}
			parent = ctx.findTopmostPopoverAncestor(element, invoker, popovers)
			if originalType == popoverAuto {
				ctx.hideAllPopoversUntil(parent, popovers, true)
				if !stillValid("The popover attribute changed while hiding other popovers.") {
					return
				}
				appendTo = &popovers.autoStack
			} else if len(popovers.hintStack) == 0 {
				popovers.hintStackParent = parent
			}
		}
		if !stillValid("The value of the popover attribute was changed while hiding popovers.") {
			return
		}
		*appendTo = append(*appendTo, element)
	}

	element.IsPopoverOpen = true
	popovers.allOpen = append(popovers.allOpen, element)
	ctx.doc.HidePopoversOnRemoval = ctx.hidePopoversOnRemoval

	ctx.queueToggleEvent(element, popoverOpen, invoker)
}

// closeEntirePopoverStack closes the popovers of stack from the top down.
// Mirrors HTMLElement::CloseEntirePopoverStack
// (core/html/html_element.cc:2332-2362 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (ctx *domContext) closeEntirePopoverStack(stack *popoverStack, fireEvents bool) {
	for len(*stack) > 0 {
		ctx.hidePopoverInternal(stack.top(), fireEvents, "")
	}
}

// hideAllPopoversUntil closes the popovers above endpoint in its stack, and,
// for one of the auto stack, all hint popovers; without an endpoint it closes
// every auto and hint popover. Mirrors HTMLElement::HideAllPopoversUntil
// (core/html/html_element.cc:2373-2562 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (ctx *domContext) hideAllPopoversUntil(endpoint *html.Node, popovers *documentPopovers, fireEvents bool) {
	if endpoint == nil {
		ctx.closeEntirePopoverStack(&popovers.hintStack, fireEvents)
		popovers.hintStackParent = nil
		ctx.closeEntirePopoverStack(&popovers.autoStack, fireEvents)
		return
	}
	if !endpoint.IsPopoverOpen {
		return
	}
	hideStackUntil := func(endpoint *html.Node, stack *popoverStack) {
		i := slices.Index(*stack, endpoint)
		if i < 0 {
			ctx.closeEntirePopoverStack(stack, fireEvents)
			return
		}
		if i == len(*stack)-1 {
			return
		}
		for lastToHide := (*stack)[i+1]; lastToHide.IsPopoverOpen && stack.contains(lastToHide); {
			ctx.hidePopoverInternal(stack.top(), fireEvents, "")
		}
	}

	if popovers.hintStack.contains(endpoint) {
		hideStackUntil(endpoint, &popovers.hintStack)
		if popovers.hidingNestingCount == 0 {
			// With no parent of the hint stack in it, all of the auto stack.
			hideStackUntil(popovers.hintStackParent, &popovers.autoStack)
		}
		return
	}
	if !popovers.autoStack.contains(endpoint) {
		return
	}
	if popovers.hidingNestingCount == 0 {
		ctx.closeEntirePopoverStack(&popovers.hintStack, fireEvents)
		popovers.hintStackParent = nil
		if !popovers.autoStack.contains(endpoint) {
			return // a listener closed it
		}
	}
	hideStackUntil(endpoint, &popovers.autoStack)
}

// hidePopoverInternal closes element, after the auto and hint popovers
// nested in it. With fireEvents it fires beforetoggle and queues toggle.
// Mirrors HTMLElement::HidePopoverInternal
// (core/html/html_element.cc:2572-2860 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (ctx *domContext) hidePopoverInternal(element *html.Node, fireEvents bool, exceptionContext string) {
	if !ctx.isPopoverReady(element, popoverHide, exceptionContext, true, nil) {
		return
	}
	document := ctx.documentOf(element)
	popovers := ctx.popoversOf(document)
	stillOpen := func() bool {
		return ctx.isPopoverReady(element, popoverHide, exceptionContext, true, document)
	}
	// ScopedPopoverHiding.
	popovers.hidingNestingCount++
	defer func() { popovers.hidingNestingCount-- }()
	if data := ctx.popoverDataOf(element); data.hidingThisPopover {
		fireEvents = false // a listener of its events is closing it
	} else {
		data.hidingThisPopover = true
		defer func() { data.hidingThisPopover = false }()
	}

	var stack *popoverStack // that has element, nil for a manual popover
	if ctx.popoverDataOf(element).popoverType != popoverManual {
		if popovers.hintStackParent == element {
			ctx.closeEntirePopoverStack(&popovers.hintStack, fireEvents)
			popovers.hintStackParent = nil
		}
		ctx.hideAllPopoversUntil(element, popovers, fireEvents)
		if !stillOpen() {
			return
		}
		stack = &popovers.hintStack
		if popovers.autoStack.top() == element {
			stack = &popovers.autoStack
		}
	}

	if fireEvents {
		ctx.dispatchToggleEvent(element, eventTypeBeforeToggle, false, popoverOpen, popoverClosed, nil)
		if !stillOpen() {
			return
		}
		if stack != nil && len(*stack) > 0 && stack.top() != element {
			ctx.hideAllPopoversUntil(element, popovers, false)
			if !stillOpen() {
				return
			}
		}
		ctx.queueToggleEvent(element, popoverClosed, nil)
	}

	popovers.hintStack.erase(element)
	if len(popovers.hintStack) == 0 {
		popovers.hintStackParent = nil
	}
	popovers.autoStack.erase(element)
	popovers.allOpen.erase(element)
	element.IsPopoverOpen = false
}

// findTopmostPopoverAncestor returns the open auto or hint popover, of those
// that element is a flat tree descendant of or that contain its invoker,
// highest in the stacks, or nil. Mirrors
// HTMLElement::FindTopmostPopoverAncestor (core/html/html_element.cc:3080-3164
// @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (ctx *domContext) findTopmostPopoverAncestor(element, invoker *html.Node, popovers *documentPopovers) *html.Node {
	positions := slices.Concat(popovers.autoStack, popovers.hintStack)
	topmost := -1
	for _, n := range []*html.Node{html.FlatTreeTraversalParentElement(element), invoker} {
		topmost = max(topmost, slices.Index(positions, ctx.nearestOpenPopover(n)))
	}
	if topmost < 0 {
		return nil
	}
	return positions[topmost]
}

// nearestOpenPopover returns the nearest open popover in the flat tree that
// is not a manual one, n itself included, or nil. Mirrors NearestOpenPopover
// (core/html/html_element.cc:2977-2984 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (ctx *domContext) nearestOpenPopover(n *html.Node) *html.Node {
	for ; n != nil; n = html.FlatTreeTraversalParentElement(n) {
		if n.IsPopoverOpen && ctx.popoverDataOf(n).popoverType != popoverManual {
			return n
		}
	}
	return nil
}

// hidePopoversOnRemoval closes, without events, the open popovers in the
// subtree of removed, which is about to leave its document. Mirrors
// HTMLElement::RemovedFrom (core/html/html_element.cc:4068-4085 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (ctx *domContext) hidePopoversOnRemoval(removed *html.Node) {
	popovers := ctx.documentPopovers[ctx.documentOf(removed)]
	if popovers == nil {
		return
	}
	for _, popover := range slices.Clone(popovers.allOpen) {
		if removed.IsShadowIncludingInclusiveAncestorOf(popover) {
			ctx.hidePopoverInternal(popover, false, "")
		}
	}
}

// The types of the events of a popover, and the states they name.
const (
	eventTypeBeforeToggle = "beforetoggle"
	eventTypeToggle       = "toggle"

	popoverOpen   = "open"
	popoverClosed = "closed"
)

// dispatchToggleEvent fires a ToggleEvent (core/events/toggle_event.idl @
// feb46ee808abee961e9321277b70b55697d3f8ad) at element, and returns whether
// it was canceled.
func (ctx *domContext) dispatchToggleEvent(element *html.Node, typ string, cancelable bool, oldState, newState string, source *html.Node) (canceled bool) {
	ctx.dispatchEventWithInit(element, typ, false, func(event *goja.Object) {
		_ = event.Set("cancelable", cancelable)
		_ = event.Set("oldState", oldState)
		_ = event.Set("newState", newState)
		_ = event.Set("source", goja.Null())
		if source != nil {
			_ = event.Set("composed", true)
			_ = event.Set("source", ctx.elementProxy(source))
		}
		if cancelable {
			_ = event.Set("preventDefault", func(goja.FunctionCall) goja.Value {
				canceled = true
				_ = event.Set("defaultPrevented", true)
				return goja.Undefined()
			})
		}
	})
	return canceled
}

// queueToggleEvent posts the task that fires the toggle event for element's
// change to newState. The event of a task still queued is dropped, and this
// one is for both changes (core/html/html_element.cc:2270-2318, :2757-2795 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (ctx *domContext) queueToggleEvent(element *html.Node, newState string, source *html.Node) {
	if ctx.engine == nil {
		return
	}
	data := ctx.popoverDataOf(element)
	if data.pendingToggleEventTask != nil {
		cancelPostedTask(&data.pendingToggleEventTask)
	} else {
		data.pendingToggleEventStartedClosed = newState == popoverOpen
	}
	oldState := popoverOpen
	if data.pendingToggleEventStartedClosed {
		oldState = popoverClosed
	}
	data.pendingToggleEventTask = ctx.engine.postTask(func() {
		data.pendingToggleEventTask = nil
		ctx.dispatchToggleEvent(element, eventTypeToggle, false, oldState, newState, source)
	})
}

// registerPopoverOperations makes the methods of HTMLElement
// (core/html/html_element.idl:71-75 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (ctx *domContext) registerPopoverOperations() {
	operation := func(name string, fn func(element *html.Node, exceptionContext string, arg goja.Value) goja.Value) {
		ctx.popoverOperations[name] = operationOf(ctx.vm, name, 0, func(this goja.Value) *html.Node {
			if node := ctx.unwrapNode(this); node != nil && node.IsHTMLElement() {
				return node
			}
			return nil
		}, func(element *html.Node, call goja.FunctionCall) goja.Value {
			return fn(element, failedToExecute(name, "HTMLElement"), call.Argument(0))
		})
	}
	operation("showPopover", func(element *html.Node, exceptionContext string, options goja.Value) goja.Value {
		source := ctx.popoverSource(toDictionary(ctx.vm, exceptionContext, "ShowPopoverOptions", options))
		ctx.showPopoverInternal(element, source, exceptionContext)
		return goja.Undefined()
	})
	operation("hidePopover", func(element *html.Node, exceptionContext string, _ goja.Value) goja.Value {
		ctx.hidePopoverInternal(element, true, exceptionContext)
		return goja.Undefined()
	})
	// Its argument is a boolean or a TogglePopoverOptions, which only an
	// object, undefined and null are.
	operation("togglePopover", func(element *html.Node, exceptionContext string, arg goja.Value) goja.Value {
		var force *bool
		var source *html.Node
		if _, isObject := arg.(*goja.Object); isObject || isUndefinedOrNull(arg) {
			options := toDictionary(ctx.vm, exceptionContext, "ShowPopoverOptions", arg)
			source = ctx.popoverSource(options)
			if value, ok := options.booleanMember("force"); ok {
				force = &value
			}
		} else {
			value := arg.ToBoolean()
			force = &value
		}
		return ctx.vm.ToValue(ctx.togglePopover(element, force, source, exceptionContext))
	})
}

// popoverSource reads the source member of a ShowPopoverOptions, an
// HTMLElement (core/html/popover_options.idl @
// feb46ee808abee961e9321277b70b55697d3f8ad); nil when it is not set.
func (ctx *domContext) popoverSource(options *dictionary) *html.Node {
	value := options.get("source")
	if isUndefined(value) {
		return nil
	}
	source := ctx.unwrapNode(value)
	if source == nil || !source.IsHTMLElement() {
		options.throwForMember("source", "Failed to convert value to 'HTMLElement'.")
	}
	return source
}

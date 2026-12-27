package js

import (
	"slices"

	"github.com/dop251/goja"

	"louis14/pkg/html"
)

// This file is the Popover API of HTMLElement: the popover attribute, the
// methods showPopover(), hidePopover() and togglePopover(), and the
// beforetoggle and toggle events; html.PopoverData and html.DocumentPopovers
// have their state. It mirrors HTMLElement of Chromium @
// feb46ee808abee961e9321277b70b55697d3f8ad, with the features
// PopoverHintNewBehavior and PopoverHintNestedShowException on (both are
// stable there); each function cites its lines.
//
// Light dismiss, the popovertarget and command invokers, and the focus an
// opening popover takes are not implemented. The events are fired in the
// script context that opens or closes the popover, whose listeners alone hear
// them: a frame's do not when its page does it (child_frame.go).

// popoverTypeFromAttribute returns the state element's popover attribute is
// in: manual for a value that is not a keyword. Mirrors
// GetPopoverTypeFromAttributeValue (core/html/html_element.cc:1290-1304 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func popoverTypeFromAttribute(element *html.Node) html.PopoverValueType {
	value, ok := element.GetAttribute("popover")
	if !ok {
		return html.PopoverNone
	}
	switch t := html.PopoverValueType(asciiLower(value)); t {
	case html.PopoverAuto, html.PopoverHint, html.PopoverManual:
		return t
	case "":
		return html.PopoverAuto
	}
	return html.PopoverManual
}

// popoverDataOf returns element's popover data, nil when it is not a
// popover: HTMLElement::GetPopoverData, and ::IsPopover
// (core/html/html_element.cc:1374-1376 @
// feb46ee808abee961e9321277b70b55697d3f8ad). The data of an element the
// parser made, or a clone, is made when it is first asked for.
func popoverDataOf(element *html.Node) *html.PopoverData {
	if element.PopoverData == nil && element.IsHTMLElement() {
		if t := popoverTypeFromAttribute(element); t != html.PopoverNone {
			element.PopoverData = &html.PopoverData{Type: t}
		}
	}
	return element.PopoverData
}

// updatePopoverAttribute follows a change of element's popover attribute: a
// change of its state closes the popover. Mirrors
// HTMLElement::UpdatePopoverAttribute (core/html/html_element.cc:1306-1372 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (ctx *domContext) updatePopoverAttribute(element *html.Node) {
	// Without data the element has not been a popover since it was last asked
	// for it, or was one that nothing opened: popoverDataOf reads the
	// attribute.
	data := element.PopoverData
	if data == nil || data.Type == popoverTypeFromAttribute(element) {
		return
	}
	if element.IsPopoverOpen {
		ctx.hidePopoverInternal(element, true, "")
	}
	// The listeners may have changed the attribute.
	if t := popoverTypeFromAttribute(element); t != html.PopoverNone {
		popoverDataOf(element).Type = t
	} else {
		element.PopoverData = nil
	}
}

// popoverTriggerAction is what a popover has to be ready for
// (PopoverTriggerAction, core/html/html_element.h:79-84 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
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

	if popoverDataOf(element) == nil {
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
		if popovers := &current.Popovers; popovers.Showing || popovers.HidingNestingCount > 0 {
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
	popovers := &document.Popovers
	// ScopedPopoverShowing: isPopoverReady saw that none was.
	popovers.Showing = true
	defer func() { popovers.Showing = false }()

	if ctx.dispatchToggleEvent(element, eventTypeBeforeToggle, true, popoverClosed, popoverOpen, invoker) {
		return // canceled
	}
	if !ctx.isPopoverReady(element, popoverShow, exceptionContext, true, document) {
		return
	}

	originalType := popoverDataOf(element).Type
	if originalType != html.PopoverManual {
		// The beforetoggle listeners of a popover that closes may change
		// this one.
		stillValid := func(typeChanged string) bool {
			if data := popoverDataOf(element); data == nil || data.Type != originalType {
				ctx.throwNamedError("InvalidStateError", exceptionContext+typeChanged)
			}
			return ctx.isPopoverReady(element, popoverShow, exceptionContext, true, document)
		}
		appendTo := &popovers.HintStack
		parent := findTopmostPopoverAncestor(element, invoker, popovers)
		if parent != nil && popovers.HintStack.Contains(parent) {
			// An auto popover in a hint one is a hint popover here.
			ctx.hideAllPopoversUntil(parent, popovers, true)
		} else {
			ctx.closeEntirePopoverStack(&popovers.HintStack, true)
			popovers.HintStackParent = nil
			if !stillValid("The value of the popover attribute was changed while hiding hint popovers.") {
				return
			}
			parent = findTopmostPopoverAncestor(element, invoker, popovers)
			if originalType == html.PopoverAuto {
				ctx.hideAllPopoversUntil(parent, popovers, true)
				if !stillValid("The popover attribute changed while hiding other popovers.") {
					return
				}
				appendTo = &popovers.AutoStack
			} else if len(popovers.HintStack) == 0 {
				popovers.HintStackParent = parent
			}
		}
		if !stillValid("The value of the popover attribute was changed while hiding popovers.") {
			return
		}
		*appendTo = append(*appendTo, element)
	}

	document.AddToTopLayer(element, nil)
	element.IsPopoverOpen = true
	popovers.AllOpen = append(popovers.AllOpen, element)
	document.HidePopoversOnRemoval = ctx.hidePopoversOnRemoval

	ctx.queueToggleEvent(element, popoverOpen, invoker)
}

// closeEntirePopoverStack closes the popovers of stack from the top down.
// Mirrors HTMLElement::CloseEntirePopoverStack
// (core/html/html_element.cc:2332-2362 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (ctx *domContext) closeEntirePopoverStack(stack *html.PopoverStack, fireEvents bool) {
	for len(*stack) > 0 {
		ctx.hidePopoverInternal(stack.Top(), fireEvents, "")
	}
}

// hideAllPopoversUntil closes the popovers above endpoint in its stack, and,
// for one of the auto stack, all hint popovers; without an endpoint it closes
// every auto and hint popover. Mirrors HTMLElement::HideAllPopoversUntil
// (core/html/html_element.cc:2373-2562 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (ctx *domContext) hideAllPopoversUntil(endpoint *html.Node, popovers *html.DocumentPopovers, fireEvents bool) {
	if endpoint == nil {
		ctx.closeEntirePopoverStack(&popovers.HintStack, fireEvents)
		popovers.HintStackParent = nil
		ctx.closeEntirePopoverStack(&popovers.AutoStack, fireEvents)
		return
	}
	if !endpoint.IsPopoverOpen {
		return
	}
	hideStackUntil := func(endpoint *html.Node, stack *html.PopoverStack) {
		i := slices.Index(*stack, endpoint)
		if i < 0 {
			ctx.closeEntirePopoverStack(stack, fireEvents)
			return
		}
		if i == len(*stack)-1 {
			return
		}
		for lastToHide := (*stack)[i+1]; lastToHide.IsPopoverOpen && stack.Contains(lastToHide); {
			ctx.hidePopoverInternal(stack.Top(), fireEvents, "")
		}
	}

	if popovers.HintStack.Contains(endpoint) {
		hideStackUntil(endpoint, &popovers.HintStack)
		if popovers.HidingNestingCount == 0 {
			// With no parent of the hint stack in it, all of the auto stack.
			hideStackUntil(popovers.HintStackParent, &popovers.AutoStack)
		}
		return
	}
	if !popovers.AutoStack.Contains(endpoint) {
		return
	}
	if popovers.HidingNestingCount == 0 {
		ctx.closeEntirePopoverStack(&popovers.HintStack, fireEvents)
		popovers.HintStackParent = nil
		if !popovers.AutoStack.Contains(endpoint) {
			return // a listener closed it
		}
	}
	hideStackUntil(endpoint, &popovers.AutoStack)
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
	popovers := &document.Popovers
	stillOpen := func() bool {
		return ctx.isPopoverReady(element, popoverHide, exceptionContext, true, document)
	}
	// ScopedPopoverHiding.
	popovers.HidingNestingCount++
	defer func() { popovers.HidingNestingCount-- }()
	if data := popoverDataOf(element); data.HidingThisPopover {
		fireEvents = false // a listener of its events is closing it
	} else {
		data.HidingThisPopover = true
		defer func() { data.HidingThisPopover = false }()
	}

	var stack *html.PopoverStack // that has element, nil for a manual popover
	if popoverDataOf(element).Type != html.PopoverManual {
		if popovers.HintStackParent == element {
			ctx.closeEntirePopoverStack(&popovers.HintStack, fireEvents)
			popovers.HintStackParent = nil
		}
		ctx.hideAllPopoversUntil(element, popovers, fireEvents)
		if !stillOpen() {
			return
		}
		stack = &popovers.HintStack
		if popovers.AutoStack.Top() == element {
			stack = &popovers.AutoStack
		}
	}

	if fireEvents {
		ctx.dispatchToggleEvent(element, eventTypeBeforeToggle, false, popoverOpen, popoverClosed, nil)
		if !stillOpen() {
			return
		}
		if stack != nil && len(*stack) > 0 && stack.Top() != element {
			ctx.hideAllPopoversUntil(element, popovers, false)
			if !stillOpen() {
				return
			}
		}
		ctx.queueToggleEvent(element, popoverClosed, nil)
		document.ScheduleForTopLayerRemoval(element, html.TopLayerReasonPopover)
	} else {
		element.RemoveFromTopLayerImmediately()
	}

	popovers.HintStack.Erase(element)
	if len(popovers.HintStack) == 0 {
		popovers.HintStackParent = nil
	}
	popovers.AutoStack.Erase(element)
	popovers.AllOpen.Erase(element)
	if len(popovers.AllOpen) == 0 {
		document.HidePopoversOnRemoval = nil
	}
	element.IsPopoverOpen = false
}

// findTopmostPopoverAncestor returns the open auto or hint popover, of those
// that element is a flat tree descendant of or that contain its invoker,
// highest in the stacks, or nil. Mirrors
// HTMLElement::FindTopmostPopoverAncestor (core/html/html_element.cc:3080-3164
// @ feb46ee808abee961e9321277b70b55697d3f8ad).
func findTopmostPopoverAncestor(element, invoker *html.Node, popovers *html.DocumentPopovers) *html.Node {
	positions := slices.Concat(popovers.AutoStack, popovers.HintStack)
	topmost := -1
	for _, n := range []*html.Node{html.FlatTreeTraversalParentElement(element), invoker} {
		topmost = max(topmost, slices.Index(positions, nearestOpenPopover(n)))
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
func nearestOpenPopover(n *html.Node) *html.Node {
	for ; n != nil; n = html.FlatTreeTraversalParentElement(n) {
		if n.IsPopoverOpen && popoverDataOf(n).Type != html.PopoverManual {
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
	for _, popover := range slices.Clone(ctx.documentOf(removed).Popovers.AllOpen) {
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

// retarget returns node as a listener in the tree of scope may know of it:
// node, or the host of the outermost shadow tree around it that scope is not
// in too. Mirrors TreeScope::Retarget (core/dom/tree_scope.cc:663-702 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func retarget(scope *html.TreeScope, node *html.Node) *html.Node {
	for {
		host := node.OwnerShadowHost()
		if host == nil || node.TreeScope().IsInclusiveAncestorTreeScopeOf(scope) {
			return node
		}
		node = host
	}
}

// dispatchToggleEvent fires a ToggleEvent (core/events/toggle_event.idl:7-12 @
// feb46ee808abee961e9321277b70b55697d3f8ad) at element, and returns whether
// it was canceled. The source the event shows is for the listener that reads
// it, and for the document's when there is none (ToggleEvent::source,
// core/events/toggle_event.cc:67-69, and Event::Retarget,
// core/dom/events/event.cc:296-307 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (ctx *domContext) dispatchToggleEvent(element *html.Node, typ string, cancelable bool, oldState, newState string, source *html.Node) (canceled bool) {
	event := ctx.newDOMEvent(typ, false, cancelable)
	object := ctx.eventObject(event)
	readOnlyAttribute(object, "oldState", ctx.vm.ToValue(oldState))
	readOnlyAttribute(object, "newState", ctx.vm.ToValue(newState))
	if source == nil {
		readOnlyAttribute(object, "source", goja.Null())
	} else {
		event.composed, event.relatedTarget = true, source
		defineReadOnlyAttribute(ctx.vm, object, goja.FLAG_FALSE, "source", func() goja.Value {
			current := event.currentTarget
			if current == nil || current == ctx.window {
				current = ctx.documentOf(source).Root
			}
			return ctx.elementProxy(retarget(current.TreeScope(), source))
		})
	}
	ctx.dispatchDOMEvent(element, event)
	return event.defaultPrevented
}

// queueToggleEvent posts the task that fires the toggle event for element's
// change to newState. The event of a task still queued is dropped, and this
// one is for both changes (core/html/html_element.cc:2270-2318, :2757-2795 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (ctx *domContext) queueToggleEvent(element *html.Node, newState string, source *html.Node) {
	if ctx.engine == nil {
		return
	}
	data := popoverDataOf(element)
	if data.CancelPendingToggleEvent != nil {
		data.CancelPendingToggleEvent()
	} else {
		data.PendingToggleEventStartedClosed = newState == popoverOpen
	}
	oldState := popoverOpen
	if data.PendingToggleEventStartedClosed {
		oldState = popoverClosed
	}
	task := ctx.engine.postTask(func() {
		data.CancelPendingToggleEvent = nil
		ctx.dispatchToggleEvent(element, eventTypeToggle, false, oldState, newState, source)
	})
	data.CancelPendingToggleEvent = func() { cancelPostedTask(&task) }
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
// HTMLElement (core/html/popover_options.idl:5-7 @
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

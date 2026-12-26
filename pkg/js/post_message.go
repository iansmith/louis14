package js

import (
	"cmp"
	"fmt"
	"slices"

	"louis14/pkg/html"
	"louis14/pkg/weborigin"

	"github.com/dop251/goja"
)

// This file is window.postMessage: DOMWindow::postMessage and DoPostMessage
// (core/frame/dom_window.cc), PostMessageHelper
// (bindings/core/v8/serialization/post_message_helper.cc) and the posting
// half of LocalDOMWindow (core/frame/local_dom_window.cc). Lines are cited @
// feb46ee808abee961e9321277b70b55697d3f8ad, then @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
//
// Not ported: message ports and the user activation a message can carry
// (includeUserActivation).

// postMessageContext is the context of the exceptions postMessage throws.
var postMessageContext = failedToExecute("postMessage", "Window")

// postMessageArguments are postMessage's arguments after the conversion of
// either overload (window.idl:94, :96; :93, :95).
type postMessageArguments struct {
	message      goja.Value
	targetOrigin string
	transfer     []*goja.Object
}

// toPostMessageArguments converts postMessage's arguments: `(message,
// targetOrigin, transfer = [])` when there are three, or the second is
// neither an object nor undefined or null, and `(message, options = {})`
// else.
func toPostMessageArguments(vm *goja.Runtime, arguments []goja.Value) postMessageArguments {
	requireArgumentCount(vm, postMessageContext, arguments, 1)
	converted := postMessageArguments{message: arguments[0], targetOrigin: "/"}
	toTransfer := func(context string, v goja.Value) {
		forEachInSequence(vm, context, v, func(element goja.Value) {
			object, ok := element.(*goja.Object)
			if !ok {
				throwTypeError(vm, context+"Failed to convert value to 'object'.")
			}
			converted.transfer = append(converted.transfer, object)
		})
	}
	if len(arguments) == 1 {
		return converted
	}
	if _, isObject := arguments[1].(*goja.Object); len(arguments) == 2 && (isObject || isUndefinedOrNull(arguments[1])) {
		options := toDictionary(vm, postMessageContext, "WindowPostMessageOptions", arguments[1])
		structured := options.inherited("StructuredSerializeOptions")
		if transfer := structured.get("transfer"); !isUndefined(transfer) {
			toTransfer(structured.memberContext("transfer"), transfer)
		}
		if origin, isSet := options.stringMember("targetOrigin"); isSet {
			converted.targetOrigin = origin
		}
		return converted
	}
	converted.targetOrigin = toUSVString(vm, postMessageContext, arguments[1])
	if len(arguments) > 2 && !isUndefined(arguments[2]) {
		toTransfer(postMessageContext, arguments[2])
	}
	return converted
}

// postMessage is window.postMessage called by a script of ctx on the window
// of target. The message is cloned now and dispatched at the window in a task
// of its own (LocalDOMWindow::SchedulePostMessage, local_dom_window.cc:1295,
// :1294; DispatchPostMessage, :1348, :1347). As in DoPostMessage
// (dom_window.cc:970, :971), an error of the message comes before one of the
// target origin, and a window whose frame is gone gets nothing. Nor does the
// window of a document that runs no script, which has nothing to listen
// with.
func (ctx *domContext) postMessage(target *html.Document, arguments []goja.Value) {
	loop, source := ctx.engine.eventLoop, ctx.doc
	message := toPostMessageArguments(ctx.vm, arguments)
	var receiver *Engine
	if i := slices.IndexFunc(loop.engines, func(e *Engine) bool { return e.doc == target }); i >= 0 {
		receiver = loop.engines[i]
	}
	// A message nobody receives is cloned all the same: what cannot be is
	// the sender's error.
	data := ctx.structuredClone(postMessageContext, message.message, message.transfer, cmp.Or(receiver, ctx.engine))
	if !loop.isAttached(target) || !ctx.isTargetOrigin(message.targetOrigin, target) || receiver == nil {
		return
	}
	task := newDelayedTask(receiver, func() error {
		receiver.ctx.dispatchMessageEvent(data, source)
		return nil
	})
	loop.schedule(&task, loop.now)
}

// isTargetOrigin reports whether targetOrigin, the target origin of a message
// of ctx, is the one of target: "*" is any, "/" the sender's own, and
// anything else a URL whose origin is meant. A string that is not one
// throws. Mirrors PostMessageHelper::GetTargetOrigin
// (post_message_helper.cc:112, :110) and the check of
// LocalDOMWindow::DispatchMessageEventWithOriginCheck, which Blink makes when
// the message arrives: the window may show another document by then, which
// here does not get the message.
func (ctx *domContext) isTargetOrigin(targetOrigin string, target *html.Document) bool {
	loop := ctx.engine.eventLoop
	switch targetOrigin {
	case "*":
		return true
	case "/":
		return loop.isSameOrigin(ctx.doc, target)
	}
	origin := weborigin.Create(targetOrigin)
	// An opaque origin, that of a string that is not a URL included, has no
	// scheme.
	if origin.Protocol() == "" {
		ctx.throwNamedError("SyntaxError", fmt.Sprintf("%sInvalid target origin '%s' in a call to 'postMessage'.", postMessageContext, targetOrigin))
	}
	return origin.IsSameOriginWith(loop.securityOrigin(target))
}

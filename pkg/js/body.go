package js

import (
	"github.com/dop251/goja"
	"golang.org/x/text/encoding/unicode"
)

// body is what a class that includes the IDL mixin Body gives it: Blink's
// Body (core/fetch/body.h and body.cc, lines cited @
// feb46ee808abee961e9321277b70b55697d3f8ad, then @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which Response extends.
//
// Not ported: the body attribute (there is no ReadableStream), formData()
// and textStream().
type body interface {
	// bodyBuffer is the body, nil when there is none (Body::BodyBuffer).
	bodyBuffer() *bodyStreamBuffer
	// mimeType is the type a blob of the body has (Body::MimeType).
	mimeType() string
}

// bodyStreamBuffer is a body's bytes: Blink's BodyStreamBuffer
// (core/fetch/body_stream_buffer.h at both SHAs), a stream over the data
// pipe a response arrives through. A louis14 fetcher answers with the whole
// response, so here it is the bytes and whether they were read.
type bodyStreamBuffer struct {
	data []byte
	// disturbed is true once something read the body
	// (BodyStreamBuffer::IsStreamDisturbed).
	disturbed bool
}

// isBodyUsed mirrors Body::IsBodyUsed (body.cc:435, :428).
func isBodyUsed(b body) bool {
	buffer := b.bodyBuffer()
	return buffer != nil && buffer.disturbed
}

// rejectInvalidConsumption mirrors Body::RejectInvalidConsumption
// (body.cc:447, :440). A body being read is locked and disturbed at once,
// and of the two errors Blink throws for it script sees the second, which
// is the one thrown here.
func rejectInvalidConsumption(vm *goja.Runtime, context string, b body) {
	if isBodyUsed(b) {
		throwTypeError(vm, context+"body stream already read")
	}
}

// bodyConsumer makes the value a body's promise resolves with: Blink's
// subclasses of BodyConsumerBase (body.cc:40, :39).
type bodyConsumer struct {
	// didFetchDataLoaded makes the value of the body's bytes. An error is
	// the reason the promise is rejected with, at once.
	didFetchDataLoaded func(data []byte) (goja.Value, *goja.Exception)
	// onNoBody settles the promise of a class with no body.
	onNoBody func(resolve, reject func(any) error)
}

// loadAndConvertBody mirrors Body::LoadAndConvertBody (body.cc:237, :230):
// the promise of what consumer makes of the body. The body is read in a
// task (FetchDataLoader, which reads the data pipe), and the promise
// resolved in a later one (BodyConsumerBase::ResolveLater, :76, :69).
func (ctx *domContext) loadAndConvertBody(context string, b body, consumer bodyConsumer) goja.Value {
	vm, engine := ctx.vm, ctx.engine
	// Body::ShouldLoadBody (:214, :207).
	rejectInvalidConsumption(vm, context, b)
	promise, resolve, reject := vm.NewPromise()
	buffer := b.bodyBuffer()
	if buffer == nil {
		consumer.onNoBody(resolve, reject)
		return vm.ToValue(promise)
	}
	buffer.disturbed = true
	engine.postTask(func() {
		var value goja.Value
		var exception *goja.Exception
		engine.runInScript(func() {
			if value, exception = consumer.didFetchDataLoaded(buffer.data); exception != nil {
				_ = reject(exception.Value())
			}
		})
		if exception == nil {
			engine.postTask(func() { engine.runInScript(func() { _ = resolve(value) }) })
		}
	})
	return vm.ToValue(promise)
}

// utf8Decode decodes data as UTF-8 without its byte order mark
// (TextResourceDecoderOptions::CreateUTF8Decode, which the loaders of
// text() and json() use, body.cc:205, :198).
func utf8Decode(data []byte) string {
	text, err := unicode.UTF8BOM.NewDecoder().Bytes(data)
	if err != nil {
		return ""
	}
	return string(text)
}

// registerBody defines the members of the mixin Body on the interface of
// info, a class that implements body (core/fetch/body.idl at both SHAs).
func registerBody[T any, B interface {
	*T
	body
}](ctx *domContext, info *wrapperTypeInfo[T]) {
	vm := ctx.vm
	newUint8Array := uint8ArrayFactory(vm)
	// v8::JSON::Parse and V8ThrowException::CreateSyntaxError, which a page's
	// own JSON.parse and SyntaxError do not replace.
	jsonParse, _ := goja.AssertFunction(vm.Get("JSON").ToObject(vm).Get("parse"))
	syntaxError := vm.Get("SyntaxError")
	resolved := func(value func(data []byte) goja.Value) bodyConsumer {
		return bodyConsumer{
			didFetchDataLoaded: func(data []byte) (goja.Value, *goja.Exception) { return value(data), nil },
			onNoBody:           func(resolve, _ func(any) error) { _ = resolve(value(nil)) },
		}
	}
	consume := func(name string, consumer func(b body) bodyConsumer) {
		info.promiseMethod(name, 0, func(impl *T, _ goja.FunctionCall) goja.Value {
			b := B(impl)
			return ctx.loadAndConvertBody(failedToExecute(name, info.name), b, consumer(b))
		})
	}

	info.attribute("bodyUsed", func(impl *T) goja.Value { return vm.ToValue(isBodyUsed(B(impl))) }, nil)
	// Body::arrayBuffer with BodyArrayBufferConsumer (body.cc:264,131;
	// :257,124).
	consume("arrayBuffer", func(body) bodyConsumer {
		return resolved(func(data []byte) goja.Value { return newArrayBuffer(vm, data) })
	})
	// Body::blob with BodyBlobConsumer (body.cc:276,119; :269,112).
	consume("blob", func(b body) bodyConsumer {
		return resolved(func(data []byte) goja.Value {
			return ctx.blobType.wrap(&blob{data: data, contentType: b.mimeType()})
		})
	})
	// Body::bytes with BodyUint8ArrayConsumer (body.cc:294,141; :287,134).
	consume("bytes", func(body) bodyConsumer {
		return resolved(newUint8Array)
	})
	// Body::json with BodyJsonConsumer (body.cc:356,184; :349,177): text
	// that does not parse rejects with the parser's exception.
	consume("json", func(body) bodyConsumer {
		return bodyConsumer{
			didFetchDataLoaded: func(data []byte) (goja.Value, *goja.Exception) {
				parsed, err := jsonParse(goja.Undefined(), vm.ToValue(utf8Decode(data)))
				switch err := err.(type) {
				case nil:
					return parsed, nil
				case *goja.Exception:
					return nil, err
				default:
					// An interrupted script is the task's error (runTask).
					panic(err)
				}
			},
			onNoBody: func(_, reject func(any) error) {
				_ = reject(must(vm.New(syntaxError, vm.ToValue("Unexpected end of input"))))
			},
		}
	})
	// Body::text with BodyTextConsumer (body.cc:367,174; :360,167).
	consume("text", func(body) bodyConsumer {
		return resolved(func(data []byte) goja.Value { return vm.ToValue(utf8Decode(data)) })
	})
}

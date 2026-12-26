package js

import (
	"encoding/base64"

	"louis14/pkg/html"

	"github.com/dop251/goja"
)

// The values of FileReader.readyState (FileReader::ReadyState,
// core/fileapi/file_reader.h:70; the constants of file_reader.idl, :48-50;
// both @ feb46ee808abee961e9321277b70b55697d3f8ad and @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
const (
	fileReaderEmpty   = 0
	fileReaderLoading = 1
	fileReaderDone    = 2
)

// fileReaderLoadingState mirrors FileReader::LoadingState
// (core/fileapi/file_reader.h:129 @ feb46ee8 and @ a9f50e52).
type fileReaderLoadingState int

const (
	loadingStateNone fileReaderLoadingState = iota
	loadingStatePending
	loadingStateLoading
	loadingStateAborted
)

// fileReadType mirrors FileReadType (core/fileapi/file_read_type.h:10 @
// feb46ee8 and @ a9f50e52).
type fileReadType int

const (
	readAsArrayBuffer fileReadType = iota
	readAsBinaryString
	readAsText
	readAsDataURL
)

// The types of the events a FileReader fires, besides load and error.
const (
	eventTypeLoadstart = "loadstart"
	eventTypeProgress  = "progress"
	eventTypeAbort     = "abort"
	eventTypeLoadend   = "loadend"
)

// fileReaderEventTypes are the events FileReader has an event handler
// attribute for, in the order of file_reader.idl.
var fileReaderEventTypes = []string{
	eventTypeLoadstart, eventTypeProgress, eventTypeLoad, eventTypeAbort, eventTypeError, eventTypeLoadend,
}

const fileReaderInterface = "FileReader"

// abortErrorMessage is the message of the AbortError a FileReader has after
// abort() (kAbortErrorMessage, core/fileapi/file_error.cc:44 at both SHAs).
const abortErrorMessage = "An ongoing operation was aborted, typically with a call to abort()."

// fileReader is script's FileReader (core/fileapi/file_reader.h and .cc,
// lines cited @ feb46ee808abee961e9321277b70b55697d3f8ad, then @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// Not ported: FileReader::ThrottlingController (:72, :76), which holds back
// a read while a hundred others run, so a read is started as soon as it is
// asked for; and DidFail (:451, :455), since reading a blob held in memory
// cannot fail.
type fileReader struct {
	ctx *domContext
	// target stands for the reader in the context's listener map, which
	// keys every event target by a node; the reader's wrapper is the
	// node's value (domContext.cache).
	target *html.Node

	state        int
	loadingState fileReaderLoadingState
	readType     fileReadType
	encoding     string
	// blobData and blobType are the snapshot ReadInternal takes of the
	// blob: the read is of the blob as it was then.
	blobData []byte
	blobType string
	loader   *fileReaderLoader
	// result is null until the read is done, err null unless it was
	// aborted.
	result goja.Value
	err    goja.Value
}

// eventTargetStandInName is the tag name of the node that stands for an
// event target that is no node (fileReader.target); no element can have it.
const eventTargetStandInName = "#filereader"

// isEventTargetStandIn reports whether node stands for an event target that
// is no node, so that its wrapper is not taken for a Node's (unwrapNode).
func isEventTargetStandIn(node *html.Node) bool {
	return node.TagName == eventTargetStandInName
}

func (ctx *domContext) newFileReader() *fileReader {
	return &fileReader{ctx: ctx, target: &html.Node{TagName: eventTargetStandInName}, result: goja.Null(), err: goja.Null()}
}

// readInternal mirrors FileReader::ReadInternal (:272, :276), context the
// bindings' prefix for the exception it throws.
func (r *fileReader) readInternal(context string, b *blob, readType fileReadType) {
	// If multiple concurrent read methods are called on the same
	// FileReader, InvalidStateError should be thrown when the state is
	// kLoading.
	if r.state == fileReaderLoading {
		r.ctx.throwNamedError("InvalidStateError", context+"The object is already busy reading Blobs.")
	}
	// "Snapshot" the Blob data rather than the Blob itself.
	r.blobData, r.blobType = b.data, b.contentType
	r.readType = readType
	r.state = fileReaderLoading
	r.loadingState = loadingStatePending
	r.err, r.result = goja.Null(), goja.Null()
	r.executePendingRead()
}

// executePendingRead mirrors FileReader::ExecutePendingRead (:317, :321).
func (r *fileReader) executePendingRead() {
	r.loadingState = loadingStateLoading
	r.loader = &fileReaderLoader{engine: r.ctx.engine, client: r}
	r.loader.start(r.blobData)
	r.blobData = nil
}

// abort mirrors FileReader::abort (:327, :331).
func (r *fileReader) abort() {
	if r.loadingState != loadingStateLoading && r.loadingState != loadingStatePending {
		return
	}
	r.loadingState = loadingStateAborted
	// Synchronously cancel the loader before dispatching events. This way
	// we make sure the FileReader internal state stays consistent even if
	// another load is started from one of the event handlers, or right
	// after abort returns.
	r.terminate()
	// Setting error implicitly makes |result| return null.
	r.err = r.ctx.namedError("AbortError", abortErrorMessage)
	r.fireEvent(eventTypeAbort)
	if r.state != fileReaderLoading {
		r.fireEvent(eventTypeLoadend)
	}
}

// getResult mirrors FileReader::result (:362, :366).
func (r *fileReader) getResult() goja.Value {
	if !goja.IsNull(r.err) || r.loader == nil {
		return goja.Null()
	}
	// Only set the result after |loader_| has finished loading.
	if !r.loader.finishedLoading || r.state != fileReaderDone {
		return goja.Null()
	}
	return r.result
}

// terminate mirrors FileReader::Terminate (:376, :380).
func (r *fileReader) terminate() {
	if r.loader != nil {
		r.loader.cancel()
		r.loader = nil
	}
	r.state = fileReaderDone
	r.result = goja.Null()
	r.loadingState = loadingStateNone
}

// didStartLoading mirrors FileReader::DidStartLoading (:386, :390).
func (r *fileReader) didStartLoading() {
	r.fireEvent(eventTypeLoadstart)
}

// didFinishLoading mirrors FileReader::DidFinishLoading (:405, :409).
func (r *fileReader) didFinishLoading(data []byte) {
	if r.loadingState == loadingStateAborted {
		return
	}
	vm := r.ctx.vm
	switch r.readType {
	case readAsArrayBuffer:
		r.result = newArrayBuffer(vm, data)
	case readAsBinaryString:
		// ToBinaryString (core/fileapi/file_reader_data.cc:45 at both):
		// each byte a code unit.
		units := make([]uint16, len(data))
		for i, b := range data {
			units[i] = uint16(b)
		}
		r.result = vm.ToValue(goja.StringFromUTF16(units))
	case readAsText:
		r.result = vm.ToValue(decodeText(data, r.encoding))
	case readAsDataURL:
		r.result = vm.ToValue(toDataURL(data, r.blobType))
	}
	// It's important that we change m_loadingState before firing any
	// events since any of the events could call abort(), which internally
	// checks if we're still loading (therefore we need abort process) or
	// not.
	r.loadingState = loadingStateNone
	if r.loader.bytesLoaded > 0 {
		r.fireEvent(eventTypeProgress)
	}
	r.state = fileReaderDone
	r.fireEvent(eventTypeLoad)
	if r.state != fileReaderLoading {
		r.fireEvent(eventTypeLoadend)
	}
}

// toDataURL mirrors ToDataURL (core/fileapi/file_reader_data.cc:19 at both
// SHAs).
func toDataURL(data []byte, dataType string) string {
	if dataType == "" {
		// Match Firefox in defaulting to application/octet-stream when
		// the MIME type is unknown.
		dataType = "application/octet-stream"
	}
	return "data:" + dataType + ";base64," + base64.StdEncoding.EncodeToString(data)
}

// fireEvent mirrors FileReader::FireEvent (:481, :483): a ProgressEvent at
// the reader, with how much the loader has read, of how much.
func (r *fileReader) fireEvent(typ string) {
	lengthComputable, loaded, total := false, 0, 0
	if r.loader != nil {
		// The size of a blob held in memory is always known.
		lengthComputable, loaded, total = true, r.loader.bytesLoaded, r.loader.totalBytes
	}
	r.ctx.dispatchEventWithInit(r.target, typ, false, false, func(event *goja.Object) {
		_ = event.Set("lengthComputable", lengthComputable)
		_ = event.Set("loaded", loaded)
		_ = event.Set("total", total)
	})
}

// attributeEventListener returns the value of target's event handler IDL
// attribute for typ, null when it has none
// (EventTarget::GetAttributeEventListener, core/dom/events/event_target.cc:849
// @ feb46ee8, :829 @ a9f50e52).
func (ctx *domContext) attributeEventListener(target *html.Node, typ string) goja.Value {
	for _, l := range ctx.eventListeners[target][typ] {
		if l.attribute && !l.removed {
			return l.raw
		}
	}
	return goja.Null()
}

// registerFileReader defines the FileReader interface
// (core/fileapi/file_reader.idl at both SHAs). It runs after registerBlob.
//
// Not ported: dispatchEvent, which no event target of louis14 has yet.
func registerFileReader(ctx *domContext) {
	vm := ctx.vm
	info := newWrapperTypeInfo(vm, fileReaderInterface, 0, func([]goja.Value) *fileReader { return ctx.newFileReader() })
	// The reader's wrapper is the value of the node that stands for it, so
	// that it is the target of the events fired at it.
	info.wrapped = func(r *fileReader, wrapper *goja.Object) { ctx.cache[r.target] = wrapper }
	info.constant("EMPTY", fileReaderEmpty)
	info.constant("LOADING", fileReaderLoading)
	info.constant("DONE", fileReaderDone)

	read := func(name string, readType fileReadType) {
		info.method(name, 1, func(r *fileReader, call goja.FunctionCall) goja.Value {
			context := failedToExecute(name, fileReaderInterface)
			requireArgumentCount(vm, context, call.Arguments, 1)
			b := ctx.blobType.toImpl(call.Arguments[0])
			if b == nil {
				// ExceptionMessages::ArgumentNotOfType
				// (platform/bindings/exception_messages.cc:222, :239).
				throwTypeError(vm, context+"parameter 1 is not of type 'Blob'.")
			}
			if readType == readAsText {
				// FileReader::readAsText (:249,260; :253,264).
				r.encoding = ""
				if label := call.Argument(1); !isUndefined(label) {
					r.encoding = toUSVString(vm, context, label)
				}
			}
			r.readInternal(context, b, readType)
			return goja.Undefined()
		})
	}
	read("readAsArrayBuffer", readAsArrayBuffer)
	read("readAsBinaryString", readAsBinaryString)
	read("readAsText", readAsText)
	read("readAsDataURL", readAsDataURL)
	info.method("abort", 0, func(r *fileReader, _ goja.FunctionCall) goja.Value {
		r.abort()
		return goja.Undefined()
	})
	info.attribute("readyState", func(r *fileReader) goja.Value { return vm.ToValue(r.state) }, nil)
	info.attribute("result", (*fileReader).getResult, nil)
	info.attribute("error", func(r *fileReader) goja.Value { return r.err }, nil)
	for _, typ := range fileReaderEventTypes {
		info.attribute("on"+typ,
			func(r *fileReader) goja.Value { return ctx.attributeEventListener(r.target, typ) },
			func(r *fileReader, value goja.Value) { ctx.setAttributeEventListener(r.target, typ, value) })
	}
	// EventTarget, which FileReader inherits.
	info.method("addEventListener", 2, func(r *fileReader, call goja.FunctionCall) goja.Value {
		ctx.addEventListener(r.target, call)
		return goja.Undefined()
	})
	info.method("removeEventListener", 2, func(r *fileReader, call goja.FunctionCall) goja.Value {
		ctx.removeEventListener(r.target, call)
		return goja.Undefined()
	})
}

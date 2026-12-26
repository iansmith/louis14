package js

import (
	"math"
	"reflect"
	"strings"

	"github.com/dop251/goja"
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/htmlindex"
	"golang.org/x/text/encoding/unicode"
	"golang.org/x/text/transform"
)

// blob is script's Blob (core/fileapi/blob.h and blob.cc, lines cited @
// feb46ee808abee961e9321277b70b55697d3f8ad, then @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Blink's holds a BlobDataHandle
// onto bytes the browser process keeps; here it holds the bytes, which
// never change once the blob is made.
//
// Not ported: stream() and textStream() (there is no ReadableStream), and
// File.
type blob struct {
	data        []byte
	contentType string
}

const blobInterface = "Blob"

// The values of the IDL enum EndingType (core/fileapi/blob_property_bag.idl
// at both SHAs).
const (
	endingTransparent = "transparent"
	endingNative      = "native"
)

// normalizeBlobType mirrors Blob::NormalizeType (blob.cc:346, :361): a type
// that is too long, or has a character outside U+0020 to U+007E
// (IsValidBlobType, :67 at both), is the empty string; any other is
// lower-cased.
func normalizeBlobType(contentType string) string {
	if len(contentType) > 65535 {
		return ""
	}
	for _, c := range contentType {
		if c < 0x20 || c > 0x7E {
			return ""
		}
	}
	return strings.ToLower(contentType)
}

// normalizeLineEndingsToNative mirrors NormalizeLineEndingsToNative
// (platform/wtf/text/line_ending.cc:210 at both SHAs) for a platform that
// is not Windows: CR LF and a lone CR each become LF.
func normalizeLineEndingsToNative(text string) string {
	return strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
}

// clampSliceOffsets mirrors Blob::ClampSliceOffsets (blob.cc:210, :216).
func clampSliceOffsets(size, start, end int64) (int64, int64) {
	// Convert the negative value that is used to select from the end.
	if start < 0 {
		start += size
	}
	if end < 0 {
		end += size
	}
	// Clamp the range if it exceeds the size limit.
	if start < 0 {
		start = 0
	}
	if end < 0 {
		end = 0
	}
	if start >= size {
		start, end = 0, 0
	} else if end < start {
		end = start
	} else if end > size {
		end = size
	}
	return start, end
}

// slice mirrors Blob::slice (blob.cc:234, :240).
func (b *blob) slice(start, end int64, contentType string) *blob {
	start, end = clampSliceOffsets(int64(len(b.data)), start, end)
	return &blob{data: b.data[start:end], contentType: normalizeBlobType(contentType)}
}

// decodeText is FileReaderData's ToTextString
// (core/fileapi/file_reader_data.cc:50 at both SHAs): the bytes decoded as
// label names, UTF-8 for a label that names no encoding, and in either case
// as the Unicode encoding of a byte order mark the data starts with.
func decodeText(data []byte, label string) string {
	var fallback encoding.Encoding = unicode.UTF8
	if named, err := htmlindex.Get(label); err == nil {
		fallback = named
	}
	text, _, err := transform.Bytes(unicode.BOMOverride(fallback.NewDecoder()), data)
	if err != nil {
		return ""
	}
	return string(text)
}

// toClampedLongLong converts v to an IDL [Clamp] long long.
func toClampedLongLong(v goja.Value) int64 {
	number := v.ToFloat()
	switch {
	case math.IsNaN(number):
		return 0
	case number >= math.MaxInt64:
		return math.MaxInt64
	case number <= math.MinInt64:
		return math.MinInt64
	}
	return int64(math.RoundToEven(number))
}

// blobFileReaderClient reads a blob for a promise: Blink's
// BlobFileReaderClient (core/fileapi/blob.cc:83 @ feb46ee8, :89 @ a9f50e52),
// which settles the promise when its FileReaderLoader has finished
// (DidFinishLoading, :112 @ feb46ee8, :118 @ a9f50e52).
type blobFileReaderClient struct {
	engine  *Engine
	resolve func(result any) error
	// result makes the promise's value of the blob's bytes.
	result func(data []byte) goja.Value
}

func (c *blobFileReaderClient) didStartLoading() {}

func (c *blobFileReaderClient) didFinishLoading(data []byte) {
	c.engine.runInScript(func() { _ = c.resolve(c.result(data)) })
}

// readBlob returns a promise for what result makes of b's bytes.
func (ctx *domContext) readBlob(b *blob, result func(data []byte) goja.Value) goja.Value {
	promise, resolve, _ := ctx.vm.NewPromise()
	loader := &fileReaderLoader{engine: ctx.engine, client: &blobFileReaderClient{engine: ctx.engine, resolve: resolve, result: result}}
	loader.start(b.data)
	return ctx.vm.ToValue(promise)
}

// newArrayBuffer returns an ArrayBuffer holding a copy of data.
func newArrayBuffer(vm *goja.Runtime, data []byte) goja.Value {
	return vm.ToValue(vm.NewArrayBuffer(append([]byte{}, data...)))
}

// uint8ArrayFactory returns the function that makes a Uint8Array over a copy
// of data, with the Uint8Array the realm has now: one a page defines later
// under that name is not what the bindings construct.
func uint8ArrayFactory(vm *goja.Runtime) func(data []byte) goja.Value {
	uint8Array := vm.Get("Uint8Array").ToObject(vm)
	return func(data []byte) goja.Value { return must(vm.New(uint8Array, newArrayBuffer(vm, data))) }
}

// registerBlob defines the Blob interface (core/fileapi/blob.idl at both
// SHAs).
func registerBlob(ctx *domContext) {
	vm := ctx.vm
	arrayBuffer := vm.Get("ArrayBuffer").ToObject(vm)
	isView, _ := goja.AssertFunction(arrayBuffer.Get("isView"))
	newUint8Array := uint8ArrayFactory(vm)
	arrayBufferType := reflect.TypeOf(goja.ArrayBuffer{})

	var info *wrapperTypeInfo[blob]
	// Blob::Create and PopulateBlobData (blob.cc:148,181; :154,187). The
	// bindings convert the arguments in order: each part to the BlobPart
	// union as the sequence is read, then the dictionary.
	info = newWrapperTypeInfo(vm, blobInterface, 0, func(arguments []goja.Value) *blob {
		context := failedToConstruct(blobInterface)
		// A part's text is appended once the options say whether to
		// normalize its line endings; its bytes are kept as they are.
		type blobPart struct {
			bytes []byte
			text  string
		}
		var parts []blobPart
		if len(arguments) > 0 && !isUndefined(arguments[0]) {
			forEachInSequence(vm, context, arguments[0], func(part goja.Value) {
				if object, ok := part.(*goja.Object); ok {
					view, _ := isView(arrayBuffer, object)
					if object.ExportType() == arrayBufferType || view.ToBoolean() {
						var bytes []byte
						if err := vm.ExportTo(object, &bytes); err != nil {
							throwTypeError(vm, context+err.Error())
						}
						parts = append(parts, blobPart{bytes: append([]byte{}, bytes...)})
						return
					}
					if other := info.toImpl(object); other != nil {
						parts = append(parts, blobPart{bytes: other.data})
						return
					}
				}
				parts = append(parts, blobPart{text: toUSVString(vm, context, part)})
			})
		}
		endings, contentType := endingTransparent, ""
		if len(arguments) > 1 {
			if options := toDictionary(vm, context, "BlobPropertyBag", arguments[1]); options != nil {
				if value := options.enumMember("endings", "EndingType", endingTransparent, endingNative); value != "" {
					endings = value
				}
				contentType, _ = options.stringMember("type")
			}
		}
		b := &blob{contentType: normalizeBlobType(contentType)}
		for _, part := range parts {
			text := part.text
			if endings == endingNative {
				// BlobData::AppendText
				// (platform/blob/blob_data.cc:165 @ feb46ee8, :147 @
				// a9f50e52).
				text = normalizeLineEndingsToNative(text)
			}
			b.data = append(append(b.data, part.bytes...), text...)
		}
		return b
	})
	ctx.blobType = info

	info.attribute("size", func(b *blob) goja.Value { return vm.ToValue(len(b.data)) }, nil)
	info.attribute("type", func(b *blob) goja.Value { return vm.ToValue(b.contentType) }, nil)
	info.method("slice", 0, func(b *blob, call goja.FunctionCall) goja.Value {
		start, end, contentType := int64(0), int64(math.MaxInt64), ""
		if v := call.Argument(0); !isUndefined(v) {
			start = toClampedLongLong(v)
		}
		if v := call.Argument(1); !isUndefined(v) {
			end = toClampedLongLong(v)
		}
		if v := call.Argument(2); !isUndefined(v) {
			contentType = toUSVString(vm, failedToExecute("slice", blobInterface), v)
		}
		return info.wrap(b.slice(start, end, contentType))
	})
	// Blob::text, arrayBuffer and bytes (blob.cc:287,299,311; :293,305,317).
	info.promiseMethod("text", 0, func(b *blob, _ goja.FunctionCall) goja.Value {
		return ctx.readBlob(b, func(data []byte) goja.Value { return vm.ToValue(decodeText(data, "")) })
	})
	info.promiseMethod("arrayBuffer", 0, func(b *blob, _ goja.FunctionCall) goja.Value {
		return ctx.readBlob(b, func(data []byte) goja.Value { return newArrayBuffer(vm, data) })
	})
	info.promiseMethod("bytes", 0, func(b *blob, _ goja.FunctionCall) goja.Value {
		return ctx.readBlob(b, newUint8Array)
	})
}

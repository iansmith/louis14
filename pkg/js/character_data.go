package js

import (
	"fmt"
	"slices"
	"unicode/utf16"

	"louis14/pkg/html"

	"github.com/dop251/goja"
)

// blink::CharacterData (core/dom/character_data.cc) and Text::splitText
// (core/dom/text.cc), cited @ feb46ee808abee961e9321277b70b55697d3f8ad. A text
// node is louis14's only CharacterData: the parser drops comments. Offsets and
// counts are UTF-16 code units. setTextData is SetDataAndUpdate, the one place
// that stores the data.

// characterDataMethod is the method of that name of node, a text node: one of
// its CharacterData members, or Text's splitText. The offsets and counts are
// IDL `unsigned long`.
func (ctx *domContext) characterDataMethod(node *html.Node, method string) goja.Value {
	iface, required := "CharacterData", 1
	switch method {
	case "substringData", "insertData", "deleteData":
		required = 2
	case "replaceData":
		required = 3
	case "splitText":
		iface = "Text"
	}
	return ctx.vm.ToValue(func(call goja.FunctionCall) goja.Value {
		ctx.requireArguments(call, method, iface, required)
		arg := call.Argument
		switch method {
		case "substringData":
			return ctx.substringData(node, toUint32(arg(0)), toUint32(arg(1)))
		case "appendData":
			// CharacterData::appendData (:85-93) moves no live range.
			setTextData(node, node.Text+arg(0).String())
		case "insertData":
			// CharacterData::insertData (:95-114).
			ctx.replaceData(node, method, toUint32(arg(0)), 0, arg(1).String())
		case "deleteData":
			// CharacterData::deleteData (:140-155).
			ctx.replaceData(node, method, toUint32(arg(0)), toUint32(arg(1)), "")
		case "replaceData":
			ctx.replaceData(node, method, toUint32(arg(0)), toUint32(arg(1)), arg(2).String())
		case "splitText":
			return ctx.elementProxy(ctx.splitText(node, toUint32(arg(0))))
		}
		return goja.Undefined()
	})
}

// dataUnits is a text node's data as UTF-16 code units. A surrogate that an
// edit separates from its pair is stored as U+FFFD, one unit like the
// surrogate it replaces, the data being a Go string.
func dataUnits(node *html.Node) []uint16 {
	return utf16.Encode([]rune(node.Text))
}

// validateOffsetCount is CharacterData::ValidateOffsetCount (:116-138): it
// returns count clamped to the end of data length units long, and throws
// IndexSizeError for an offset past that end.
func (ctx *domContext) validateOffsetCount(method string, offset, count uint32, length int) int {
	if int64(offset) > int64(length) {
		ctx.throwNamedError("IndexSizeError", fmt.Sprintf(
			"Failed to execute '%s' on 'CharacterData': The offset %d is greater than the node's length (%d).",
			method, offset, length))
	}
	return int(min(int64(count), int64(length)-int64(offset)))
}

// substringData is CharacterData::substringData (:63-83). The string script
// gets holds the units themselves, half a surrogate pair included.
func (ctx *domContext) substringData(node *html.Node, offset, count uint32) goja.Value {
	units := dataUnits(node)
	n := ctx.validateOffsetCount("substringData", offset, count, len(units))
	return goja.StringFromUTF16(units[offset:][:n])
}

// replaceData is CharacterData::replaceData (:157-182), which is insertData
// with a count of 0 and deleteData with no data.
func (ctx *domContext) replaceData(node *html.Node, method string, offset, count uint32, data string) {
	units := dataUnits(node)
	removed := ctx.validateOffsetCount(method, offset, count, len(units))
	at, inserted := int(offset), utf16.Encode([]rune(data))
	setTextData(node, string(utf16.Decode(slices.Replace(units, at, at+removed, inserted...))))
	ctx.didRemoveText(node, at, removed)
	ctx.didInsertText(node, at, len(inserted))
}

// setData is CharacterData::setData (:55-61), what the data, nodeValue and
// textContent setters of a text node run: a live range's boundary points in
// the node go to its start.
func (ctx *domContext) setData(node *html.Node, data string) {
	length := lengthOfContents(node)
	setTextData(node, data)
	ctx.didRemoveText(node, 0, length)
}

// splitText is Text::splitText (core/dom/text.cc:119-163): node keeps the data
// before offset, and a new text node, its next sibling when it has a parent,
// takes the rest.
func (ctx *domContext) splitText(node *html.Node, offset uint32) *html.Node {
	units := dataUnits(node)
	if int64(offset) > int64(len(units)) {
		ctx.throwNamedError("IndexSizeError", fmt.Sprintf(
			"Failed to execute 'splitText' on 'Text': The offset %d is larger than the Text node's length.", offset))
	}
	at := int(offset)
	rest := &html.Node{Type: html.TextNode}
	setTextData(rest, string(utf16.Decode(units[at:])))
	rest.SetNodeDocument(node.NodeDocument())
	setTextData(node, string(utf16.Decode(units[:at])))
	if parent := node.Parent; parent != nil {
		ctx.insertNodesBefore(parent, []*html.Node{rest}, nextSibling(node))
		ctx.didSplitTextNode(node)
	} else {
		ctx.didRemoveText(node, at, len(units)-at)
	}
	return rest
}

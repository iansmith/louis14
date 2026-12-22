package js

import "testing"

// characterDataScript is rangeStateScript with text, a fresh text node, and
// message, the name and message of the exception fn throws.
const characterDataScript = rangeStateScript + `
	function text(s) { return document.createTextNode(s); }
	function message(fn) {
		try { fn(); } catch (e) { return e.name + ": " + e.message; }
		return "nothing thrown";
	}
`

// CharacterData's four editing methods and length, in UTF-16 code units, with
// the count clamped to the end of the data (core/dom/character_data.cc:63-182
// @ feb46ee808abee961e9321277b70b55697d3f8ad).
func TestCharacterDataEditing(t *testing.T) {
	runDatasetScript(t, `<div>abcdef</div>`, characterDataScript+`
		var n = document.querySelector("div").firstChild;
		check(n.length, 6, "length");
		check(n.substringData(1, 3), "bcd", "substringData");
		check(n.substringData(4, 100), "ef", "substringData with a count past the end");
		check(n.substringData(6, 1), "", "substringData at the end");
		n.replaceData(1, 2, "XYZ");
		check(n.data, "aXYZdef", "replaceData");
		check(n.length, 7, "length after replaceData");
		n.deleteData(1, 3);
		check(n.data, "adef", "deleteData");
		n.deleteData(2, 100);
		check(n.data, "ad", "deleteData with a count past the end");
		n.replaceData(2, 0, "!");
		check(n.data, "ad!", "replaceData at the end");
		n.insertData(0, ">");
		n.appendData("<");
		check(n.data, ">ad!<", "insertData and appendData");
		check(n.nodeValue, ">ad!<", "nodeValue");
		check(document.querySelector("div").textContent, ">ad!<", "the parent's textContent");

		var smile = text("a😀b");
		check(smile.length, 4, "length of a surrogate pair");
		check(smile.substringData(1, 2), "😀", "substringData of a surrogate pair");
		smile.replaceData(3, 1, "c");
		check(smile.data, "a😀c", "replaceData after a surrogate pair");
		smile.insertData(3, "d");
		check(smile.data, "a😀dc", "insertData after a surrogate pair");
		smile.deleteData(1, 2);
		check(smile.data, "adc", "deleteData of a surrogate pair");
	`)
}

// offset and count are IDL unsigned long (ECMAScript ToUint32), the data
// arguments DOMString, and every argument is required.
func TestCharacterDataArgumentConversion(t *testing.T) {
	runDatasetScript(t, `<div></div>`, characterDataScript+`
		check(text("abc").substringData("1", 1.9), "b", "a string offset and a fraction");
		check(text("abc").substringData(NaN, 1), "a", "NaN");
		check(text("abc").substringData(4294967297, 1), "b", "an offset past 2^32 wraps");
		check(text("abc").substringData(1, -1), "bc", "a negative count wraps to a large one");
		var n = text("abc");
		n.deleteData(1, -1);
		check(n.data, "a", "deleteData with count -1");
		n.appendData(null);
		check(n.data, "anull", "appendData(null)");
		n.replaceData(0, 5, undefined);
		check(n.data, "undefined", "replaceData with undefined data");

		n = text("abc");
		var calls = [
			["substringData", "CharacterData", [1]], ["replaceData", "CharacterData", [1, 1]],
			["deleteData", "CharacterData", [1]], ["insertData", "CharacterData", [1]],
			["appendData", "CharacterData", []], ["splitText", "Text", []],
		];
		calls.forEach(function(c) {
			var required = c[2].length + 1;
			var got = message(function() { n[c[0]].apply(n, c[2]); });
			var want = new RegExp("^TypeError: Failed to execute '" + c[0] + "' on '" + c[1] + "': " +
				required + " arguments? required, but only " + c[2].length + " present\\.$");
			check(want.test(got), true, c[0] + " with too few arguments: " + got);
		});
		check(n.data, "abc", "data after the TypeErrors");
	`)
}

// An offset past the data's length throws IndexSizeError with Blink's message,
// behind the bindings' prefix, and leaves the data alone
// (CharacterData::ValidateOffsetCount, core/dom/character_data.cc:116, and
// Text::splitText, core/dom/text.cc:119, @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestCharacterDataIndexSizeError(t *testing.T) {
	runDatasetScript(t, `<div></div>`, characterDataScript+`
		var n = text("a😀");
		function past(method, fn) {
			check(message(fn), "IndexSizeError: Failed to execute '" + method +
				"' on 'CharacterData': The offset 4 is greater than the node's length (3).", method);
		}
		past("substringData", function() { n.substringData(4, 0); });
		past("insertData", function() { n.insertData(4, "x"); });
		past("deleteData", function() { n.deleteData(4, 0); });
		past("replaceData", function() { n.replaceData(4, 0, "x"); });
		check(message(function() { n.deleteData(-1, 1); }),
			"IndexSizeError: Failed to execute 'deleteData' on 'CharacterData': The offset 4294967295 is greater than the node's length (3).",
			"a negative offset");
		check(message(function() { n.splitText(4); }),
			"IndexSizeError: Failed to execute 'splitText' on 'Text': The offset 4 is larger than the Text node's length.", "splitText");
		check(n.data, "a😀", "data after the errors");
	`)
}

// A known difference from Chrome: a text node's data is a Go UTF-8 string,
// which cannot hold half a surrogate pair. A half that an edit separates from
// its other half is stored as U+FFFD, so every length and offset stays as in
// Chrome; halves that one edit leaves next to each other are the character
// again.
func TestCharacterDataInsideSurrogatePair(t *testing.T) {
	runDatasetScript(t, `<div></div>`, characterDataScript+`
		check(text("😀").substringData(0, 1).charCodeAt(0), 0xD83D, "substringData returns the half");
		check(text("😀").substringData(1, 1).charCodeAt(0), 0xDE00, "substringData returns the other half");
		var n = text("a😀b");
		n.deleteData(2, 1);
		check(n.data, "a\uFFFDb", "deleteData of one half");
		check(n.length, 3, "length after deleting one half");
		n = text("a😀b");
		n.insertData(2, "-");
		check(n.data, "a\uFFFD-\uFFFDb", "insertData between the halves");
		check(n.length, 5, "length after splitting a pair");
		n = text("a😀b");
		n.replaceData(2, 0, "");
		check(n.data, "a😀b", "an edit that keeps the halves together");
		n = text("😀");
		var rest = n.splitText(1);
		check(n.data, "\uFFFD", "the first half after splitText");
		check(rest.data, "\uFFFD", "the second half after splitText");
	`)
}

// splitText counts UTF-16 code units and puts the new node, which keeps the
// rest of the data, after the old one (core/dom/text.cc:119-163 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestSplitTextUTF16(t *testing.T) {
	runDatasetScript(t, `<div>a😀bc<i></i></div>`, characterDataScript+`
		var div = document.querySelector("div"), n = div.firstChild, i = div.lastChild;
		var rest = n.splitText(3);
		check(n.data, "a😀", "old node");
		check(rest.data, "bc", "new node");
		check(n.nextSibling, rest, "the new node follows the old");
		check(rest.nextSibling, i, "the new node is before the old one's sibling");
		check(rest.splitText(2).data, "", "splitText at the end");

		var loose = text("abc");
		rest = loose.splitText(1);
		check(loose.data, "a", "old node without a parent");
		check(rest.data, "bc", "new node without a parent");
		check(rest.parentNode, null, "the new node has no parent either");
	`)
}

// data, nodeValue and textContent all set a text node's data
// (CharacterData::setData and setNodeValue, core/dom/character_data.cc:55,
// :190 @ feb46ee808abee961e9321277b70b55697d3f8ad; Node::setTextContent,
// core/dom/node.cc:2436 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). data is
// [LegacyNullToEmptyString], and null is empty for the other two as well.
func TestCharacterDataSetters(t *testing.T) {
	runDatasetScript(t, `<div>x</div>`, characterDataScript+`
		var n = document.querySelector("div").firstChild;
		n.textContent = "abc";
		check(n.data, "abc", "textContent");
		check(n.childNodes.length, 0, "a text node has no children after textContent");
		check(n.parentNode.textContent, "abc", "the parent's textContent");
		["data", "nodeValue", "textContent"].forEach(function(name) {
			n.data = "abc";
			n[name] = null;
			check(n.data, "", name + " = null");
			n[name] = 5;
			check(n.data, "5", name + " = 5");
			n[name] = undefined;
			check(n.data, name === "data" ? "undefined" : "", name + " = undefined");
		});
		var div = n.parentNode;
		div.textContent = null;
		check(div.childNodes.length, 0, "an element's textContent = null");
	`)
}

// Only a text node has the CharacterData members.
func TestCharacterDataMembers(t *testing.T) {
	runDatasetScript(t, `<div>x</div>`, characterDataScript+`
		var div = document.querySelector("div"), n = div.firstChild;
		var names = ["data", "length", "substringData", "appendData", "insertData", "deleteData", "replaceData", "splitText"];
		var keys = [];
		for (var k in n) keys.push(k);
		names.forEach(function(name) {
			check(name in n, true, name + " in a text node");
			check(keys.indexOf(name) >= 0, true, "for-in of a text node lists " + name);
			if (name !== "data") check(name in div, false, name + " in a div");
		});
		check(div.length, undefined, "a div has no length");
		div.length = 3;
		check(div.length, 3, "a div takes an expando called length");
		n.length = 9;
		check(n.length, 1, "length is readonly");
	`)
}

// Edits move the live ranges and the selection in the text node
// (Range::DidInsertText and DidRemoveText, core/dom/range.cc:1510-1547 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestCharacterDataLiveRanges(t *testing.T) {
	runDatasetScript(t, `<div>0123456789</div>`, characterDataScript+`
		var n = document.querySelector("div").firstChild;
		function offsets(r) { return r.startOffset + "," + r.endOffset; }
		// edit runs op over "0123456789" with ranges before, after, around,
		// inside and at the place op edits.
		function edit(what, op, want) {
			n.data = "0123456789";
			var ranges = [[1, 2], [7, 9], [2, 8], [4, 5], [3, 3]].map(function(o) { return rangeOver(n, o[0], o[1]); });
			op();
			check(ranges.map(offsets).join(" "), want, what);
		}
		edit("insertData", function() { n.insertData(3, "ab"); }, "1,2 9,11 2,10 6,7 3,3");
		edit("deleteData", function() { n.deleteData(3, 2); }, "1,2 5,7 2,6 3,3 3,3");
		edit("deleteData over boundaries", function() { n.deleteData(1, 7); }, "1,1 1,2 1,1 1,1 1,1");
		edit("replaceData", function() { n.replaceData(3, 2, "xyz"); }, "1,2 8,10 2,9 3,3 3,3");
		edit("appendData", function() { n.appendData("xy"); }, "1,2 7,9 2,8 4,5 3,3");
		edit("data", function() { n.data = "0123456789"; }, "0,0 0,0 0,0 0,0 0,0");
		edit("textContent", function() { n.textContent = "0123456789"; }, "0,0 0,0 0,0 0,0 0,0");

		n.data = "0123456789";
		var selection = getSelection();
		selection.removeAllRanges();
		var r = rangeOver(n, 5, 6);
		selection.addRange(r);
		n.insertData(0, "ab");
		check(offsets(r), "7,8", "a range that is also the selection moves once");
		selection.collapse(n, 4);
		n.deleteData(0, 2);
		check(selection.getRangeAt(0).startOffset, 2, "the selection moves");
	`)
}

// splitText takes the boundary points past the split to the new node, and the
// one just after the old node past the new one (Range::DidSplitTextNode,
// core/dom/range.cc:1590-1607 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func TestSplitTextLiveRanges(t *testing.T) {
	runDatasetScript(t, `<div>abcdef<i></i></div>`, characterDataScript+`
		var div = document.querySelector("div"), n = div.firstChild;
		var inside = rangeOver(n, 1, 5);
		var atSplit = rangeOver(n, 3, 6);
		atSplit.setEnd(div, 1);
		var last = rangeOver(div, 0, 2);

		var rest = n.splitText(3);
		check(inside.startContainer, n, "start before the split");
		check(inside.startOffset, 1, "start offset before the split");
		check(inside.endContainer, rest, "end after the split");
		check(inside.endOffset, 2, "end offset after the split");
		check(atSplit.startContainer, n, "a boundary at the split stays");
		check(atSplit.startOffset, 3, "offset of a boundary at the split");
		check(atSplit.endOffset, 2, "a boundary just after the old node moves past the new one");
		check(last.startOffset, 0, "a boundary before the old node");
		check(last.endOffset, 3, "a boundary after a later child");

		var loose = text("abcdef");
		var r = rangeOver(loose, 1, 5);
		loose.splitText(3);
		check(r.startOffset, 1, "without a parent: start");
		check(r.endContainer, loose, "without a parent: the end stays in the old node");
		check(r.endOffset, 3, "without a parent: end offset");
	`)
}

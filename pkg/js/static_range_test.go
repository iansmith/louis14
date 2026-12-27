package js

import (
	"testing"

	"louis14/pkg/html"
)

func TestStaticRange(t *testing.T) {
	runChrome159Scenario(t, "static_range",
		// addRange takes no notice of a value that is no Range.
		"TypeError: Failed to execute 'addRange' on 'Selection': parameter 1 is not of type 'Range'.", "undefined")
}

// A highlight takes the ranges of both kinds, and a StaticRange whose boundary
// points are not positions of one tree in order is not painted
// (StaticRange::IsValid, core/dom/static_range.cc:66-88 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestHighlightOfStaticRanges(t *testing.T) {
	doc := parseHTML(t, `<div id="t">abc</div>`)
	doc.Scripts = append(doc.Scripts, `
		const text = document.getElementById("t").firstChild;
		const make = (startContainer, startOffset, endContainer, endOffset) =>
			new StaticRange({startContainer, startOffset, endContainer, endOffset});
		const live = new Range();
		live.setStart(text, 0);
		live.setEnd(text, 1);
		CSS.highlights.set("h", new Highlight(make(text, 1, text, 3), live,
			make(text, 1, text, 4), make(text, 2, text, 1), make(text, 0, document.createElement("p"), 0)));
	`)
	if err := New().Execute(doc); err != nil {
		t.Fatal(err)
	}
	text := doc.Root.ElementByID("t").Children[0]
	want := []html.Range{
		{StartContainer: text, StartOffset: 1, EndContainer: text, EndOffset: 3},
		{StartContainer: text, StartOffset: 0, EndContainer: text, EndOffset: 1},
	}
	got := doc.CustomHighlights["h"]
	if len(got) != len(want) {
		t.Fatalf("%d ranges, want %d", len(got), len(want))
	}
	for i := range want {
		if *got[i] != want[i] {
			t.Errorf("range %d = %+v, want %+v", i, *got[i], want[i])
		}
	}
}

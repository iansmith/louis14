package js

import (
	"cmp"
	"strings"
	"testing"

	"louis14/pkg/html"
)

// The popover attribute, showPopover(), hidePopover(), togglePopover() and the
// style of a popover (HTMLElement, core/html/html_element.cc:1290-2660, and
// core/html/resources/html.css:1984-2016 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestPopover(t *testing.T) {
	runChrome159Scenario(t, "popover",
		// getComputedStyle has the border box for the used width and height
		// of any element, and nothing for the initial position and
		// background-color or for the overflow of an <input>.
		"0px 0px 293px", "14px 14px 293px",
		"clip clip", " ",
		"inline static", "inline ",
		"rgba(0, 0, 0, 0)", "",
		// The font size of a form control is 13.3333px, not 40px / 3.
		"3.33333px", "3.33332px",
	)
}

// The beforetoggle and toggle events, and the popovers that showing or hiding
// another one closes (HTMLElement::ShowPopoverInternal, HidePopoverInternal
// and HideAllPopoversUntil, core/html/html_element.cc:2002-2960 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestPopoverEvents(t *testing.T) {
	runChrome159Scenario(t, "popover_events")
}

// The path of an event with a source ends where a listener would see the
// source and the target as one node (ToggleEvent::DispatchEvent, core/events/
// toggle_event.cc:82-89 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A source
// in the popover's own shadow tree does not end it
// (EventPath::AdjustForReferenceTarget, core/dom/events/event_path.cc:292-307 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestToggleEventPath(t *testing.T) { runChrome159Scenario(t, "toggle_event_path") }

// The open popovers are the document's (Document::PopoverAutoStack and the
// rest, core/dom/document.h:3080-3104 @
// feb46ee808abee961e9321277b70b55697d3f8ad), whichever window's script opened
// or closes them: here a frame's and its page's, which have a script engine
// each.
func TestPopoversOfFrameDocument(t *testing.T) {
	const popovers = `<!DOCTYPE html><body><div popover id="a"></div><div popover id="b"></div><div popover id="c"></div><script>
function byId(id) { return document.getElementById(id); }
`
	for _, test := range []struct {
		name string
		// parsed is what the page does before the frame's script runs, and
		// loaded after it.
		parsed, frame, loaded string
		open                  string
	}{
		{name: "the page removes a popover of the frame",
			frame: `byId("a").showPopover();`, loaded: `var a = byId("a"), body = a.parentNode; a.remove(); body.appendChild(a);`},
		{name: "the page opens another popover",
			frame: `byId("a").showPopover();`, loaded: `byId("b").showPopover();`, open: "b"},
		{name: "the frame opens another popover",
			parsed: `byId("a").showPopover();`, frame: `byId("b").showPopover();`, open: "b"},
		{name: "the frame makes a popover of the page a manual one",
			parsed: `byId("a").showPopover();`, frame: `byId("a").popover = "manual"; byId("a").showPopover();`, loaded: `byId("b").showPopover();`, open: "ab"},
		{name: "the frame closes a popover of the page",
			parsed: `byId("a").showPopover();`, frame: `byId("a").hidePopover();`, loaded: `byId("c").showPopover();`, open: "c"},
	} {
		t.Run(test.name, func(t *testing.T) {
			doc, _ := runPageWithFrames(t, `<!DOCTYPE html><body><iframe id="frame" src="child.html"></iframe><script>
function byId(id) { return document.getElementById("frame").contentDocument.getElementById(id); }
`+test.parsed+`
window.addEventListener("load", function () { `+test.loaded+` });
</script>`, map[string]string{"child.html": popovers + test.frame + `</script>`})
			var open string
			for _, id := range []string{"a", "b", "c"} {
				if frameDocument(t, doc, "frame").Root.ElementByID(id).IsPopoverOpen {
					open += id
				}
			}
			if open != test.open {
				t.Errorf("open popovers %q, want %q", open, test.open)
			}
		})
	}
}

// The top layer popovers are in while they are open: the `overlay` property,
// the style of ::backdrop and the boxes (Document::AddToTopLayer,
// ScheduleForTopLayerRemoval and RemoveFinishedTopLayerElements,
// core/dom/document.cc:8749-8883, StyleAdjuster::AdjustComputedStyle,
// core/css/resolver/style_adjuster.cc:1118, and
// core/html/resources/html.css:1984-2050 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestTopLayer(t *testing.T) {
	runChrome159Scenario(t, "top_layer",
		// getComputedStyle has nothing for the initial position.
		"position static", "position ",
	)
}

// topLayerNames is the top layer of doc: the ids of its elements, or their tag
// names.
func topLayerNames(doc *html.Document) string {
	var names []string
	for _, element := range doc.TopLayerElements() {
		name, _ := element.GetAttribute("id")
		names = append(names, cmp.Or(name, element.TagName))
	}
	return strings.Join(names, " ")
}

// A hidden popover leaves the top layer at the next style update, not in
// hidePopover(), and stays when it is shown again before that, on top
// (Document::ScheduleForTopLayerRemoval, AddToTopLayer and
// RemoveFinishedTopLayerElements, core/dom/document.cc:8749-8841 @
// feb46ee808abee961e9321277b70b55697d3f8ad). One that is removed from the
// document leaves at once (Element::RemovedFrom, core/dom/element.cc:4781-4784
// @ the same SHA). An element that is not in the top layer has no ::backdrop,
// box or not (Element::ShouldUpdateBackdropPseudoElement,
// core/dom/element.cc:10496-10507 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestTopLayer_Removal(t *testing.T) {
	for _, test := range []struct {
		name, script string
		// before and after are the top layer before and after the style update
		// that follows script.
		before, after string
	}{
		{"hidden", `a.hidePopover();`, "::backdrop a ::backdrop b", "::backdrop b"},
		{"hidden and shown again", `a.hidePopover(); a.showPopover();`, "::backdrop b ::backdrop a", "::backdrop b ::backdrop a"},
		{"hidden, shown and hidden again", `a.hidePopover(); a.showPopover(); a.hidePopover();`, "::backdrop b ::backdrop a", "::backdrop b"},
		{"removed", `a.remove();`, "::backdrop b", "::backdrop b"},
		{"hidden and removed", `a.hidePopover(); a.remove();`, "::backdrop b", "::backdrop b"},
		{"hidden with a box, and shown again", `a.style.display = "block"; a.hidePopover(); a.offsetWidth; a.showPopover();`, "::backdrop b a", "::backdrop b ::backdrop a"},
		{"hidden and its style read", `a.hidePopover(); getComputedStyle(a).overlay;`, "::backdrop b", "::backdrop b"},
	} {
		t.Run(test.name, func(t *testing.T) {
			doc := parseHTML(t, `<!DOCTYPE html><body><div popover="manual" id="a"></div><div popover="manual" id="b"></div>`)
			engine := New()
			layoutPass := setTestLayout(engine, doc)
			doc.Scripts = append(doc.Scripts, `
var a = document.getElementById("a"), b = document.getElementById("b");
a.showPopover(); b.showPopover(); a.offsetWidth;
`+test.script)
			if err := engine.Execute(doc); err != nil {
				t.Fatal(err)
			}
			if got := topLayerNames(doc); got != test.before {
				t.Errorf("before the style update: %q, want %q", got, test.before)
			}
			layoutPass()
			if got := topLayerNames(doc); got != test.after {
				t.Errorf("after the style update: %q, want %q", got, test.after)
			}
		})
	}
}

// The document of a frame ends its style updates as the page's does: a hidden
// popover leaves its top layer (PostStyleUpdateScope::Apply,
// core/css/post_style_update_scope.cc:55 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, of each Document).
func TestTopLayer_RemovalInFrame(t *testing.T) {
	doc, _ := runPageWithFrames(t, `<!DOCTYPE html><body><iframe id="frame" src="child.html"></iframe>`, map[string]string{
		"child.html": `<!DOCTYPE html><body><div popover="manual" id="a"></div><div popover="manual" id="b"></div><script>
var a = document.getElementById("a"), b = document.getElementById("b");
a.showPopover(); b.showPopover(); a.offsetWidth; a.hidePopover();
</script>`})
	if got := topLayerNames(frameDocument(t, doc, "frame")); got != "::backdrop b" {
		t.Errorf("the top layer of the frame is %q, want %q", got, "::backdrop b")
	}
}

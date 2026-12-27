package layout

import (
	"testing"

	"louis14/pkg/html"
)

// runningWidthTransition returns the transition of the width that runs on
// #box of the document owner embeds, nil when none does.
func runningWidthTransition(t *testing.T, owner *html.Node) *html.RunningTransition {
	t.Helper()
	box := elementByID(owner.NestedDocument.Root, "box")
	if box == nil {
		t.Fatal("no #box in the frame's document")
	}
	if box.ElementAnimations == nil {
		return nil
	}
	return box.ElementAnimations.Transitions["width"]
}

// A frame's style is updated once in a layout pass, at the size the page's
// finished layout gives the frame, whatever sizes that layout tried on the
// way: LocalFrameView::UpdateStyleAndLayoutIfNeededRecursive updates the
// style and layout of a view's own document first and those of its child
// frames then (core/frame/local_frame_view.cc:3687-3750 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :3340-3403 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). So a viewport-relative length
// with a transition starts one only when the frame's final size changes, from
// its value at the old size to its value at the new one.
func TestLayoutNestedDocument_TransitionsFromFinalSizeToFinalSize(t *testing.T) {
	const child = `<!DOCTYPE html><style>#box { width: 50vw; transition: width 1s }</style><div id="box"></div>`
	for _, tc := range []struct{ name, container, frame string }{
		{"flex item", "display: flex", "flex: 1"},
		{"grid item", "display: grid", "width: 100%"},
		{"percentage", "", "width: 100%"},
		{"out of flow", "position: relative; height: 100px", "position: absolute; width: 100%"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			owner, pass := loadFramePage(t, `<!DOCTYPE html><body style="margin: 0">
<div style="`+tc.container+`"><iframe id="frame" src="child.html" style="border: 0; height: 100px; `+tc.frame+`"></iframe></div>`, child)
			if transition := runningWidthTransition(t, owner); transition != nil {
				t.Errorf("the frame's first style started a transition from %s to %s", transition.From, transition.To)
			}
			pass()
			if transition := runningWidthTransition(t, owner); transition != nil {
				t.Errorf("a second pass at the same size started a transition from %s to %s", transition.From, transition.To)
			}
			owner.Parent.Attributes["style"] += "; width: 400px"
			pass()
			transition := runningWidthTransition(t, owner)
			if transition == nil {
				t.Fatal("the new size of the frame started no transition")
			}
			if transition.From != "400px" || transition.To != "200px" {
				t.Errorf("the new size of the frame started a transition from %s to %s, want from 400px to 200px", transition.From, transition.To)
			}
		})
	}
}

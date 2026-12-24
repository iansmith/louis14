package layout

import (
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/html"
)

// The style phase makes the scheduled user-agent shadow trees first, as
// Document::UpdateStyleAndLayoutTreeForThisDocument does
// (ProcessScheduledShadowTreeCreationsNow, core/dom/document.cc:2616 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): before it assigns slots
// (:2654-2657), so a slot of such a tree takes the host's children in the
// same pass, and before it brings the <use> elements up to date (:2710), so
// one in such a tree has its instance in the same pass.
func TestStylePhaseMakesScheduledShadowTreesFirst(t *testing.T) {
	doc := parseShadowPage(t, `<ul id=host><li id=light>a</li></ul>`)
	host := doc.Root.ElementByID("host")
	light := doc.Root.ElementByID("light")
	var root *html.ShadowRoot
	doc.ScheduleShadowTreeCreation(host, func(d *html.Document, element *html.Node) {
		root = d.EnsureUserAgentShadowRoot(element, html.SlotAssignmentModeNamed)
		nodes, err := html.ParseFragment(`<slot id="slot"></slot><svg><rect id="r"/><use id="u" href="#r"/></svg>`)
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range nodes {
			root.RootNode().AddChild(n)
		}
	})

	styles := computeDocumentStyles(doc, 800, 600, nil, nil, css.ApplyStylesToDocumentWithFontSelector)

	if root == nil {
		t.Fatal("the style phase did not make the scheduled shadow tree")
	}
	slot := root.GetElementByID("slot")
	if got := light.AssignedSlot(); got == nil || got != slot {
		t.Errorf("the host's child is assigned to %v, want the slot of the user-agent shadow tree", got)
	}
	if styles[slot] == nil {
		t.Error("the slot of the user-agent shadow tree has no style")
	}
	if styles[light] == nil {
		t.Error("the host's child, assigned to the slot, has no style")
	}
	if instance := root.GetElementByID("u").InstanceRoot(); instance == nil || styles[instance] == nil {
		t.Error("the <use> of the user-agent shadow tree has no styled instance")
	}
}

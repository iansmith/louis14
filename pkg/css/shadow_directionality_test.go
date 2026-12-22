package css

import "testing"

// An element with no valid dir takes the directionality of its parent node,
// and the child of a shadow root that of the host (Element::
// ParentDirectionality, core/dom/element.cc:6260-6271); a slot found by
// dir=auto gives the host's, and a slot with dir=auto looks in its assigned
// nodes (Element::ResolveAutoDirectionality, :6416-6507, both @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestDirectionalityAcrossTheShadowBoundary(t *testing.T) {
	const rules = `<style>
		#t { color: red }
		#t:dir(rtl) { color: green }
		#t:dir(ltr) { color: blue }
	</style>`
	for _, c := range []struct {
		name, page, shadow, want string
	}{
		{"the host is in a dir=rtl subtree",
			`<section dir=rtl><div id=host></div></section>`,
			`<p><b id=t>x</b></p>`, "green"},
		{"the host has dir=rtl",
			`<div id=host dir=rtl></div>`,
			`<b id=t>x</b>`, "green"},
		{"a dir in the shadow tree wins over the host's",
			`<div id=host dir=rtl></div>`,
			`<p dir=ltr><b id=t>x</b></p>`, "blue"},
		{"the host's dir=auto is not resolved from the shadow tree's text",
			`<div id=host dir=auto>ש</div>`,
			`abc<b id=t>x</b>`, "green"},
		{"dir=auto that finds a slot takes the host's directionality",
			`<div id=host dir=rtl>abc</div>`,
			`<p id=t dir=auto><slot></slot>abc</p>`, "green"},
		{"dir=auto takes text before a slot",
			`<div id=host dir=rtl></div>`,
			`<p id=t dir=auto>abc<slot></slot></p>`, "blue"},
		{"a slot with dir=auto looks in its assigned nodes",
			`<div id=host>ש</div>`,
			`<slot id=t dir=auto></slot>`, "green"},
		{"a slot with dir=auto looks in the elements assigned to it",
			`<div id=host><i dir=ltr>a</i><i>ש</i></div>`,
			`<slot id=t dir=auto>abc</slot>`, "green"},
		{"a slot with dir=auto and no assigned node looks in its fallback",
			`<div id=host dir=rtl></div>`,
			`<slot id=t dir=auto>abc</slot>`, "blue"},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := styleShadowPage(t, c.page, [2]string{"host", rules + c.shadow})
			s.want("t", "color", c.want)
		})
	}
	t.Run("a slotted element takes its parent's, not the slot's", func(t *testing.T) {
		s := styleShadowPage(t, `<style>#light:dir(ltr) { color: green }</style><div id=host><b id=light>x</b></div>`,
			[2]string{"host", `<p dir=rtl><slot></slot></p>`})
		s.want("light", "color", "green")
	})
}

package js

import "testing"

// A computed style declaration is live: reading a value first brings style
// up to date, and layout too for a layout-dependent property
// (CSSComputedStyleDeclaration::GetPropertyCSSValue →
// UpdateStyleAndLayoutTreeIfNeeded and UpdateStyleAndLayoutIfNeeded,
// core/css/css_computed_style_declaration.cc:260-358 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). WPT
// css-pseudo/highlight-painting-shadows-horizontal-ref.html places each
// paragraph from the computed left and width of the one before it.
func TestComputedStyle_ReadsCurrentStyleAndLayout(t *testing.T) {
	runWithLayout(t, `<!DOCTYPE html><body style="margin:0">
<div id="a" style="position:absolute;left:10px;top:0"><div id="child" style="width:20px;height:5px"></div></div>
</body>`, `
		function expect(name, got, want) { if (got !== want) throw new Error(name + ": got " + got + ", want " + want); }
		var a = document.getElementById("a");
		var before = getComputedStyle(a);
		expect("first pass left", before.left, "10px");
		expect("first pass width", before.width, "20px");

		a.style.left = "30px";
		expect("left, declaration from before the change", before.left, "30px");
		expect("left, new declaration", getComputedStyle(a).left, "30px");
		expect("left, getPropertyValue", before.getPropertyValue("left"), "30px");

		document.getElementById("child").style.width = "70px";
		expect("width after a descendant's change", before.width, "70px");

		var added = document.createElement("div");
		added.style.cssText = "position:absolute;width:15px;color:rgb(1, 2, 3)";
		document.body.appendChild(added);
		expect("width of an element script added", getComputedStyle(added).width, "15px");
		expect("color of an element script added", getComputedStyle(added).color, "rgb(1, 2, 3)");
	`)
}

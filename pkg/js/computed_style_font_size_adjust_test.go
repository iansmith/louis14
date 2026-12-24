package js

import "testing"

// getComputedStyle reads from-font as the number it resolved to
// (ComputedStyleUtils::ValueForFontSizeAdjust, core/css/properties/
// computed_style_utils.cc:1067 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// :1109 @ feb46ee808abee961e9321277b70b55697d3f8ad), and a child inherits
// that number, not from-font.
func TestComputedStyle_FontSizeAdjustFromFont(t *testing.T) {
	runWithLayout(t, `<!DOCTYPE html><body>
<div id="p" style="font: 50px serif; font-size-adjust: from-font">x<span id="c" style="font-family: monospace">x</span></div>
</body>`, `
		function expect(name, got, want) { if (got !== want) throw new Error(name + ": got " + got + ", want " + want); }
		function adjust(id) { return getComputedStyle(document.getElementById(id)).fontSizeAdjust; }
		expect("Liberation Serif's aspect value", adjust("p"), "0.45875");
		expect("inherited", adjust("c"), "0.45875");
	`)
}

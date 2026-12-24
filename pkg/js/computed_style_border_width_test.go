package js

import "testing"

// getComputedStyle serializes a border width from the computed style: whole
// pixels, 0px for a none or hidden side, with or without a box
// (BorderTopWidth::CSSValueFromComputedStyleInternal,
// core/css/properties/longhands/longhands_custom.cc:2050-2059 @
// feb46ee808abee961e9321277b70b55697d3f8ad). A collapsed table cell reads its
// own computed width, not the half of the shared edge that layout gives it.
func TestComputedStyle_BorderWidth(t *testing.T) {
	runWithLayout(t, `<!DOCTYPE html><body style="margin:0">
<div id="frac" style="position:absolute;width:100px;height:10px;border:1.25px solid"></div>
<div id="unstyled" style="border-width:5px"></div>
<div style="display:none"><div id="hidden" style="border:1.25px solid"></div><div id="hiddenUnstyled"></div><div id="hiddenMedium" style="border-style:solid"></div></div>
<table style="border-collapse:collapse"><tr><td id="td" style="border:5px solid"></td></tr></table>
</body>`, `
		function expect(id, want) {
			var got = getComputedStyle(document.getElementById(id)).borderTopWidth;
			if (got !== want) throw new Error(id + " border-top-width: got " + got + ", want " + want);
		}
		expect("frac", "1px");
		expect("unstyled", "0px");
		expect("hidden", "1px");
		expect("hiddenUnstyled", "0px");
		expect("hiddenMedium", "3px");
		expect("td", "5px");
		var frac = document.getElementById("frac");
		if (frac.offsetWidth !== 102) throw new Error("offsetWidth of a 100px box with 1.25px borders: got " + frac.offsetWidth + ", want 102");
	`)
}

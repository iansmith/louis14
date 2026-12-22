package css

import "testing"

// dirColorRules colour #t by its directionality.
const dirColorRules = `<style>#t:dir(rtl) { color: green } #t:dir(ltr) { color: blue }</style>`

// dirColorCase is a page and the colour dirColorRules give its #t.
type dirColorCase struct{ name, page, want string }

// wantDirColor styles each page after dirColorRules and checks #t's colour.
func wantDirColor(t *testing.T, cases []dirColorCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := colorOf(t, cascadeHTML(t, dirColorRules+c.page, nil), "t"); got != c.want {
				t.Errorf("%s: color = %q, want %q", c.page, got, c.want)
			}
		})
	}
}

// An element in the auto state whose text has no strong character is ltr,
// whatever its ancestors are, and its descendants inherit that
// (HTMLElement::CalculateAndAdjustAutoDirectionality,
// core/html/html_element.cc:3690-3716 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A <bdi> with no valid dir is in
// the auto state (HTMLElement::HasDirectionAuto, :3671-3677 @ a9f50e52).
func TestDirAutoWithNoStrongCharacterIsLTR(t *testing.T) {
	wantDirColor(t, []dirColorCase{
		{"dir=auto with digits only, in rtl",
			`<div dir=rtl><p id=t dir=auto>123</p></div>`, "blue"},
		{"empty dir=auto, in rtl",
			`<div dir=rtl><p id=t dir=auto></p></div>`, "blue"},
		{"a descendant inherits the ltr of dir=auto",
			`<div dir=rtl><p dir=auto>123<b id=t></b></p></div>`, "blue"},
		{"dir=auto whose only text is behind a boundary, in rtl",
			`<div dir=rtl><p id=t dir=auto><span dir=rtl>ש</span></p></div>`, "blue"},
		{"bdi with no strong character, in rtl",
			`<div dir=rtl><bdi id=t>123</bdi></div>`, "blue"},
		{"bdi takes its first strong character",
			`<div dir=ltr><bdi id=t>ש</bdi></div>`, "green"},
		{"bdi with an invalid dir is in the auto state",
			`<div dir=ltr><bdi id=t dir=foo>ש</bdi></div>`, "green"},
		{"bdi with dir=ltr",
			`<div dir=rtl><bdi id=t dir=ltr>ש</bdi></div>`, "blue"},
	})
}

// An HTML element in the auto state gets its directionality as the direction
// presentational hint, a <bdi> with no valid dir included (StyleResolver::
// MatchPresentationalHints, core/css/resolver/style_resolver.cc:1255-1263 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); the bdi's unicode-bidi stays
// the UA sheet's isolate.
func TestDirectionAutoPresentationalHint(t *testing.T) {
	for _, c := range []struct{ name, page, direction string }{
		{"dir=auto with no strong character, in rtl",
			`<div dir=rtl><p id=t dir=auto>123</p></div>`, "ltr"},
		{"bdi takes its first strong character",
			`<div dir=ltr><bdi id=t>ש</bdi></div>`, "rtl"},
		{"bdi with no strong character, in rtl",
			`<div dir=rtl><bdi id=t>123</bdi></div>`, "ltr"},
		{"bdi with an invalid dir",
			`<div dir=ltr><bdi id=t dir=foo>ש</bdi></div>`, "rtl"},
		{"author CSS wins over the hint",
			`<style>#t { direction: ltr }</style><bdi id=t>ש</bdi>`, "ltr"},
	} {
		t.Run(c.name, func(t *testing.T) {
			style := styleByID(t, cascadeHTML(t, c.page, nil), "t")
			if got, _ := style.Get("direction"); got != c.direction {
				t.Errorf("direction = %q, want %q", got, c.direction)
			}
			if got, _ := style.Get("unicode-bidi"); got != "isolate" {
				t.Errorf("unicode-bidi = %q, want isolate", got)
			}
		})
	}
}

// Only an HTML element sets a directionality boundary: bdi, script, style
// and textarea are the HTML elements of those names, and a dir attribute
// counts on an HTML element only (include_in_traversal in
// Element::ResolveAutoDirectionality, core/dom/element.cc:6422-6442;
// HTMLElement::ElementAffectsDirectionality, core/html/html_element.cc:
// 3662-3669; both @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestDirectionalityBoundaryIsAnHTMLElement(t *testing.T) {
	wantDirColor(t, []dirColorCase{
		{"dir=auto reads the text of an SVG element with dir",
			`<div id=t dir=auto><svg><text dir=ltr>ש</text></svg>abc</div>`, "green"},
		{"dir=auto reads the text of a MathML element with dir",
			`<div id=t dir=auto><math><mtext dir=rtl>abc</mtext></math>ש</div>`, "blue"},
		{"dir=auto reads the text of an SVG style",
			`<div id=t dir=auto><svg><style>ש</style></svg>abc</div>`, "green"},
		{"dir=auto skips an HTML style",
			`<div id=t dir=auto><style>ש</style>abc</div>`, "blue"},
		{"dir on an SVG element sets no directionality",
			`<svg dir=rtl><foreignObject><b id=t>x</b></foreignObject></svg>`, "blue"},
		{"dir on a MathML element sets no directionality",
			`<math dir=rtl><mtext id=t>x</mtext></math>`, "blue"},
		{"dir on an HTML element in foreign content does",
			`<svg><foreignObject><div dir=rtl><b id=t>x</b></div></foreignObject></svg>`, "green"},
	})
}

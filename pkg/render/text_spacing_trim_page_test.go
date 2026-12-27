package render_test

import (
	"cmp"
	"image"
	"testing"

	"louis14/pkg/render"
)

// trimPage is a page of 40px text in a font with the features halt and vhal,
// with the family settings for the same font with a font-feature-settings
// descriptor, which changes nothing of these characters.
func trimPage(style, body string) string {
	return `<!DOCTYPE html><html lang=ja><meta charset=utf-8><style>
@font-face { font-family: f; src: url(../pkg/visualtest/testdata/wpt-css3/fonts/noto/cjk/NotoSansCJKjp-Regular-subset-halt.otf) }
@font-face { font-family: settings; src: url(../pkg/visualtest/testdata/wpt-css3/fonts/noto/cjk/NotoSansCJKjp-Regular-subset-halt.otf); font-feature-settings: "liga" 1 }
body { margin: 0; font: 40px/60px f }
.up { writing-mode: vertical-rl; text-orientation: upright; width: 60px; height: 300px }
.upper::first-line { text-transform: uppercase }
.caps { font-family: serif; font-variant-caps: small-caps }
div { ` + style + ` }
</style>` + body
}

// A property that makes paint draw strings instead of the shape result of layout
// (shapeResultToDraw) does not change the picture: the strings have the
// full-width punctuation halved that is halved in the result. The characters
// beside a string, in another piece, font or element, count as they do there.
func TestTextSpacingTrim_StringsAreAsTheShapeResult(t *testing.T) {
	const alternates = "font-variant-alternates: historical-forms"
	const pairs = `<div>国）（国国`
	const spans = `国）<span style="color:red">（国）</span>）国`
	const uprightPairs = `<div class=up>国）（国国`
	const besideSpan = `国（<span>（A国</span>`
	const besideTransformedSpan = `国（<span>（a国</span>`
	for _, tt := range []struct {
		name     string
		property string // makes paint draw strings
		style    string
		body     string
		stringed string // the body to draw as strings, if it is another one
		full     bool   // nothing is halved
	}{
		{name: "font-variant-alternates", property: alternates, body: pairs},
		{name: "font-language-override", property: `font-language-override: "JAN"`, body: pairs},
		{name: "a first-line text-transform", body: pairs, stringed: `<div class=upper>国）（国国`},
		{name: "a first-line text-transform, another element beside it", body: `<div>` + besideSpan, stringed: `<div class=upper>` + besideTransformedSpan},
		{name: "a face with feature settings", property: "font-family: settings", body: pairs},
		{name: "a line separator before it", property: alternates, body: `<div>国&#x2028;国）（国`},
		{name: "small caps", style: "font-family: serif", body: pairs, stringed: `<div class=caps>国）（国国`},
		{name: "small caps, drawn as strings", style: "font-family: serif", property: alternates, body: pairs, stringed: `<div class=caps>国）（国国`},
		{name: "upright small caps, drawn as strings", style: "font-variant-caps: small-caps", property: alternates, body: uprightPairs},
		// The marks are white, and below the text. A string of right-to-left
		// text has no full-width brackets mirrored (layout.ReverseAndMirrorRunes),
		// so those texts have none.
		{name: "right to left with emphasis marks", property: "text-emphasis: dot white; text-emphasis-position: under right", body: `<div><bdo dir=rtl>国、。国国`},
		{name: "a fallback font", property: alternates, style: "font-family: serif", body: `<div>ab）（国c`},
		{name: "space-all", property: alternates, style: "text-spacing-trim: space-all", body: pairs, full: true},
		{name: "palt", property: alternates, style: "font-feature-settings: 'palt'", body: pairs, full: true},
		{name: "the start of the paragraph", property: alternates, style: "text-spacing-trim: trim-start", body: `<div>（国`},
		{name: "the start of a wrapped line", property: alternates, style: "width: 140px; text-spacing-trim: space-first", body: `<div>国国国（国国国`},
		{name: "the end of a line", property: alternates, style: "width: 140px", body: `<div>国国国）国国`},
		{name: "the start and the end of a line, more text beside them", property: alternates, style: "width: 120px; text-spacing-trim: trim-start", body: `<div>国国国（国国）国国`},
		{name: "the end of a line, right to left", property: alternates, style: "width: 140px", body: `<div><bdo dir=rtl>国国国〟国国</bdo>`},
		{name: "another element beside it", property: alternates, body: `<div>` + spans},
		{name: "letter-spacing", property: alternates, style: "letter-spacing: 4px", body: pairs},
		{name: "underline", property: alternates, style: "text-decoration: underline", body: pairs},
		{name: "right to left with letter-spacing", property: alternates, style: "letter-spacing: 4px", body: `<div><bdo dir=rtl>国、。国国`},
		{name: "upright", property: alternates, body: uprightPairs},
		{name: "upright, space-all", property: alternates, style: "text-spacing-trim: space-all", body: uprightPairs, full: true},
		{name: "upright, another element beside it", property: alternates, body: `<div class=up>` + spans},
		{name: "upright, the start and the end of a line", property: alternates, style: "text-spacing-trim: trim-start", body: `<div class=up style="width: 180px; height: 120px">国国国（国国）国国`},
		{name: "upright, right to left", property: alternates, body: `<div class=up><bdo dir=rtl>国、。国国`},
		{name: "upright, a first-line text-transform, another element beside it", body: `<div class=up>` + besideSpan, stringed: `<div class="up upper">` + besideTransformedSpan},
		{name: "upright, a first-line text-transform, more characters before it than the shaper is given", style: "font-size: 20px", body: `<div class=up>ABCDEFG国）（国`, stringed: `<div class="up upper">abcdefg国）（国`},
		{name: "upright, letter-spacing", property: alternates, style: "letter-spacing: 4px", body: uprightPairs},
	} {
		t.Run(tt.name, func(t *testing.T) {
			page := func(style, body string) *image.RGBA {
				return render.RenderPage(t, trimPage(style, body), 300, 300)
			}
			want := page(tt.style, tt.body)
			spaceAll := page(tt.style+"; text-spacing-trim: space-all", tt.body)
			if full := imageDifference(want, spaceAll).Empty(); full != tt.full {
				t.Fatalf("nothing is halved in the shape result: %v, want %v", full, tt.full)
			}
			got := page(tt.style+";"+tt.property, cmp.Or(tt.stringed, tt.body))
			if diff := imageDifference(got, want); !diff.Empty() {
				t.Errorf("the pictures differ in %v: ink in %v, want it in %v", diff, inkBounds(got), inkBounds(want))
			}
		})
	}
}

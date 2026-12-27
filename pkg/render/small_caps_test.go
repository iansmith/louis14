package render_test

import (
	"image"
	"image/color"
	"slices"
	"testing"

	"louis14/pkg/render"
	"louis14/pkg/text"
)

// Tests of font-variant-caps on pages: the capitals a font has none of are
// painted as wide as layout measured them, and where Chrome 159 paints them.
// Every number is Chrome 159's, with whole-pixel letter widths and with
// fractional ones (--font-render-hinting=none), as they are here. The glyphs of
// the text are the tests of HarfBuzzShaper::ShapeSegment (pkg/text).

// smallCapsPage is a page with body in a red block of Ahem at 50px, where a small
// capital is 35px, with the declarations of style. smcp is a web font that has
// the feature smcp, and smcpOff is that font with a descriptor that turns it off,
// which font-variant-caps wins over.
func smallCapsPage(style, body string) string {
	const libertine = `src: url("../pkg/visualtest/testdata/wpt-css3/css-fonts/support/fonts/LinLibertine_Re-4.7.5.woff")`
	return `<!DOCTYPE html><meta charset="utf-8"><style>
	@font-face { font-family: smcp; ` + libertine + ` }
	@font-face { font-family: ahemSpace; src: url("Ahem.ttf"); unicode-range: U+20 }
	@font-face { font-family: smcpAToM; ` + libertine + `; unicode-range: U+61-6D }
	@font-face { font-family: smcpOff; ` + libertine + `; font-feature-settings: "smcp" 0 }
	body { margin: 0 }
	div { position: absolute; top: 0; left: 0; font: 50px/50px Ahem; color: red; font-variant-caps: small-caps; ` + style + ` }
	span { background: blue; color: transparent }
	.normal { font-variant-caps: normal; background: none; color: blue }
	.box { display: inline-block }
	.first::first-line { font-variant-caps: small-caps }
	.firstUpper::first-line { text-transform: uppercase }
</style>` + body
}

func TestSmallCaps_Painted(t *testing.T) {
	const (
		spaced  = "letter-spacing: 10px; "
		rtl     = "direction: rtl; unicode-bidi: bidi-override; "
		upright = "writing-mode: vertical-rl; text-orientation: upright; "
		// The renderer paints this and emphasized right-to-left text as strings.
		firstUpper = `<div class="firstUpper">`
	)
	red, blue := color.RGBA{R: 255, A: 255}, color.RGBA{B: 255, A: 255}
	// spans are the columns, or with rows the rows, that have pixels of color
	// among the rows, or columns, from lo to hi.
	type spans struct {
		color  color.RGBA
		rows   bool
		lo, hi int
		want   [][2]int
	}
	cols := func(c color.RGBA, lo, hi int, want ...[2]int) spans { return spans{c, false, lo, hi, want} }
	rows := func(c color.RGBA, lo, hi int, want ...[2]int) spans { return spans{c, true, lo, hi, want} }
	for _, tt := range []struct {
		name, style, body string
		want              []spans
	}{
		{"the box after the text", "", `<div>ab<span>X</span></div>`, []spans{cols(red, 0, 50, [2]int{0, 70}), cols(blue, 0, 50, [2]int{70, 120})}},
		{"on the baseline", spaced, `<div>Ab</div>`, []spans{rows(red, 0, 50, [2]int{0, 50}), rows(red, 60, 95, [2]int{12, 47})}},
		{"a line that fits", "width: 230px", `<div>abc de</div>`, []spans{cols(red, 0, 50, [2]int{0, 105}, [2]int{155, 225}), cols(red, 50, 100)}},
		{"inline-block", "", `<div><span class="box">aBc</span></div>`, []spans{cols(blue, 0, 50, [2]int{0, 120})}},
		{"all-small-caps", spaced + "font-variant-caps: all-small-caps", `<div>Ab1</div>`, []spans{cols(red, 0, 50, [2]int{0, 35}, [2]int{45, 80}, [2]int{90, 125})}},
		{"petite-caps", spaced + "font-variant-caps: petite-caps", `<div>Ab1</div>`, []spans{cols(red, 0, 50, [2]int{0, 50}, [2]int{60, 95}, [2]int{105, 155})}},
		{"unicase", spaced + "font-variant-caps: unicase", `<div>Ab1</div>`, []spans{cols(red, 0, 50, [2]int{0, 35}, [2]int{45, 95}, [2]int{105, 140})}},
		{"titling-caps", spaced + "font-variant-caps: titling-caps", `<div>Ab1</div>`, []spans{cols(red, 0, 50, [2]int{0, 50}, [2]int{60, 110}, [2]int{120, 170})}},
		{"no synthesis", spaced + "font-synthesis-small-caps: none", `<div>Ab1</div>`, []spans{cols(red, 0, 50, [2]int{0, 50}, [2]int{60, 110}, [2]int{120, 170})}},
		{"a letter of two capitals", spaced, `<div>aßb</div>`, []spans{cols(red, 0, 50, [2]int{0, 35}, [2]int{45, 115}, [2]int{125, 160})}},
		{"right-to-left", spaced + rtl, `<div>Aßb</div>`, []spans{cols(red, 0, 50, [2]int{0, 35}, [2]int{45, 115}, [2]int{125, 175})}},
		{"underline", "text-decoration: underline blue; text-decoration-skip-ink: none; line-height: 80px", `<div>ab</div>`,
			[]spans{cols(blue, 0, 80, [2]int{0, 70}), rows(blue, 0, 70, [2]int{62, 63})}},
		{"underline that skips ink", "text-decoration: underline blue 8px; text-underline-offset: -4px; line-height: 80px; color: transparent; " + spaced, `<div>aB</div>`,
			[]spans{cols(blue, 0, 80, [2]int{103, 105}), rows(blue, 0, 130, [2]int{51, 59})}},
		{"upright", spaced + upright, `<div>aBß</div>`, []spans{rows(red, 0, 50, [2]int{0, 35}, [2]int{45, 95}, [2]int{105, 175}), cols(red, 0, 35, [2]int{3, 38})}},
		{"::first-line", "width: 160px; font-variant-caps: normal", `<div class="first">a bc de</div>`,
			[]spans{cols(red, 0, 50, [2]int{0, 35}, [2]int{85, 155}), cols(red, 50, 100, [2]int{0, 100})}},

		{"caps of one box", "", `<div>a<span class="normal">a</span></div>`, []spans{cols(red, 0, 50, [2]int{0, 35}), cols(blue, 0, 50, [2]int{35, 85})}},
		// The line has room for the letters of the fallback font at 35px, not at 50px.
		{"line of a small font", "font-family: ahemSpace, Liberation Serif; line-height: normal; background: blue; color: transparent", `<div>ab</div>`, []spans{rows(blue, 0, 40, [2]int{0, 50})}},

		// A font that has the feature, and the font after it that does not.
		{"font with smcp", "font-family: smcp", `<div><span class="box">Abcdefg</span></div>`, []spans{cols(blue, 0, 50, [2]int{0, 186})}},
		{"fallback without smcp", "font-family: smcpAToM, Ahem", `<div><span>ef</span>no</div>`, []spans{cols(blue, 0, 50, [2]int{0, 46}), cols(red, 0, 50, [2]int{46, 116})}},
		{"smcp turned off", `font-family: smcp; font-feature-settings: "smcp" 0`, `<div><span class="box">Abcdefg</span></div>`, []spans{cols(blue, 0, 50, [2]int{0, 169})}},
		{"smcp 0 in @font-face", "font-family: smcpOff", `<div><span class="box">Abcdefg</span></div>`, []spans{cols(blue, 0, 50, [2]int{0, 186})}},

		{"strings", spaced + "font-variant-caps: all-small-caps", firstUpper + `Abc<span>X</span></div>`, []spans{cols(red, 0, 50, [2]int{0, 35}, [2]int{45, 80}, [2]int{90, 125}), rows(red, 0, 35, [2]int{12, 47}), cols(blue, 0, 50, [2]int{135, 180})}},
		{"strings, two capitals", spaced + rtl + "text-emphasis: 'X' lime; line-height: 150px", `<div>Aßb</div>`, []spans{cols(red, 0, 150, [2]int{0, 35}, [2]int{45, 115}, [2]int{125, 175})}},
		{"strings, upright", spaced + upright + "font-variant-caps: all-small-caps", firstUpper + `aBc</div>`, []spans{rows(red, 0, 50, [2]int{0, 35}, [2]int{45, 80}, [2]int{90, 125}), cols(red, 0, 35, [2]int{3, 38})}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			img := render.RenderPage(t, smallCapsPage(tt.style, tt.body), 400, 200)
			for _, s := range tt.want {
				along := "columns"
				if s.rows {
					along = "rows"
				}
				if got := colorSpans(img, s.color, s.rows, s.lo, s.hi); !slices.Equal(got, s.want) {
					t.Errorf("%v is in the %s %v of %d to %d, want %v", s.color, along, got, s.lo, s.hi, s.want)
				}
			}
		})
	}
}

// Text that is painted as strings has the glyphs and places of text that is
// painted from its shape result. Chrome 159 paints the two pages of each row alike.
func TestSmallCaps_PaintedAsStrings(t *testing.T) {
	const emphasized = "direction: rtl; unicode-bidi: bidi-override; line-height: 150px; text-emphasis: "
	for _, tt := range []struct{ name, style, text string }{
		{"synthesized", "", "Aßb"},
		{"font with smcp", "font-family: smcp", "Aßbc"},
		{"smcp turned off", `font-family: smcp; font-feature-settings: "smcp" 0`, "Aßbc"},
		{"smcp 0 in @font-face", "font-family: smcpOff", "Aßbc"},
		{"fallback without smcp", "font-family: smcpAToM, Ahem", "abno"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			page := func(mark string) *image.RGBA {
				return render.RenderPage(t, smallCapsPage(emphasized+mark+"; "+tt.style, "<div>"+tt.text+"</div>"), 400, 200)
			}
			got, want := page("'X' transparent"), page("none")
			if diff := imageDifference(got, want); !diff.Empty() {
				t.Errorf("the text is in %v, want it as in %v: they differ in %v", inkBounds(got), inkBounds(want), diff)
			}
		})
	}
}

// The two kinds of vertical text: a letter lies on its side, or stands up.
const (
	sidewaysText = "writing-mode: vertical-rl; "
	uprightText  = sidewaysText + "text-orientation: upright; "
)

// emphasisMarkPage is a page with mark over the 1 and the 2 of a text of small
// caps, with font and the declarations after it.
func emphasisMarkPage(font, mark string) string {
	return `<!DOCTYPE html><meta charset="utf-8"><style>
	@font-face { font-family: half; src: url("Ahem.ttf"); size-adjust: 50% }
	@font-face { font-family: spaces; src: url("LiberationSerif-Regular.ttf"); unicode-range: U+20 }
	body { margin: 0 }
	div { position: absolute; top: 0; left: 0; font: ` + font + `; color: transparent;
		font-variant-caps: small-caps; text-emphasis: '` + mark + `' black }
</style><div>1 2</div>`
}

// The marks of emphasized text are shaped with the font of the text, small caps
// included, and are as large as all marks (FontFallbackList::
// GetOrCreateEmphasisMarkShape, font_fallback_list.cc:286-300, and
// ShapeResult::EmphasisMarkGlyphData, shape_result.cc:1081-1093 @
// feb46ee808abee961e9321277b70b55697d3f8ad). want is the size of what Chrome 159
// paints, from the mark at 40px over the 1 to the one over the 2. The É of Ahem is
// a square without its lowest fifth, the other characters are whole squares. The
// face's size-adjust makes the text smaller and not its marks.
func TestSmallCaps_EmphasisMark(t *testing.T) {
	for _, tt := range []struct {
		name, style, mark string
		want              image.Point
	}{
		{"horizontal", "", "é", image.Pt(200, 32)},
		{"a letter of two capitals", "", "ß", image.Pt(200, 40)},
		{"upright", uprightText, "é", image.Pt(40, 192)},
		{"sideways", sidewaysText, "é", image.Pt(32, 200)},
		{"size-adjust, a small capital", "font-family: half; ", "a", image.Pt(120, 40)},
		{"size-adjust, no small capital", "font-family: half; ", "1", image.Pt(120, 40)},
		{"size-adjust, upright", "font-family: half; " + uprightText, "1", image.Pt(40, 120)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			img := render.RenderPage(t, emphasisMarkPage("80px/200px Ahem; "+tt.style, tt.mark), 400, 300)
			if got := pixelBounds(img, func(c color.RGBA) bool { return c.R < 128 }); got.Size() != tt.want {
				t.Errorf("the marks are %v large, want %v", got.Size(), tt.want)
			}
		})
	}
}

// The marks are placed, and the line given room for them, with the ascent and the
// descent of the font they are drawn in (Font::EmphasisMarkAscent and
// EmphasisMarkDescent, platform/fonts/font.cc:334-348 @
// feb46ee808abee961e9321277b70b55697d3f8ad), which the face's size-adjust does not
// make smaller and which need not be the primary font of the text. The rectangles
// are where Chrome 159 paints the marks and the line's box.
func TestSmallCaps_EmphasisMarkMetrics(t *testing.T) {
	const otherPrimaryFont = "font-family: spaces, Ahem; " // the marks are in Ahem
	for _, tt := range []struct {
		style      string
		marks, box image.Rectangle
	}{
		{"", image.Rect(0, 0, 120, 40), image.Rect(0, 0, 120, 100)},
		{"text-emphasis-position: under left; ", image.Rect(0, 60, 120, 100), image.Rect(0, 0, 120, 100)},
		{sidewaysText, image.Rect(60, 0, 100, 120), image.Rect(0, 0, 100, 120)},
		{sidewaysText + "text-emphasis-position: under left; ", image.Rect(0, 0, 40, 120), image.Rect(0, 0, 100, 120)},
		{uprightText, image.Rect(60, 0, 100, 120), image.Rect(0, 0, 100, 120)},
		{sidewaysText + otherPrimaryFont, image.Rect(80, 20, 120, 160), image.Rect(0, 0, 120, 180)},
		{uprightText + otherPrimaryFont, image.Rect(80, 20, 120, 228), image.Rect(0, 0, 120, 248)},
	} {
		img := render.RenderPage(t, emphasisMarkPage("80px/80px half; background: yellow; "+tt.style, "1"), 400, 300)
		if got := pixelBounds(img, func(c color.RGBA) bool { return c.R < 128 }); got != tt.marks {
			t.Errorf("%q: the marks are at %v, want %v", tt.style, got, tt.marks)
		}
		if got := inkBounds(img); got != tt.box {
			t.Errorf("%q: the line's box is %v, want %v", tt.style, got, tt.box)
		}
	}
}

// The marks of text of an odd size are half of it, rounded up (lroundf in
// SimpleFontData::CreateScaledFontData, simple_font_data.cc:311-319 @
// feb46ee808abee961e9321277b70b55697d3f8ad), and centered on their characters.
// want is where along the line Chrome 159 paints them. With fractional widths it
// has the upright ones at 5 and 39, louis14 a pixel before: it does not center the
// ink of an upright mark, in small caps or not, on its character yet (LOU-1270).
func TestSmallCaps_EmphasisMarkOfOddSize(t *testing.T) {
	for _, tt := range []struct {
		name, style string
		subpixel    bool
		want        [][2]int
	}{
		{"horizontal", "", true, [][2]int{{4, 13}, {38, 47}}},
		{"horizontal, whole pixels", "", false, [][2]int{{4, 13}, {38, 47}}},
		{"sideways", sidewaysText, true, [][2]int{{4, 13}, {38, 47}}},
		{"sideways, whole pixels", sidewaysText, false, [][2]int{{4, 13}, {38, 47}}},
		{"upright, whole pixels", uprightText, false, [][2]int{{4, 13}, {38, 47}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Cleanup(text.SetSubpixelPositioning(tt.subpixel))
			img := render.RenderPage(t, emphasisMarkPage("17px/60px Ahem; "+tt.style, "a"), 100, 100)
			if got := colorSpans(img, color.RGBA{A: 255}, tt.style != "", 0, 100); !slices.Equal(got, tt.want) {
				t.Errorf("the marks are at %v along the line, want %v", got, tt.want)
			}
		})
	}
}

// A tab goes to the stop that it goes to without small caps: the stops are apart
// by the space of the block's font (Font::TabWidthInternal, platform/fonts/
// font.cc:365-379 @ feb46ee808abee961e9321277b70b55697d3f8ad), also where a space
// of the text is a small capital. The X after the tab is painted from its shape
// result, and as a string where ::first-line changes it. want is where along the
// line Chrome 159 paints it, with fractional letter widths and with whole ones.
func TestSmallCaps_TabStops(t *testing.T) {
	for _, caps := range []string{"normal", "small-caps", "all-small-caps", "all-petite-caps", "unicase"} {
		for _, mode := range []string{"", sidewaysText, uprightText} {
			for _, class := range []string{"", "firstUpper"} {
				page := `<!DOCTYPE html><style>
	body { margin: 0 }
	div { position: absolute; top: 0; left: 0; font: 17px/20px "Liberation Serif"; white-space: pre; color: transparent;
		font-variant-caps: ` + caps + "; " + mode + `}
	.firstUpper::first-line { text-transform: uppercase }
	span { font: 20px/20px Ahem; color: blue }
</style><div class="` + class + `">a&#9;<span>X</span></div>`
				for subpixel, start := range map[bool]int{true: 34, false: 32} {
					restore := text.SetSubpixelPositioning(subpixel)
					img := render.RenderPage(t, page, 100, 100)
					restore()
					want := [][2]int{{start, start + 20}}
					if got := colorSpans(img, color.RGBA{B: 255, A: 255}, mode != "", 0, 100); !slices.Equal(got, want) {
						t.Errorf("%s, %q, class %q, subpixel positioning %v: the X is at %v along the line, want %v", caps, mode, class, subpixel, got, want)
					}
				}
			}
		}
	}
}

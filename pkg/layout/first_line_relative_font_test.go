package layout

import (
	"math"
	"strings"
	"testing"
)

// An element on the first line is resolved again with its parent's first-line
// style as the inheritance parent (blink::LayoutObject::
// FirstLineStyleWithoutFallback, core/layout/layout_object.cc:4856-4948 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :4320-4415 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so a relative font-size or
// font-weight of its own computes against that. All values are Chrome 159's.

// fontSizeTolerance allows for computed sizes being written with six
// significant digits.
const fontSizeTolerance = 0.001

// layoutFirstLinePage lays out body in a page whose text is 16px, under sheet.
func layoutFirstLinePage(t *testing.T, sheet, body string) *Box {
	t.Helper()
	return layoutRootTestHTML(t, `<!DOCTYPE html><style>body { font: 16px/1.25 serif; } `+sheet+`</style>`+body)
}

// firstLineTexts lays out body below a 16px paragraph style and returns the
// boxes of the texts that say what, in document order.
func firstLineTexts(t *testing.T, sheet, body, what string) []*Box {
	t.Helper()
	root := layoutFirstLinePage(t, sheet, body)
	var found []*Box
	for _, b := range collectTextBoxes(root, nil) {
		if strings.TrimSpace(b.Text) == what {
			found = append(found, b)
		}
	}
	if len(found) == 0 {
		t.Fatalf("no text box %q in %s", what, body)
	}
	return found
}

func TestFirstLineStyle_RelativeFontSize(t *testing.T) {
	const at40 = "p::first-line { font-size: 40px; }"
	for _, tc := range []struct {
		name, sheet, body string
		want              float64
	}{
		{"sup", at40, `<p><sup>X</sup></p>`, 40 / 1.2},
		{"sub", at40, `<p><sub>X</sub></p>`, 40 / 1.2},
		{"small", at40, `<p><small>X</small></p>`, 40 / 1.2},
		{"big", at40, `<p><big>X</big></p>`, 48},
		{"smaller", at40, `<p><span style="font-size: smaller">X</span></p>`, 40 / 1.2},
		{"larger", at40, `<p><span style="font-size: larger">X</span></p>`, 48},
		{"em", at40, `<p><span style="font-size: 0.5em">X</span></p>`, 20},
		{"percentage", at40, `<p><span style="font-size: 50%">X</span></p>`, 20},
		{"calc", at40, `<p><span style="font-size: calc(1em - 2px)">X</span></p>`, 38},
		{"font shorthand", at40, `<p><span style="font: italic smaller serif">X</span></p>`, 40 / 1.2},
		{"text of a small", at40, `<p><small><b>X</b></small></p>`, 40 / 1.2},
		{"nested small and sup", at40, `<p><small><sup>X</sup></small></p>`, 40 / 1.2 / 1.2},
		{"inside an absolute size", at40, `<p><span style="font-size: 20px"><small>X</small></span></p>`, 20 / 1.2},
		{"inherited from an absolute size", at40, `<p><span style="font-size: 20px"><b>X</b></span></p>`, 20},
		{"inherit", at40, `<p><small style="font-size: inherit">X</small></p>`, 40},
		{"unset", at40, `<p><small style="font-size: unset">X</small></p>`, 40},
		{"initial", at40, `<p><small style="font-size: initial">X</small></p>`, 16},
		{"rem", at40, `<p><span style="font-size: 2rem">X</span></p>`, 32},
		{"px", at40, `<p><span style="font-size: 10px">X</span></p>`, 10},
		{"keyword", at40, `<p><span style="font-size: medium">X</span></p>`, 16},
		{"undeclared", at40, `<p><span>X</span></p>`, 40},
		{"presentational size", at40, `<p><font size="5">X</font></p>`, 24},
		{"::first-line in em", "p::first-line { font-size: 2em; }", `<p><small>X</small></p>`, 32 / 1.2},
		{"::first-line without a size", "p::first-line { color: red; }", `<p><small>X</small></p>`, 16 / 1.2},
		// A keyword below a change of the generic family is fetched from the
		// table again (FontBuilder::CheckForGenericFamilyChange).
		{"monospace under a keyword", "p::first-line { font-size: x-large; }", `<p><code>X</code></p>`, 20},
		{"monospace under a length", at40, `<p><code>X</code></p>`, 40},
		{"display: contents parent", at40, `<p><span style="display: contents; font-size: 30px"><small>X</small></span></p>`, 40 / 1.2},
		// Blink wraps such text in an anonymous inline, which takes no
		// ::first-line style.
		{"text of display: contents", at40, `<p><span style="display: contents; font-size: 0.5em">X</span></p>`, 8},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := firstLineTexts(t, tc.sheet, tc.body, "X")[0].Style.GetFontSize()
			if math.Abs(got-tc.want) > fontSizeTolerance {
				t.Errorf("font-size = %v, want %v", got, tc.want)
			}
		})
	}
}

// font-weight: bolder and lighter are relative too.
func TestFirstLineStyle_RelativeFontWeight(t *testing.T) {
	for _, tc := range []struct {
		firstLine, body string
		want            float64
	}{
		{"bold", `<p><span style="font-weight: bolder">X</span></p>`, 900},
		{"bold", `<p><span style="font-weight: lighter">X</span></p>`, 400},
		{"900", `<p><span style="font-weight: lighter">X</span></p>`, 700},
		{"100", `<p><span style="font-weight: bolder">X</span></p>`, 400},
		{"bold", `<p><span style="font-weight: normal">X</span></p>`, 400},
		{"bold", `<p><span>X</span></p>`, 700},
		{"bold", `<p><span style="font-weight: bolder"><i style="font-weight: lighter">X</i></span></p>`, 700},
	} {
		t.Run(tc.firstLine+" "+tc.body, func(t *testing.T) {
			box := firstLineTexts(t, "p::first-line { font-weight: "+tc.firstLine+"; }", tc.body, "X")[0]
			if got := box.Style.GetFontSelectionRequest().Weight.Float64(); got != tc.want {
				t.Errorf("font-weight = %v, want %v", got, tc.want)
			}
		})
	}
}

// A pseudo-element keeps the weight it declares, and otherwise inherits its
// parent's on the line. Nothing from the block up sets a weight, so the
// ::first-line style has none; the body font of layoutFirstLinePage would.
func TestFirstLineStyle_PseudoElementFontWeight(t *testing.T) {
	for _, tc := range []struct {
		name, sheet, body string
		want              float64
	}{
		{"::before below a declared weight", `span::before { content: "X"; font-weight: normal; }`,
			`<p><span style="font-weight: 900">Y</span></p>`, 400},
		{"::before in a b", `b::before { content: "X"; font-weight: normal; }`, `<p><b>Y</b></p>`, 400},
		{"::first-letter in a b", `p::first-letter { font-weight: normal; }`, `<p><b>X y</b></p>`, 400},
		{"::before without a weight", `span::before { content: "X"; }`,
			`<p><span style="font-weight: 900">Y</span></p>`, 900},
		{"::before below a bold first line", `p::first-line { font-weight: bold; } span::before { content: "X"; }`,
			`<p><span>Y</span></p>`, 700},
		{"::first-letter without a weight", `p::first-letter { color: blue; }`, `<p><b>X y</b></p>`, 700},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := layoutRootTestHTML(t, `<!DOCTYPE html><style>p::first-line { color: red; } `+tc.sheet+`</style>`+tc.body)
			box := findTextBox(root, "X")
			if box == nil {
				t.Fatalf("no text box X in %s", tc.body)
			}
			if got := box.Style.GetFontSelectionRequest().Weight.Float64(); got != tc.want {
				t.Errorf("font-weight = %v, want %v", got, tc.want)
			}
		})
	}
}

// The element keeps its normal size on the next line, and its em lengths
// follow the size it has on each.
func TestFirstLineStyle_RelativeFontSizeAcrossLines(t *testing.T) {
	texts := firstLineTexts(t, "p::first-line { font-size: 40px; }",
		`<p style="width: 100px"><small style="letter-spacing: 0.5em">mmmm mmmm mmmm</small></p>`, "mmmm")
	if len(texts) < 2 {
		t.Fatalf("got %d lines, want more than one", len(texts))
	}
	for i, want := range []float64{40 / 1.2, 16 / 1.2} {
		style := texts[i].Style
		if got := style.GetFontSize(); math.Abs(got-want) > fontSizeTolerance {
			t.Errorf("line %d: font-size = %v, want %v", i+1, got, want)
		}
		if got := style.GetLetterSpacing(); math.Abs(got-want/2) > fontSizeTolerance {
			t.Errorf("line %d: letter-spacing = %v, want %v", i+1, got, want/2)
		}
	}
}

// The line breaker measures the first line with the sizes it is painted with.
// Chrome 159 puts `XX <small>XX XX` on the first line of a 330px block in Ahem
// at 40px, and `XXX <big>XXX</big>` on that of the second.
func TestFirstLineStyle_RelativeFontSizeBreaks(t *testing.T) {
	const page = `<!DOCTYPE html><style>p { font: 16px/1.25 Ahem; width: 330px; } p::first-line { font-size: 40px; }</style>` +
		`<p id=t>XX <small>XX XX XX XX</small> XX</p><p id=r>XXX <big>XXX</big> XXX XXX</p>`
	small, big := layoutWithFontFace(t, `@font-face { font-family: Ahem; src: url(Ahem.ttf); }`, "Ahem", page)
	for _, tc := range []struct {
		p    *Box
		want string
	}{{small, "XX XX XX"}, {big, "XXX XXX"}} {
		// The first line ends where the text starts again further left.
		var first strings.Builder
		end := 0.0
		for _, b := range collectTextBoxes(tc.p, nil) {
			if b.X < end {
				break
			}
			first.WriteString(b.Text)
			end = b.X + b.Width
		}
		if got := strings.Join(strings.Fields(first.String()), " "); got != tc.want {
			t.Errorf("first line = %q, want %q", got, tc.want)
		}
	}
}

// An element's own em or percentage line-height is of the font it has on the
// first line; the one the block's first line inherits stays the computed
// length. Chrome 159 gives these heights to the block of the two lines.
func TestFirstLineStyle_LineHeightOfRelativeFont(t *testing.T) {
	const sheet = `p { margin: 0; } p::first-line { font-size: 40px; } ` +
		`.em::before { content: "X"; font-size: 2em; line-height: 2em; } .lh::before { content: "X"; line-height: 2em; }`
	for _, tc := range []struct {
		body string
		want float64
	}{
		{`<p id=p><span style="line-height: 2em">X</span><br>X</p>`, 80 + 20},
		{`<p id=p><span style="line-height: 200%">X</span><br>X</p>`, 80 + 20},
		{`<p id=p style="line-height: 2em"><span>X</span><br>X</p>`, 32 + 32},
		{`<p id=p style="line-height: 200%"><span>X</span><br>X</p>`, 32 + 32},
		{`<p id=p><span class=em></span><br>X</p>`, 160 + 20},
		{`<p id=p><span class=lh></span><br>X</p>`, 80 + 20},
	} {
		root := layoutFirstLinePage(t, sheet, tc.body)
		if got := findBoxByID(root, "p").Height; got != tc.want {
			t.Errorf("%s: height = %v, want %v", tc.body, got, tc.want)
		}
	}
}

// Without a line-height anywhere above, the ::first-line style has none, and a
// pseudo-element's own em line-height must still compute on the line.
func TestFirstLineStyle_PseudoElementLineHeight(t *testing.T) {
	box := onlyTextBox(t, `<!DOCTYPE html><style>p::first-line { font-size: 40px; } `+
		`span::before { content: "X"; font-size: 2em; line-height: 2em; }</style><p><span></span></p>`)
	if got := box.Style.GetLineHeight(); got != 160 {
		t.Errorf("line-height = %v, want 160", got)
	}
}

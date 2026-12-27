package layout

import (
	"slices"
	"testing"

	"louis14/pkg/css"
)

// effectiveDecorations returns the decorations b paints: its per-fragment
// override, else its style's.
func effectiveDecorations(b *Box) []css.AppliedTextDecoration {
	if b.AppliedTextDecorations != nil {
		return b.AppliedTextDecorations
	}
	return b.Style.GetAppliedTextDecorations()
}

// Every fragment of a decorating box on a line is stamped from the box's
// whole extent on that line: the first fragment is its inline-start edge,
// the last its inline-end edge, and each carries the full width. The
// extent is gathered over the line before any fragment is stamped, as
// Blink resolves a fragment's insets from the decorated run around it
// (TextDecorationInfo::ComputeDecoratedRunMetrics and
// ResolveDecorationInsets, core/paint/text_decoration_info.cc:298-332,
// 514-578 @ 63d5917cdfd02239b178d242f23a04cdb751de11).
func TestDecoratingBoxStampsEveryFragmentFromTheWholeLine(t *testing.T) {
	fl := layoutFallbackHTML(t, `<!DOCTYPE html><body style="margin:0"><div style="font:10px/1 Ahem; width:400px">x <u style="text-decoration-inset:2px">aa<sup>b</sup>cc</u> y</div></body>`, nil)
	var boxes []*Box
	for _, b := range collectTextBoxes(fl.root, nil) {
		if b.Style != nil && len(b.Style.GetAppliedTextDecorations()) > 0 {
			boxes = append(boxes, b)
		}
	}
	if len(boxes) != 3 {
		t.Fatalf("got %d decorated text fragments, want 3 (aa, b, cc)", len(boxes))
	}
	start := boxes[0].X
	end := boxes[2].X + boxes[2].Width
	for i, b := range boxes {
		tds := effectiveDecorations(b)
		td := tds[len(tds)-1]
		want := td
		want.HasDecoratingBox = true
		want.DecoratingBoxOffsetX = start - b.X
		want.DecoratingBoxWidth = end - start
		want.IsFirstFragment, want.IsLastFragment = i == 0, i == 2
		want.JoinedAtLeft, want.JoinedAtRight = i > 0, i < 2
		if td != want {
			t.Errorf("fragment %d %q:\n got %+v\nwant %+v", i, b.Text, td, want)
		}
	}
}

// A zero-width text fragment, such as the collapsed space after </u>, is
// not an edge of a decorating box: the fragment before it is the box's last.
// Blink lets zero-sized fragments continue a decorated run without ending
// it, and finds a run's edges only among fragments with inline size
// (ContinuesDecoratedRun and HasSameDecorationAtIndexOnLine,
// core/paint/text_decoration_info.cc:67-97 @
// 63d5917cdfd02239b178d242f23a04cdb751de11).
func TestZeroWidthFragmentIsNotADecoratingBoxEdge(t *testing.T) {
	fl := layoutFallbackHTML(t, `<!DOCTYPE html><body style="margin:0"><div style="font:10px/1 Ahem; width:400px; text-decoration:overline; text-decoration-inset:-5px">
  <u style="padding:0 10px">aa</u>
</div></body>`, nil)
	var aa *Box
	for _, b := range collectTextBoxes(fl.root, nil) {
		if b.Text == "aa" {
			aa = b
		}
	}
	if aa == nil {
		t.Fatal("no text box for aa")
	}
	td := effectiveDecorations(aa)[0] // the block's overline
	if !td.IsFirstFragment || !td.IsLastFragment {
		t.Errorf("aa: first=%v last=%v, want both true", td.IsFirstFragment, td.IsLastFragment)
	}
	if td.HasDecoratingBox && (td.DecoratingBoxOffsetX != 0 || td.DecoratingBoxWidth != aa.Width) {
		t.Errorf("aa: decorating box offset %v width %v, want 0 %v", td.DecoratingBoxOffsetX, td.DecoratingBoxWidth, aa.Width)
	}
}

// A fragment is joined to its neighbour only where the neighbour starts at
// its end: padding between two fragments of a decorating box leaves both
// sides of the gap unjoined. The rule is the same whether the decorating box
// is an inline box or the block.
func TestDecoratingBoxFragmentsJoinOnlyWhereTheyTouch(t *testing.T) {
	for _, tc := range []struct{ name, html string }{
		{"inline <u>", `<div style="font:10px/1 Ahem; width:400px"><u>aa<span style="padding-left:10px">b</span>cc</u></div>`},
		{"block underline", `<div style="font:10px/1 Ahem; width:400px; text-decoration:underline">aa<span style="padding-left:10px">b</span>cc</div>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fl := layoutFallbackHTML(t, `<!DOCTYPE html><body style="margin:0">`+tc.html+`</body>`, nil)
			want := map[string][2]bool{"aa": {false, false}, "b": {false, true}, "cc": {true, false}}
			seen := 0
			for _, b := range collectTextBoxes(fl.root, nil) {
				w, ok := want[b.Text]
				if !ok {
					continue
				}
				seen++
				td := effectiveDecorations(b)[0] // each case applies one decoration
				if td.JoinedAtLeft != w[0] || td.JoinedAtRight != w[1] {
					t.Errorf("%q: joined left=%v right=%v, want %v %v", b.Text, td.JoinedAtLeft, td.JoinedAtRight, w[0], w[1])
				}
			}
			if seen != 3 {
				t.Fatalf("found %d of the 3 fragments aa, b, cc", seen)
			}
		})
	}
}

// An underline paints at its decorating box's position, not at the
// fragment's: a fragment that vertical-align moves off the decorating box's
// baseline is stamped with the offset back to it, per decoration, and the
// decorating box of a block's decoration sits on the line's baseline.
// Blink takes the offset from the decorating box's content offset
// (TextDecorationInfo::OffsetFromDecoratingBox,
// core/paint/text_decoration_info.cc:325-335; an inline box,
// InlinePaintContext::SyncDecoratingBox's PushDecoratingBox,
// core/paint/inline_paint_context.cc:234-253; a block container,
// InlinePaintContext::SetLineBox, :318-350 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFragmentIsStampedWithItsOffsetFromTheDecoratingBox(t *testing.T) {
	for _, tc := range []struct {
		name, html string
		// want[text] is the fragment's offset per decoration, outermost first.
		want map[string][]float64
	}{
		{"inline <u>", `<u>aa<span style="vertical-align:-4px">b</span>cc</u>`,
			map[string][]float64{"aa": {0}, "b": {-4}, "cc": {0}}},
		{"only fragment of <u>", `<u><span style="vertical-align:-4px">b</span></u>`,
			map[string][]float64{"b": {-4}}},
		{"block underline", `<div style="text-decoration:underline">aa<span style="vertical-align:3px">b</span></div>`,
			map[string][]float64{"aa": {0}, "b": {3}}},
		{"shifted <u> in a block underline", `<div style="text-decoration:underline"><u style="vertical-align:-3px">aa<span style="vertical-align:-4px">b</span></u></div>`,
			map[string][]float64{"aa": {-3, 0}, "b": {-7, -4}}},
		{"vertical writing mode", `<div style="writing-mode:vertical-rl"><u>aa<span style="vertical-align:-4px">b</span></u></div>`,
			map[string][]float64{"aa": {0}, "b": {0}}},
		{"ruby base in a shifted inline", `<div style="text-decoration:underline"><span style="vertical-align:3px"><ruby>aa<rt>b</rt></ruby></span></div>`,
			map[string][]float64{"aa": {3}}},
		{"ruby base in a ruby base in a shifted inline", `<div style="text-decoration:underline"><span style="vertical-align:3px"><ruby><ruby>aa<rt>b</rt></ruby><rt>c</rt></ruby></span></div>`,
			map[string][]float64{"aa": {3}}},
		{"<u> around and in the ruby base of a shifted inline", `<u><span style="vertical-align:3px"><ruby><u>aa</u><rt><u>b</u></rt></ruby></span></u>`,
			map[string][]float64{"aa": {3, 0}, "b": {0}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fl := layoutFallbackHTML(t, `<!DOCTYPE html><body style="margin:0"><div style="font:10px/1 Ahem; width:400px">`+tc.html+`</div></body>`, nil)
			for text, want := range tc.want {
				b := findTextBox(fl.root, text)
				if b == nil {
					t.Fatalf("no text box for %q", text)
				}
				tds := effectiveDecorations(b)
				if len(tds) != len(want) {
					t.Fatalf("%q: %d decorations, want %d", text, len(tds), len(want))
				}
				for i, td := range tds {
					if td.OffsetFromDecoratingBox != want[i] {
						t.Errorf("%q decoration %d: offset from decorating box %v, want %v", text, i, td.OffsetFromDecoratingBox, want[i])
					}
				}
			}
		})
	}
}

// A decoration is painted with its decorating box's style: that of the line
// for a block's decoration, whichever ancestor declares it, and the inline
// box's own for an inline's, each the ::first-line one on a first line
// (InlinePaintContext::SetLineBox, core/paint/inline_paint_context.cc:317-354
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). In a vertical writing mode it
// is the text's own (TextDecorationInfo::ResolveDecorationAt,
// core/paint/text_decoration_info.cc:201-208 @ the same SHA). The text
// of the declaring block itself needs no stamp: it is the declaring element's.
func TestDecorationTakesTheStyleOfItsDecoratingBox(t *testing.T) {
	for _, tc := range []struct {
		name, html string
		want       []float64 // the font size of each decoration's style, outermost first
	}{
		{"declaring block", `<div class="u">b</div>`, []float64{10}},
		{"inline in the declaring block", `<div class="u"><i style="font-size:30px">b</i></div>`, []float64{10}},
		{"block in the declaring block", `<div class="u"><p>b</p></div>`, []float64{20}},
		{"inline", `<p><u style="font-size:15px"><i style="font-size:30px">b</i></u></p>`, []float64{15}},
		{"both", `<div class="u"><p><u style="font-size:15px">b</u></p></div>`, []float64{20, 15}},
		{"first line of the declaring block", `<div class="u first">b</div>`, []float64{40}},
		{"inline on a first line", `<div class="first"><u>b</u></div>`, []float64{40}},
		{"inline open from the first line", `<div class="first"><u>a<br>b</u></div>`, []float64{10}},
		{"vertical writing mode", `<div class="u" style="writing-mode:vertical-rl"><i style="font-size:30px">b</i></div>`, []float64{30}},

		// The base of a ruby is on the line, its annotation a line of its own.
		{"ruby base", `<div class="u"><p><ruby>b<rt>x</rt></ruby></p></div>`, []float64{20}},
		{"ruby base in the middle of a line", `<div class="u"><p>x<ruby>b<rt>x</rt></ruby>x</p></div>`, []float64{20}},
		{"second ruby base", `<div class="u"><p><ruby>x<rt>x</rt>b<rt>x</rt></ruby></p></div>`, []float64{20}},
		{"ruby base in a ruby base", `<div class="u"><p><ruby><ruby>b<rt>x</rt></ruby><rt>x</rt></ruby></p></div>`, []float64{20}},
		{"inline in a ruby base", `<p><ruby><u style="font-size:15px"><i style="font-size:30px">b</i></u><rt>x</rt></ruby></p>`, []float64{15}},
		{"inline in a ruby base on a first line", `<div class="first"><ruby><u>b</u><rt>x</rt></ruby></div>`, []float64{40}},
		{"ruby text", `<div class="u"><ruby>x<rt>b</rt></ruby></div>`, nil},
		{"inline in a ruby text on a first line", `<div class="first"><ruby>x<rt style="font-size:1em"><u>b</u></rt></ruby></div>`, []float64{40}},
		{"decorated ruby text on a first line", `<div class="first"><ruby>x<rt class="u" style="font-size:1em">b</rt></ruby></div>`, []float64{40}},
		{"ruby base in a vertical writing mode", `<div class="u" style="writing-mode:vertical-rl"><ruby style="font-size:30px">b<rt>x</rt></ruby></div>`, []float64{30}},
		{"ruby text in a vertical writing mode", `<div style="writing-mode:vertical-rl"><ruby>x<rt class="u"><i style="font-size:30px">b</i></rt></ruby></div>`, []float64{30}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fl := layoutFallbackHTML(t, `<!DOCTYPE html><style>
				body { font: 10px/1 Ahem }
				p { font-size: 20px }
				.u { text-decoration: underline }
				.first::first-line { font-size: 40px }
			</style>`+tc.html, nil)
			b := findTextBox(fl.root, "b")
			if b == nil {
				t.Fatal("no text box")
			}
			var got []float64
			for _, td := range effectiveDecorations(b) {
				got = append(got, td.SourceStyle.GetFontSize())
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("font sizes of the decorations' styles %v, want %v", got, tc.want)
			}
		})
	}
}

// An underline is where the text-underline-position of its decorating box has
// it, not the declaring element's; in a vertical writing mode the text's own
// (TextDecorationInfo::ResolveDecorationAt, core/paint/
// text_decoration_info.cc:187-229 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestDecorationTakesTheUnderlinePositionOfItsDecoratingBox(t *testing.T) {
	for _, tc := range []struct {
		name, html string
		want       css.TextUnderlinePosition
	}{
		{"block", `<div class="u"><p class="under">b</p></div>`, css.TextUnderlinePositionUnder},
		{"block of auto", `<div class="u under"><p class="auto">b</p></div>`, css.TextUnderlinePositionAuto},
		{"inline", `<div class="u"><i class="under">b</i></div>`, css.TextUnderlinePositionAuto},
		{"vertical writing mode", `<div class="u" style="writing-mode: vertical-rl"><i class="under">b</i></div>`, css.TextUnderlinePositionUnder},
	} {
		fl := layoutFallbackHTML(t, `<!DOCTYPE html><style>
			.u { text-decoration: underline }
			.under { text-underline-position: under }
			.auto { text-underline-position: auto }
		</style>`+tc.html, nil)
		b := findTextBox(fl.root, "b")
		if b == nil {
			t.Fatalf("%s: no text box", tc.name)
		}
		if got := effectiveDecorations(b)[0].UnderlinePosition; got != tc.want {
			t.Errorf("%s: underline position %v, want %v", tc.name, got, tc.want)
		}
	}
}

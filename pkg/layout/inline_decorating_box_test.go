package layout

import (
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

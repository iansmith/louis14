package layout

import "testing"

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
		tds := b.AppliedTextDecorations // the fragment's override, else its style's
		if tds == nil {
			tds = b.Style.GetAppliedTextDecorations()
		}
		td := tds[len(tds)-1]
		want := td
		want.HasDecoratingBox = true
		want.DecoratingBoxOffsetX = start - b.X
		want.DecoratingBoxWidth = end - start
		want.IsFirstFragment, want.IsLastFragment = i == 0, i == 2
		if td != want {
			t.Errorf("fragment %d %q:\n got %+v\nwant %+v", i, b.Text, td, want)
		}
	}
}

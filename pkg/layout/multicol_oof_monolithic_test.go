package layout

import "testing"

// A monolithic out-of-flow box (size containment, a scroll container) laid
// out in a fragmentainer does not take part in block fragmentation: it stays
// in one piece and overflows the column, where a fragmentable one is cut at
// the column's block-end. Mirrors SetupSpaceBuilderForFragmentation's early
// return for `child.IsMonolithic() && !child.IsInline()`
// (fragmentation_utils.cc:321-340), which OutOfFlowLayoutPart::
// GenerateFragment calls with the OOF node (out_of_flow_layout_part.cc:
// 2856-2868 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestMulticolOOFMonolithicIsNotFragmented(t *testing.T) {
	for _, tc := range []struct {
		name, style string
		whole       bool
	}{
		{"size containment", "contain:size", true},
		{"scroll container", "overflow:scroll", true},
		{"fragmentable", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			target := findBoxByID(layoutRootTestHTML(t, `<!DOCTYPE html><body style="margin:0">`+
				`<div style="width:300px; column-count:3; column-gap:0"><div style="position:relative">`+
				`<div id="t" style="position:absolute; width:100px; height:100px; `+tc.style+`"></div>`+
				`</div></div>`), "t")
			if target == nil {
				t.Fatal("no #t box")
			}
			if whole := target.Height == 100; whole != tc.whole {
				t.Errorf("first fragment is %vx%v, want whole (100 tall) = %v", target.Width, target.Height, tc.whole)
			}
		})
	}
}

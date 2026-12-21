package layout

import "testing"

// A `line-height: 0` line with no ruby annotation and no text-emphasis mark
// is 0 tall: the half-leading is negative, so one side of the line box ends
// short of the baseline (Ahem 16px: 12.8 - 8 over, 3.2 - 8 under). Blink adds annotation
// overflow only where an annotation or a mark reaches past the line
// (ComputeAnnotationOverflow, third_party/blink/renderer/core/layout/inline/
// ruby_utils.cc:720-863 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b); a side
// with neither is left alone. WPT css-sizing/svg-intrinsic-size-006.html
// relies on it.
func TestLineHeightZero_LineWithoutAnnotationsIsZeroTall(t *testing.T) {
	for _, tc := range []struct {
		name, style string
		vertical    bool
	}{
		{"horizontal", "", false},
		{"vertical-lr", "writing-mode:vertical-lr;text-orientation:sideways;", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := rubyPageRects(t, `<div id="z" style="`+tc.style+`line-height:0">X</div>`)
			if len(got["z"]) == 0 {
				t.Fatal("no box for #z")
			}
			z := got["z"][0]
			blockSize := z.h
			if tc.vertical {
				blockSize = z.w
			}
			if blockSize != 0 {
				t.Errorf("#z block size: got %v (%+v), want 0", blockSize, z)
			}
		})
	}
}

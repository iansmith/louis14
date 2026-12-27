package layout

import "testing"

// line-height: normal resolves to the primary font's line spacing on every
// baseline (ComputedStyle::ComputedLineHeightAsFixed →
// FontMetrics::FixedLineSpacing, core/style/computed_style.cc:2440-2449 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which
// InlineBoxState::ComputeTextMetrics uses for the leading
// (core/layout/inline/inline_box_state.cc:141-151, same SHA). For
// Liberation Serif at 16px (hhea 0.891 / 0.216 / line gap 0.042 em) that is
// round(14.26) + round(3.46) + round(0.67) = 18px, not the 1.2em (19.2px)
// approximation, so an upright vertical line (central baseline) is 18px
// wide, the same as a horizontal one is tall.
func TestLineHeightNormal_CentralBaselineUsesFontLineSpacing(t *testing.T) {
	for _, tc := range []struct{ name, style string }{
		{"horizontal", ""},
		{"upright vertical", "writing-mode: vertical-rl; text-orientation: upright;"},
	} {
		root := layoutRootTestHTML(t, `<!DOCTYPE html><body style="margin:0"><div style="font: 16px 'Liberation Serif'; line-height: normal; `+tc.style+`">X</div>`)
		line := collectTextBoxes(root, nil)[0].Parent
		if !line.IsLineBox {
			t.Fatalf("%s: text box parent is not a line box", tc.name)
		}
		got := line.Height
		if tc.style != "" {
			got = line.Width
		}
		if got != 18 {
			t.Errorf("%s: line block size = %v, want 18 (Liberation Serif 16px line spacing)", tc.name, got)
		}
	}
}

// A line's baseline is the one of its container's style, whatever the
// orientation of the text on it (InlineLayoutAlgorithm's and
// LogicalLineBuilder's baseline_type_, core/layout/inline/
// inline_layout_algorithm.cc:267 and logical_line_builder.cc:105 @
// feb46ee808abee961e9321277b70b55697d3f8ad): a smaller span is centred in a
// line of text-orientation: mixed, also when all of the line's text is
// sideways or of a script written vertically. The offsets are those of
// Chrome 159.
func TestLineBaselineIsTheContainers(t *testing.T) {
	const container = "font:40px/80px Ahem;height:200px;writing-mode:"
	for _, c := range []struct {
		name, container, span, text string
		want                        float64
	}{
		{"mixed", "vertical-rl", "", "x", 30},
		{"sideways span", "vertical-rl", "text-orientation:sideways", "x", 30},
		{"sideways span, vertical-lr", "vertical-lr", "text-orientation:sideways", "x", 30},
		{"Mongolian", "vertical-rl", "", "\u182D", 30},
		{"sideways container", "vertical-rl;text-orientation:sideways", "", "x", 24},
	} {
		root := layoutRootTestHTML(t, `<!DOCTYPE html><body style="margin:0"><div style="position:absolute;left:0;top:0;`+container+c.container+
			`"><span style="font-size:20px;line-height:20px;`+c.span+`">`+c.text+`</span></div>`)
		box := findTextBox(root, c.text)
		if box == nil {
			t.Errorf("%s: no box for the text: %v", c.name, paintedTextRuns(root))
		} else if box.X != c.want {
			t.Errorf("%s: the text is at x %v, want %v", c.name, box.X, c.want)
		}
	}
}

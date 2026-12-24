package render

import (
	"image/color"
	"testing"
)

// An outline is not drawn around an inline's zero-size box fragment, the one
// it has on an empty line (PhysicalBoxFragment::AddOutlineRectsForInlineBox,
// core/layout/physical_box_fragment.cc:1343 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :1282 @
// feb46ee808abee961e9321277b70b55697d3f8ad), and not at all without another
// rect (FragmentPainter::PaintOutline, core/paint/fragment_painter.cc:28 at
// both). The box-shadow of that fragment does paint. Every color is what
// Chrome 159 paints. The second line is at y 40, so the fragment on it would
// be outlined around (20, 40).
func TestOutlineOfInlineOnEmptyLine(t *testing.T) {
	black, green, blue := color.RGBA{0, 0, 0, 255}, color.RGBA{0, 128, 0, 255}, color.RGBA{0, 0, 255, 255}
	const style = `<style>
		div { position: absolute; left: 20px; top: 20px; font: 20px/20px Ahem; color: green }
		.o { outline: 4px solid blue }
	</style>`
	runRingCases(t, []ringCase{
		{"empty line alone", style + `<div>XX<br><b class="o"></b></div>`, []ringProbe{
			{18, 42, black, "no outline left of the fragment"},
			{22, 42, black, "no outline right of the fragment"},
		}},
		{"empty line with a border", style + `<div>XX<br><b class="o" style="border-top:4px solid red"></b></div>`, []ringProbe{
			{18, 42, black, "no outline left of the fragment"},
			{22, 42, black, "neither outline nor border right of the fragment"},
		}},
		{"empty line after text", style + `<div><b class="o">XX<br></b></div>`, []ringProbe{
			{30, 30, green, "guard: the text"},
			{18, 30, blue, "left of the text"},
			{30, 42, blue, "below the text"},
			{70, 42, black, "right of the outline"},
		}},
		{"inline padding makes the line non-empty", style + `<div>XX<br><b class="o" style="padding:0 8px"></b></div>`, []ringProbe{
			{18, 42, blue, "left of the padding"},
			{28, 42, black, "inside the padding"},
			{28, 62, blue, "below the padding"},
		}},
		{"zero-width fragment on a line with content", style + `<div>XX<b class="o"></b>XX</div>`, []ringProbe{
			{58, 30, blue, "left of the fragment"},
			{62, 30, blue, "right of the fragment"},
			{68, 30, green, "the text past the outline"},
		}},
		{"box-shadow", style + `<div>XX<br><b style="box-shadow:0 0 0 4px blue"></b></div>`, []ringProbe{
			{18, 42, blue, "the shadow's spread, left"},
			{22, 42, blue, "the shadow's spread, right"},
			{28, 42, black, "outside the shadow"},
		}},
	}, 160, 100)
}

// The fragments of any non-atomic inline, an inline list item's too, have one
// outline, which its first fragment owns
// (PhysicalBoxFragment::InlineContainerFragmentIfOutlineOwner,
// core/layout/physical_box_fragment.cc:791-803 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :830-842 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so no outline is drawn where two of
// them meet. Every color is what Chrome 159 paints.
func TestOutlineOfInlineListItemIsUnited(t *testing.T) {
	green, blue := color.RGBA{0, 128, 0, 255}, color.RGBA{0, 0, 255, 255}
	runRingCases(t, []ringCase{
		{"two lines", `<style>
			div { position: absolute; left: 20px; top: 20px; font: 20px/20px Ahem; color: green }
			b { display: inline list-item; list-style: none; outline: 4px solid blue }
		</style><div><b>XX<br>XXXX</b></div>`, []ringProbe{
			{30, 42, green, "no outline between the lines"},
			{70, 38, blue, "above the end of the second line"},
			{18, 42, blue, "left of the second line"},
		}},
	}, 160, 100)
}

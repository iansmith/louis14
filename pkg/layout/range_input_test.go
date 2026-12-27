package layout

import "testing"

// rangeInputPage is an inputButtonPage with the list of marks that the list
// attribute of a slider names, an element that is no such list, and a tall
// ::before.
func rangeInputPage(container, content string) string {
	return inputButtonPage(container, content) + `<datalist id=marks><option value=10></datalist><p id=box></p>
		<style>.tall::before { content: ""; width: 5px; height: 30px }</style>`
}

// An <input type=range> is a flex container (RangeInputType::
// CreateLayoutObject, core/html/forms/range_input_type.cc:293-296) of the
// slider in its user-agent shadow tree (::CreateShadowSubtree, :273-291). Its
// content is 129px wide (SliderIntrinsicInlineSize, core/layout/
// layout_box.cc:302-304) and as high as the 16px thumb, and a percentage width
// lets it shrink to nothing (ContentMinimumInlineSize, core/layout/
// block_node.cc:269-315). All @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b. want
// is the slider's border box, after that of the text that follows it, both in
// Chrome 159.
func TestRangeInputBox(t *testing.T) {
	cases := []struct{ attributes, style, container, before, want, after string }{
		// The default size, in any look or state, with the baseline at the bottom margin edge.
		{want: "2,2 129x16"},
		{before: "xx", want: "42,2 129x16", after: "173,2 20x20"},
		{style: "appearance:none", before: "xx", want: "42,2 129x16", after: "173,2 20x20"},
		{attributes: "disabled", before: "xx", want: "42,2 129x16", after: "173,2 20x20"},
		{style: "font-size:40px", before: "xx", want: "42,2 129x16", after: "173,2 20x20"},
		{style: "overflow:hidden", before: "xx", want: "42,2 129x16", after: "173,2 20x20"},
		{style: "margin:0", before: "xx", want: "40,2 129x16", after: "169,2 20x20"},
		{attributes: "width=100 height=80 size=30", want: "2,2 129x16"},
		{attributes: "value=0", before: "xx", want: "42,2 129x16", after: "173,2 20x20"},
		{style: "direction:rtl", want: "2,2 129x16"},

		// A size the author sets is that of the content box.
		{style: "width:50px", before: "xx", want: "42,2 50x16", after: "94,2 20x20"},
		{style: "height:40px", before: "xx", want: "42,2 129x40", after: "173,26 20x20"},
		{style: "height:5px", before: "xx", want: "42,13 129x5", after: "173,2 20x20"},
		{style: "width:0;height:0", want: "2,18 0x0"},
		{style: "padding:5px 7px", before: "xx", want: "42,2 143x26", after: "187,12 20x20"},
		{style: "border:3px solid", before: "xx", want: "42,2 135x22", after: "179,8 20x20"},
		{style: "box-sizing:border-box;width:50px;height:40px;padding:5px;border:3px solid", want: "2,2 50x40"},
		{style: "min-width:200px", want: "2,2 200x16"},
		{style: "max-width:50px", want: "2,2 50x16"},
		{style: "min-height:30px", want: "2,2 129x30"},
		{style: "max-height:10px", want: "2,8 129x10"},
		{style: "width:50%", before: "xx", want: "42,2 200x16", after: "244,2 20x20"},
		{style: "width:min-content", want: "2,2 129x16"},
		{style: "width:max-content", want: "2,2 129x16"},
		{style: "width:fit-content", want: "2,2 129x16"},
		{style: "aspect-ratio:2", want: "2,2 129x64.5"},
		{style: "height:40px;aspect-ratio:1", want: "2,2 129x40"},

		// Containment: the inline size stays.
		{style: "contain:size", want: "2,18 129x0"},
		{style: "contain:inline-size", want: "2,2 129x16"},
		{style: "contain:layout", before: "xx", want: "42,2 129x16", after: "173,2 20x20"},
		{style: "contain:strict", want: "2,18 129x0"},
		{style: "contain:size;contain-intrinsic-size:40px 50px", want: "2,2 40x50"},

		// Writing modes.
		{style: "writing-mode:vertical-rl", want: "2,2 16x129"},
		{style: "writing-mode:vertical-lr;appearance:none", want: "2,2 16x129"},
		{style: "writing-mode:vertical-rl;width:50px", want: "2,2 50x129"},
		{style: "writing-mode:vertical-lr;height:50px", want: "2,2 16x50"},
		{container: "writing-mode:vertical-rl", before: "x", want: "30,2 16x129", after: "3,0 20x20"},
		{style: "writing-mode:horizontal-tb", container: "writing-mode:vertical-lr", want: "2,2 129x16"},

		// The box is a flex container inside, whatever the display, and is inline-level or block-level as that is.
		{style: "display:inline", before: "xx", want: "42,2 129x16", after: "173,2 20x20"},
		{style: "display:inline-table", before: "xx", want: "42,2 129x16", after: "173,2 20x20"},
		{style: "display:inline-grid", before: "xx", want: "42,2 129x16", after: "173,2 20x20"},
		{style: "display:table-cell", before: "xx", want: "42,2 129x16", after: "173,2 20x20"},
		{style: "display:block", before: "xx", want: "2,27 129x16", after: "0,47 20x20"},
		{style: "display:flex", before: "xx", want: "2,27 129x16", after: "0,47 20x20"},
		{style: "display:grid", before: "xx", want: "2,27 129x16", after: "0,47 20x20"},
		{style: "display:table", before: "xx", want: "2,27 129x16", after: "0,47 20x20"},
		{style: "display:list-item", before: "xx", want: "2,27 129x16", after: "0,47 20x20"},
		{style: "display:inline;appearance:none", before: "xx", want: "42,2 129x16", after: "173,2 20x20"},
		{style: "display:inline-table;appearance:none", before: "xx", want: "42,2 129x16", after: "173,2 20x20"},
		{style: "display:table-cell;appearance:none", before: "xx", want: "2,27 129x16", after: "0,47 20x20"},
		{style: "display:table;appearance:none", before: "xx", want: "2,27 129x16", after: "0,47 20x20"},
		{style: "display:list-item;appearance:none", before: "xx", want: "2,27 129x16", after: "0,47 20x20"},
		{style: "display:block;margin:auto", want: "135.5,0 129x16"},
		{style: "display:flex;flex-direction:column;justify-content:end;align-items:end;height:40px", want: "2,2 129x40"},
		{style: "display:grid;grid-template-columns:20px 20px", want: "2,2 129x16"},
		{style: "display:block;columns:2", want: "2,2 129x16"},

		// Out of flow and floating.
		{style: "float:right", before: "xx", want: "269,2 129x16", after: "40,2 20x20"},
		{style: "position:absolute;inset:10px", want: "12,12 376x106"},
		{style: "position:absolute;inset:0;margin:0", want: "0,0 400x130"},
		{style: "position:absolute;inset:10px;width:50px;height:50px;margin:auto", want: "175,40 50x50"},
		{style: "position:absolute;top:10px;bottom:10px;width:50px", want: "2,12 50x106"},

		// Flex and grid items: a slider is not replaced, and stretches.
		{container: "display:flex", want: "2,2 129x16"},
		{container: "display:flex;height:50px", want: "2,2 129x46"},
		{container: "display:flex;width:50px", want: "2,2 129x16"},
		{style: "min-width:0", container: "display:flex;width:50px", want: "2,2 46x16"},
		{style: "flex:1", container: "display:flex", want: "2,2 396x16"},
		{style: "width:50%", container: "display:flex;width:50px", want: "2,2 25x16"},
		{container: "display:flex;align-items:baseline;height:50px", want: "2,2 129x16"},
		{container: "display:flex;flex-direction:column", want: "2,2 396x16"},
		{style: "align-self:start", container: "display:flex;flex-direction:column", want: "2,2 129x16"},
		{container: "display:grid", want: "2,2 396x16"},
		{container: "display:grid;height:50px;justify-items:center;align-items:center", want: "135.5,17 129x16"},
		{style: "height:50%", container: "display:grid;grid-template-rows:60px", want: "2,2 396x30"},
		{style: "min-height:50%", container: "display:grid;grid-template-rows:60px;align-items:start", want: "2,2 396x30"},
		{container: "display:grid;grid-template-columns:min-content", want: "2,2 129x16"},
		{style: "width:50%", container: "display:grid;grid-template-columns:min-content", want: "2,2 2x16"},
		{container: "display:grid;grid-template-columns:minmax(auto,30px)", want: "2,2 26x16"},

		// A percentage width counts as zero in the min-content size of the container, a percentage max-width does not.
		{container: "width:min-content", want: "2,2 129x16"},
		{style: "width:50%", container: "width:min-content", want: "2,2 2x16"},
		{style: "width:100%", container: "width:min-content", want: "2,2 4x16"},
		{style: "width:calc(10px + 50%)", container: "width:min-content", want: "2,2 17x16"},
		{style: "appearance:none;width:100%", container: "width:min-content", want: "2,2 4x16"},
		{style: "width:100%;min-width:min-content", container: "width:min-content", want: "2,2 4x16"},
		{style: "width:100%;min-width:max-content", container: "width:min-content", want: "2,2 133x16"},
		{style: "max-width:50%", container: "width:min-content", want: "2,2 66.5x16"},
		{style: "width:50%", container: "width:max-content", want: "2,2 66.5x16"},
		{style: "writing-mode:vertical-lr;height:50%", container: "writing-mode:vertical-lr;height:min-content", want: "5,2 16x2"},

		// Stretched in a flex row, its limits hold once.
		{style: "max-height:50%", container: "display:flex;min-height:100px", want: "2,2 129x96"},
		{style: "max-height:50%", container: "display:flex;height:100px", want: "2,2 129x50"},
		{style: "max-height:min-content", container: "display:flex;min-height:100px", want: "2,2 129x96"},
		{style: "min-height:min-content;max-height:5px", container: "display:flex;min-height:100px", want: "2,2 129x5"},

		// The list of tick marks makes it taller.
		{attributes: "list=marks", before: "xx", want: "42,2 129x22", after: "173,8 20x20"},
		{attributes: "list=marks", style: "appearance:none", want: "2,2 129x22"},
		{attributes: "list=marks", style: "writing-mode:vertical-rl", want: "2,2 22x129"},
		{attributes: "list=marks", style: "height:10px", want: "2,8 129x10"},
		{attributes: "list=marks", style: "height:40px", want: "2,2 129x40"},
		{attributes: "list=nothing", want: "2,2 129x16"},
		{attributes: "list=box", want: "2,2 129x16"},

		// Generated content is a flex item beside the slider.
		{attributes: "class=before", want: "2,2 129x20"},
		{attributes: "class=before", style: "display:block", want: "2,2 129x20"},

		// It keeps its own display: the input's computed one does not blockify it.
		{attributes: "class=tall", want: "2,2 129x16"},
		{attributes: "class=tall", style: "display:block", want: "2,2 129x16"},
		{attributes: "class=tall", style: "display:flex;appearance:none", want: "2,2 129x30"},
		{attributes: "class=tall", style: "display:table-column;appearance:none", want: "2,2 129x16"},
	}
	for _, tc := range cases {
		slider := `<input type=range id=b ` + tc.attributes + ` style="` + tc.style + `">`
		checkInputBox(t, rangeInputPage, tc.container, tc.before, slider, tc.want, tc.after)
	}
}

// The thumb is where the value puts it between the ends of the track
// (BlockLayoutAlgorithm::AdjustSliderThumbInlineOffset, core/layout/
// block_layout_algorithm.cc:4066-4075), and the value is the nearest one the
// min, max and step attributes allow (RangeInputType::CreateStepRange,
// core/html/forms/range_input_type.cc:149-174, and StepRange::ClampValue,
// step_range.cc:88-102). All @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b. The
// slider is 116px long, so a hundredth of the range is one pixel. want, from
// the slider's corner, agrees with the thumb in a screenshot of Chrome 159, to
// the pixel.
func TestRangeInputThumbPosition(t *testing.T) {
	cases := []struct{ attributes, style, want string }{
		{want: "50,0 16x16"},
		{attributes: "value=0", want: "0,0 16x16"},
		{attributes: "value=25", want: "25,0 16x16"},
		{attributes: "value=100", want: "100,0 16x16"},
		{attributes: "value=-5", want: "0,0 16x16"},
		{attributes: "value=500", want: "100,0 16x16"},
		{attributes: "value=2.5e1", want: "25,0 16x16"},

		// A value that is no number is the middle one.
		{attributes: "value=abc", want: "50,0 16x16"},
		{attributes: `value=" 25"`, want: "50,0 16x16"},
		{attributes: "value=+25", want: "50,0 16x16"},

		// Limits.
		{attributes: "min=10 max=20 value=12", want: "20,0 16x16"},
		{attributes: "min=10", want: "50,0 16x16"},
		{attributes: "min=-10 max=-5", want: "60,0 16x16"},
		{attributes: "min=50 max=10", want: "0,0 16x16"},
		{attributes: "min=0 max=0", want: "0,0 16x16"},

		// Steps count from the minimum, or without one from the value attribute.
		{attributes: "min=0 max=1 step=0.25 value=0.6", want: "50,0 16x16"},
		{attributes: "min=0 step=40 value=95", want: "80,0 16x16"},
		{attributes: "min=0 step=300 value=95", want: "0,0 16x16"},
		{attributes: "step=40 value=50", want: "50,0 16x16"},
		{attributes: "step=any value=33", want: "33,0 16x16"},
		{attributes: "min=0 value=33.4", want: "33,0 16x16"},
		{attributes: "min=0 step=0 value=33.4", want: "33,0 16x16"},
		{attributes: "min=0 step=-3 value=5", want: "5,0 16x16"},

		// The track is the content box, and the thumb is in the middle of it.
		{attributes: "value=25", style: "width:216px", want: "50,0 16x16"},
		{attributes: "value=25", style: "width:8px", want: "-2,0 16x16"},
		{attributes: "value=25", style: "padding:3px 10px", want: "35,3 16x16"},
		{attributes: "value=25", style: "height:40px", want: "25,12 16x16"},
		{attributes: "value=25", style: "appearance:none", want: "25,0 16x16"},
		{attributes: "value=25 list=marks", want: "25,3 16x16"},

		// It moves along the inline axis.
		{attributes: "value=25", style: "direction:rtl", want: "75,0 16x16"},
		{attributes: "value=25", style: "writing-mode:vertical-rl;width:auto;height:116px", want: "0,25 16x16"},
		{attributes: "value=25", style: "writing-mode:vertical-lr;direction:rtl;width:auto;height:116px", want: "0,75 16x16"},
	}
	for _, tc := range cases {
		slider := `<input type=range id=b ` + tc.attributes + ` style="margin:0;width:116px;` + tc.style + `">`
		t.Run(slider, func(t *testing.T) {
			fl := layoutFallbackHTML(t, rangeInputPage("", slider), nil)
			input := findBox(fl.root, byID("b"))
			thumb := *findBox(input, byID("thumb"))
			thumb.X -= input.X
			thumb.Y -= input.Y
			if got := boxRect(&thumb); got != tc.want {
				t.Errorf("the thumb is at %s, Chrome 159 has %s", got, tc.want)
			}
		})
	}
}

package layout

import "testing"

// A text field is a block container of its inner editor, which is a line tall
// without a value too (LayoutTextControlSingleLine, core/layout/forms/
// layout_text_control_single_line.h:13, and TextControlInnerEditorElement::
// CustomStyleForLayoutObject, core/html/forms/text_control_inner_elements.cc:
// 133, both @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Its width goes by the
// size attribute and the font's average character (TextFieldIntrinsicInlineSize,
// core/layout/layout_box.cc:182-225 @ the same SHA). want is the field's border
// box, after that of the text that follows it, both in Chrome 159, which has
// the same with a value and without one.
func TestTextFieldBox(t *testing.T) {
	cases := []struct{ attributes, style, container, before, want, after string }{
		{before: "xx", want: "0,25 408x26", after: "0,53 20x20"},
		{attributes: "size=5", before: "xx", want: "40,0 108x26", after: "148,3 20x20"},
		{attributes: `size=5 value="abcdefgh"`, before: "xx", want: "40,0 108x26", after: "148,3 20x20"},
		{attributes: "size=0", before: "xx", want: "0,25 408x26", after: "0,53 20x20"},
		{attributes: "size=-3", before: "xx", want: "0,25 408x26", after: "0,53 20x20"},
		{attributes: "size=x", before: "xx", want: "0,25 408x26", after: "0,53 20x20"},
		{attributes: "maxlength=3", before: "xx", want: "0,25 408x26", after: "0,53 20x20"},
		{attributes: "width=100 height=80", before: "xx", want: "0,25 408x26", after: "0,53 20x20"},
		{attributes: "size=5", style: "width:100px;height:80px", before: "xx", want: "40,0 108x86", after: "148,33 20x20"},
		{attributes: "size=5", style: "height:50px", before: "xx", want: "40,0 108x56", after: "148,18 20x20"},
		{attributes: "size=5", style: "height:5px", before: "xx", want: "40,6.5 108x11", after: "148,2 20x20"},
		{attributes: "size=5", style: "height:0;width:0", before: "xx", want: "40,9 8x6", after: "48,2 20x20"},
		{attributes: "size=5", style: "line-height:60px", before: "xx", want: "40,0 108x66", after: "148,23 20x20"},
		{attributes: "size=5", style: "line-height:5px", before: "xx", want: "40,0 108x26", after: "148,3 20x20"},
		{attributes: "size=5", style: "line-height:3", before: "xx", want: "40,0 108x66", after: "148,23 20x20"},
		{attributes: "size=5", style: "font-size:32px", before: "xx", want: "40,0 166x38", after: "206,13 20x20"},
		{attributes: "size=5", style: "font-size:32px;line-height:40px", before: "xx", want: "40,0 166x46", after: "206,17 20x20"},
		{attributes: "size=5", style: "padding:0", before: "xx", want: "40,0 104x24", after: "144,2 20x20"},
		{attributes: "size=5", style: "padding:10px", before: "xx", want: "40,0 124x44", after: "164,12 20x20"},
		{attributes: "size=5", style: "padding:3px 5px 7px 9px;border-width:1px 2px 3px 4px", before: "xx", want: "40,0 120x34", after: "160,4 20x20"},
		{attributes: "size=5", style: "box-sizing:border-box", before: "xx", want: "40,0 108x26", after: "148,3 20x20"},
		{attributes: "size=5", style: "box-sizing:border-box;width:100px;height:40px", before: "xx", want: "40,0 100x40", after: "140,10 20x20"},
		{attributes: "size=5", style: "appearance:none", before: "xx", want: "40,0 108x26", after: "148,3 20x20"},
		{attributes: "size=5", style: "appearance:none;height:50px", before: "xx", want: "40,0 108x56", after: "148,18 20x20"},
		{attributes: "size=5", style: "line-height:60px;height:30px", before: "xx", want: "40,0 108x36", after: "148,8 20x20"},
		{attributes: "size=5", style: "line-height:60px;height:80px", before: "xx", want: "40,0 108x86", after: "148,33 20x20"},
		{attributes: "size=5", style: "line-height:10px;height:50px", before: "xx", want: "40,0 108x56", after: "148,18 20x20"},
		{attributes: "size=5", style: "min-width:200px", before: "xx", want: "40,0 208x26", after: "248,3 20x20"},
		{attributes: "size=5", style: "max-width:30px", before: "xx", want: "40,0 38x26", after: "78,3 20x20"},
		{attributes: "size=5", style: "min-height:60px", before: "xx", want: "40,0 108x66", after: "148,23 20x20"},
		{attributes: "size=5", style: "max-height:10px", before: "xx", want: "40,4 108x16", after: "148,2 20x20"},
		{attributes: "size=5", style: "overflow:visible", before: "xx", want: "40,0 108x26", after: "148,3 20x20"},
		{attributes: "size=5", style: "overflow:hidden", before: "xx", want: "40,0 108x26", after: "148,3 20x20"},
		{attributes: "size=5", style: "display:inline", before: "xx", want: "40,0 108x26", after: "148,3 20x20"},
		{attributes: "size=5", style: "display:flex", before: "xx", want: "0,25 108x26", after: "0,53 20x20"},
		{attributes: "size=5", style: "display:grid", before: "xx", want: "0,25 108x26", after: "0,53 20x20"},
		{attributes: "size=5", style: "display:block", want: "0,0 108x26", after: "0,28 20x20"},
		{attributes: "size=5", style: "display:table", before: "xx", want: "0,25 108x26", after: "0,53 20x20"},
		{attributes: "size=5", style: "display:table-cell", before: "xx", want: "40,0 108x26", after: "148,3 20x20"},
		{attributes: "size=5", style: "display:list-item", before: "xx", want: "0,25 108x26", after: "0,53 20x20"},
		{attributes: "size=5", style: "vertical-align:top", before: "xx", want: "40,0 108x26", after: "148,2 20x20"},
		{attributes: "size=5", style: "contain:layout", before: "xx", want: "40,0 108x26", after: "148,10 20x20"},
		{attributes: "size=5", style: "contain:size", before: "xx", want: "40,0 108x26", after: "148,3 20x20"},
		{attributes: "size=5", style: "letter-spacing:5px", before: "xx", want: "40,0 108x26", after: "148,3 20x20"},
		{attributes: "size=5", style: "writing-mode:vertical-rl", before: "xx", want: "40,0 26x108", after: "66,92 20x20"},
		{attributes: "size=5", style: "writing-mode:vertical-lr;height:90px", before: "xx", want: "40,0 26x98", after: "66,82 20x20"},
		{attributes: "size=5", style: "float:left", before: "xx", want: "0,0 108x26", after: "148,2 20x20"},
		{attributes: "size=5", style: "position:absolute;left:10px;top:10px", before: "xx", want: "10,10 108x26", after: "40,2 20x20"},
		{attributes: "size=5", style: "position:absolute;inset:10px", before: "xx", want: "10,10 380x110", after: "40,2 20x20"},
		{attributes: "size=5", style: "width:50%", before: "xx", want: "40,0 208x26", after: "248,3 20x20"},
		{attributes: "size=5", style: "width:100%", before: "xx", want: "0,25 408x26", after: "0,53 20x20"},
		{attributes: "size=5", style: "width:max-content", before: "xx", want: "40,0 108x26", after: "148,3 20x20"},
		{attributes: "size=5", style: "width:fit-content", before: "xx", want: "40,0 108x26", after: "148,3 20x20"},
		{attributes: "size=5", style: "width:stretch;box-sizing:border-box", before: "xx", want: "0,25 400x26", after: "0,53 20x20"},
		{attributes: "size=5", style: "align-content:end;height:80px", before: "xx", want: "40,0 108x86", after: "148,33 20x20"},
		{attributes: "size=5", style: "align-content:start;height:80px", before: "xx", want: "40,0 108x86", after: "148,33 20x20"},
		{attributes: "size=5", style: "aspect-ratio:2", before: "xx", want: "40,0 108x56", after: "148,18 20x20"},
		{attributes: "size=5", style: "aspect-ratio:2;height:40px", before: "xx", want: "40,0 108x46", after: "148,13 20x20"},
		{attributes: "size=5", container: "display:flex", want: "0,0 108x26", after: "108,0 20x26"},
		{attributes: "size=5", style: "width:50%", container: "display:flex", want: "0,0 208x26", after: "208,0 20x26"},
		{attributes: "size=5", style: "flex:1", container: "display:flex", want: "0,0 380x26", after: "380,0 20x26"},
		{attributes: "size=5", style: "width:100%;height:50%", container: "display:flex", want: "0,0 380x26", after: "380,0 20x26"},
		{attributes: "size=5", container: "display:flex;height:90px", want: "0,0 108x90", after: "108,0 20x90"},
		{attributes: "size=5", style: "width:50%", container: "display:flex;height:90px", want: "0,0 208x90", after: "208,0 20x90"},
		{attributes: "size=5", style: "flex:1", container: "display:flex;height:90px", want: "0,0 380x90", after: "380,0 20x90"},
		{attributes: "size=5", style: "width:100%;height:50%", container: "display:flex;height:90px", want: "0,0 380x51", after: "380,0 20x90"},
		{attributes: "size=5", container: "display:flex;align-items:baseline", want: "0,0 108x26", after: "108,1 20x25"},
		{attributes: "size=5", style: "width:50%", container: "display:flex;align-items:baseline", want: "0,0 208x26", after: "208,1 20x25"},
		{attributes: "size=5", style: "flex:1", container: "display:flex;align-items:baseline", want: "0,0 380x26", after: "380,1 20x25"},
		{attributes: "size=5", style: "width:100%;height:50%", container: "display:flex;align-items:baseline", want: "0,0 380x26", after: "380,1 20x25"},
		{attributes: "size=5", container: "display:flex;align-items:center;height:90px", want: "0,32 108x26", after: "108,32.5 20x25"},
		{attributes: "size=5", style: "width:50%", container: "display:flex;align-items:center;height:90px", want: "0,32 208x26", after: "208,32.5 20x25"},
		{attributes: "size=5", style: "flex:1", container: "display:flex;align-items:center;height:90px", want: "0,32 380x26", after: "380,32.5 20x25"},
		{attributes: "size=5", style: "width:100%;height:50%", container: "display:flex;align-items:center;height:90px", want: "0,19.5 380x51", after: "380,32.5 20x25"},
		{attributes: "size=5", container: "display:flex;flex-direction:column", want: "0,0 400x26", after: "0,26 400x25"},
		{attributes: "size=5", style: "width:50%", container: "display:flex;flex-direction:column", want: "0,0 208x26", after: "0,26 400x25"},
		{attributes: "size=5", style: "flex:1", container: "display:flex;flex-direction:column", want: "0,0 400x26", after: "0,26 400x25"},
		{attributes: "size=5", style: "width:100%;height:50%", container: "display:flex;flex-direction:column", want: "0,0 408x26", after: "0,26 400x25"},
		{attributes: "size=5", container: "display:flex;width:60px", want: "0,0 108x26", after: "108,0 20x26"},
		{attributes: "size=5", style: "width:50%", container: "display:flex;width:60px", want: "0,0 38x26", after: "38,0 20x26"},
		{attributes: "size=5", style: "flex:1", container: "display:flex;width:60px", want: "0,0 108x26", after: "108,0 20x26"},
		{attributes: "size=5", style: "width:100%;height:50%", container: "display:flex;width:60px", want: "0,0 40x26", after: "40,0 20x26"},
		{attributes: "size=5", container: "display:flex;align-items:last baseline", want: "0,0 108x26", after: "108,1 20x25"},
		{attributes: "size=5", style: "width:50%", container: "display:flex;align-items:last baseline", want: "0,0 208x26", after: "208,1 20x25"},
		{attributes: "size=5", style: "flex:1", container: "display:flex;align-items:last baseline", want: "0,0 380x26", after: "380,1 20x25"},
		{attributes: "size=5", style: "width:100%;height:50%", container: "display:flex;align-items:last baseline", want: "0,0 380x26", after: "380,1 20x25"},
		{attributes: "size=5", container: "display:grid", want: "0,0 400x26", after: "0,26 400x25"},
		{attributes: "size=5", style: "width:50%", container: "display:grid", want: "0,0 208x26", after: "0,26 400x25"},
		{attributes: "size=5", style: "flex:1", container: "display:grid", want: "0,0 400x26", after: "0,26 400x25"},
		{attributes: "size=5", style: "width:100%;height:50%", container: "display:grid", want: "0,0 408x19", after: "0,26 400x25"},
		{attributes: "size=5", container: "display:grid;grid-template-columns:50px 1fr", want: "0,0 50x26", after: "50,0 350x26"},
		{attributes: "size=5", style: "width:50%", container: "display:grid;grid-template-columns:50px 1fr", want: "0,0 33x26", after: "50,0 350x26"},
		{attributes: "size=5", style: "flex:1", container: "display:grid;grid-template-columns:50px 1fr", want: "0,0 50x26", after: "50,0 350x26"},
		{attributes: "size=5", style: "width:100%;height:50%", container: "display:grid;grid-template-columns:50px 1fr", want: "0,0 58x19", after: "50,0 350x26"},
		{attributes: "size=5", container: "display:grid;height:90px", want: "0,0 400x45.5", after: "0,45.5 400x44.5"},
		{attributes: "size=5", style: "width:50%", container: "display:grid;height:90px", want: "0,0 208x45.5", after: "0,45.5 400x44.5"},
		{attributes: "size=5", style: "flex:1", container: "display:grid;height:90px", want: "0,0 400x45.5", after: "0,45.5 400x44.5"},
		{attributes: "size=5", style: "width:100%;height:50%", container: "display:grid;height:90px", want: "0,0 408x28.75", after: "0,45.5 400x44.5"},
		{attributes: "size=5", container: "display:grid;justify-items:start", want: "0,0 108x26", after: "0,26 20x25"},
		{attributes: "size=5", style: "width:50%", container: "display:grid;justify-items:start", want: "0,0 208x26", after: "0,26 20x25"},
		{attributes: "size=5", style: "flex:1", container: "display:grid;justify-items:start", want: "0,0 108x26", after: "0,26 20x25"},
		{attributes: "size=5", style: "width:100%;height:50%", container: "display:grid;justify-items:start", want: "0,0 408x19", after: "0,26 20x25"},
		{attributes: "size=5", container: "writing-mode:vertical-rl;height:300px", want: "0,0 26x108", after: "3,108 20x20"},
		{attributes: "size=5", style: "width:50%", container: "writing-mode:vertical-rl;height:300px", want: "0,0 26x108", after: "3,108 20x20"},
		{attributes: "size=5", style: "flex:1", container: "writing-mode:vertical-rl;height:300px", want: "0,0 26x108", after: "3,108 20x20"},
		{attributes: "size=5", style: "width:100%;height:50%", container: "writing-mode:vertical-rl;height:300px", want: "0,0 26x158", after: "3,158 20x20"},
		{attributes: "size=5", container: "width:min-content", want: "0,0 108x26", after: "0,28 20x20"},
		{attributes: "size=5", style: "width:50%", container: "width:min-content", want: "0,0 18x26", after: "0,28 20x20"},
		{attributes: "size=5", style: "flex:1", container: "width:min-content", want: "0,0 108x26", after: "0,28 20x20"},
		{attributes: "size=5", style: "width:100%;height:50%", container: "width:min-content", want: "0,0 28x26", after: "0,28 20x20"},
		{attributes: "size=5", container: "width:max-content", want: "0,0 108x26", after: "108,3 20x20"},
		{attributes: "size=5", style: "width:50%", container: "width:max-content", want: "0,0 72x26", after: "72,3 20x20"},
		{attributes: "size=5", style: "flex:1", container: "width:max-content", want: "0,0 108x26", after: "108,3 20x20"},
		{attributes: "size=5", style: "width:100%;height:50%", container: "width:max-content", want: "0,0 136x26", after: "0,28 20x20"},
		{attributes: "size=5", container: "display:inline-block", want: "0,0 108x26", after: "108,3 20x20"},
		{attributes: "size=5", style: "width:50%", container: "display:inline-block", want: "0,0 72x26", after: "72,3 20x20"},
		{attributes: "size=5", style: "flex:1", container: "display:inline-block", want: "0,0 108x26", after: "108,3 20x20"},
		{attributes: "size=5", style: "width:100%;height:50%", container: "display:inline-block", want: "0,0 136x26", after: "0,28 20x20"},
		{attributes: "size=5", container: "direction:rtl", want: "292,0 108x26", after: "272,3 20x20"},
		{attributes: "size=5", style: "width:50%", container: "direction:rtl", want: "192,0 208x26", after: "172,3 20x20"},
		{attributes: "size=5", style: "flex:1", container: "direction:rtl", want: "292,0 108x26", after: "272,3 20x20"},
		{attributes: "size=5", style: "width:100%;height:50%", container: "direction:rtl", want: "-8,0 408x26", after: "380,28 20x20"},
		{attributes: "size=5", container: "text-align:right", want: "272,0 108x26", after: "380,3 20x20"},
		{attributes: "size=5", style: "width:50%", container: "text-align:right", want: "172,0 208x26", after: "380,3 20x20"},
		{attributes: "size=5", style: "flex:1", container: "text-align:right", want: "272,0 108x26", after: "380,3 20x20"},
		{attributes: "size=5", style: "width:100%;height:50%", container: "text-align:right", want: "0,0 408x26", after: "380,28 20x20"},
		{attributes: "size=5", container: "columns:2", want: "0,0 108x26", after: "108,3 20x20"},
		{attributes: "size=5", style: "width:50%", container: "columns:2", want: "0,0 103x26", after: "103,3 20x20"},
		{attributes: "size=5", style: "flex:1", container: "columns:2", want: "0,0 108x26", after: "108,3 20x20"},
		{attributes: "size=5", style: "width:100%;height:50%", container: "columns:2", want: "0,0 198x26", after: "0,28 20x20"},
		{attributes: "size=5", container: "width:30px", want: "0,0 108x26", after: "0,28 20x20"},
		{attributes: "size=5", style: "width:50%", container: "width:30px", want: "0,0 23x26", after: "0,28 20x20"},
		{attributes: "size=5", style: "flex:1", container: "width:30px", want: "0,0 108x26", after: "0,28 20x20"},
		{attributes: "size=5", style: "width:100%;height:50%", container: "width:30px", want: "0,0 38x26", after: "0,28 20x20"},

		// A flex item with size containment has no automatic minimum size
		// (FlexLayoutAlgorithm::ShouldApplyAutoMinSize, core/layout/flex/
		// flex_layout_algorithm.cc:431-438 @
		// feb46ee808abee961e9321277b70b55697d3f8ad), a grid item has.
		{attributes: "size=5", style: "contain:size", container: "display:flex;width:50px", want: "0,0 50x26"},
		{attributes: "size=5", style: "contain:strict", container: "display:flex;width:50px", want: "0,0 50x26"},
		{attributes: "size=5", style: "container-type:size", container: "display:flex;width:50px", want: "0,0 50x26"},
		{attributes: "size=5", style: "contain:size;min-width:60px", container: "display:flex;width:50px", want: "0,0 68x26"},
		{attributes: "size=5", style: "contain:size;height:60px", container: "display:flex;flex-direction:column;width:200px;height:10px", want: "0,0 200x10"},
		{attributes: "size=5", style: "contain:content", container: "display:flex;width:50px", want: "0,0 108x26"},
		{attributes: "size=5", style: "contain:inline-size", container: "display:flex;width:50px", want: "0,0 108x26"},
		{attributes: "size=5", style: "contain:size", container: "display:grid;width:50px", want: "0,0 108x26"},
		{attributes: "size=5", style: "contain:size", container: "display:grid;grid-template-columns:50px", want: "0,0 50x26"},
	}
	for _, tc := range cases {
		for _, value := range []string{"", `value="abc"`} {
			field := `<input id=b ` + tc.attributes + ` ` + value + ` style="` + tc.style + `">`
			checkInputBox(t, inputButtonPage, tc.container, tc.before+field, tc.want, tc.after)
		}
	}
	// The types Blink calls text fields are all sized so, an unknown type too.
	for _, kind := range []string{"text", "search", "tel", "url", "email", "password", "foo"} {
		checkInputBox(t, inputButtonPage, "", `xx<input id=b size=5 type=`+kind+` value=12>`, "40,0 108x26", "148,3 20x20")
	}
}

// Where the text of a field is. want is the box around its ink in Chrome 159,
// empty without any.
func TestTextFieldTextPlacement(t *testing.T) {
	cases := []struct{ attributes, style, container, want string }{
		{attributes: "value=abc", want: "4,3 60x20"},
		{attributes: "value=abc", style: "width:200px;height:100px", want: "4,43 60x20"},
		{attributes: "value=abc", style: "padding:3px 5px 7px 9px;border-width:1px 2px 3px 4px", want: "13,4 60x20"},
		{attributes: "value=abc", style: "text-align:center", want: "174,3 60x20"},
		{attributes: "value=abc", style: "text-align:end;direction:rtl", want: "4,3 60x20"},
		{attributes: "value=abc", style: "line-height:60px", want: "4,23 60x20"},
		{attributes: "value=abc", style: "line-height:60px;height:30px", want: "4,8 60x20"},
		{attributes: "value=abc", style: "line-height:60px;height:80px", want: "4,33 60x20"},
		{attributes: "value=abc", style: "line-height:5px", want: "4,3 60x20"},
		{attributes: "value=abc", style: "line-height:10px;height:50px", want: "4,18 60x20"},
		{attributes: "value=abc", style: "line-height:3", want: "4,23 60x20"},
		{attributes: "value=abc", style: "line-height:60px;height:100%", want: "4,3 60x20"},
		{attributes: "value=abc", style: "font-size:32px;line-height:40px", want: "4,7 96x32"},
		{attributes: "value=abc", style: "writing-mode:vertical-rl;height:120px", want: "3,4 20x60"},
		{attributes: "value=abc", style: "writing-mode:vertical-lr;height:120px;width:90px", want: "38,4 20x60"},
		{attributes: "value=abc", style: "writing-mode:vertical-rl;height:120px;width:90px", want: "38,4 20x60"},
		{attributes: "value=abc", style: "align-content:end;height:80px", want: "4,33 60x20"},
		{attributes: "value=abc", style: "align-content:start;height:80px", want: "4,33 60x20"},
		{attributes: "value=abc", style: "display:flex;height:80px", want: "4,33 60x20"},
		{attributes: "value=abc", style: "display:grid;height:80px;width:200px", want: "4,33 60x20"},
		{attributes: "value=abc", style: "position:absolute;inset:10px", want: "14,55 60x20"},
		{attributes: "value=abc", style: "text-indent:20px", want: "24,3 60x20"},
		{attributes: "value=abc", style: "appearance:none;height:50px", want: "4,18 60x20"},
		{attributes: "value=abc", style: "box-sizing:border-box;width:100px;height:40px", want: "4,10 60x20"},
		{attributes: "value=abc", style: "text-transform:uppercase", want: "4,3 60x20"},
		{attributes: "value=abc", style: "vertical-align:top", want: "4,3 60x20"},
		{attributes: "value=abc", style: "min-height:80px", want: "4,33 60x20"},
		{attributes: "value=abc", style: "aspect-ratio:2;width:100px", want: "4,18 60x20"},
		{attributes: "value=abc", style: "border:0;padding:0", want: "0,2 60x20"},
		{attributes: "value=abc", style: "user-select:none", want: "4,3 60x20"},
		{attributes: "type=text value=12 size=5", want: "4,3 40x20"},
		{attributes: "type=search value=12 size=5", want: "4,3 40x20"},
		{attributes: "type=tel value=12 size=5", want: "4,3 40x20"},
		{attributes: "type=url value=12 size=5", want: "4,3 40x20"},
		{attributes: "type=email value=12 size=5", want: "4,3 40x20"},
		{attributes: "type=password value=12 size=5", want: "4,3 40x20"},
		{attributes: "type=foo value=12 size=5", want: "4,3 40x20"},
		{attributes: "type=number value=12 size=5", want: "4,3 40x20"},
		{attributes: `value="a b"`, want: "4,3 60x20"},
		{attributes: `value="a&#10;&#13;b"`, want: "4,3 40x20"},
		{attributes: "type=number value=abc", want: ""},
		{attributes: "type=number value=1e2", want: "4,3 60x20"},
		{attributes: `type=number value=" 5"`, want: ""},
		{attributes: `type=password value="a&#x301;bc"`, want: "4,3 60x20"},
		{attributes: `type=password value="&#x1f600;b"`, want: "4,3 40x20"},
		{attributes: `type=password value="a b"`, want: "4,3 60x20"},
		{attributes: `type=email value=" a "`, want: "4,3 20x20"},
		{attributes: `type=url value=" a "`, want: "4,3 20x20"},
		{attributes: `type=email multiple value=" a , b "`, want: "4,3 60x20"},
		{attributes: "disabled value=abc", want: "4,3 60x20"},
		{attributes: "readonly value=abc", want: "4,3 60x20"},
		{attributes: "value=abc", container: "direction:rtl", want: "336,3 60x20"},
		{attributes: "value=abc", style: "width:200px", container: "direction:rtl", want: "336,3 60x20"},
		{attributes: "value=abc", style: "text-align:right;width:200px", want: "144,3 60x20"},
		{attributes: "value=abc", style: "text-align:end;width:200px", want: "144,3 60x20"},
		{attributes: "value=abc", style: "text-align:end;direction:rtl;width:200px", want: "4,3 60x20"},
		{attributes: "value=abc", style: "direction:rtl;width:200px", want: "144,3 60x20"},
		{attributes: "value=abc", style: "unicode-bidi:bidi-override;direction:rtl;width:200px", want: "144,3 60x20"},
		{attributes: "type=tel value=12 dir=rtl", style: "width:200px", want: "164,3 40x20"},
		{attributes: "value=abc", container: "text-align:right", want: "4,3 60x20"},
		{attributes: "value=abc", container: "writing-mode:vertical-rl;height:120px", want: "3,4 20x60"},
		{attributes: "value=abc", container: "display:flex;height:90px", want: "4,35 60x20"},
		{attributes: "value=abc", container: "display:grid;height:90px", want: "4,35 60x20"},
		{attributes: "value=abc", container: "display:flex;width:60px", want: "4,3 60x20"},
		{attributes: "value=abc", container: "letter-spacing:9px;text-transform:uppercase;text-indent:30px;word-spacing:9px", want: "34,3 60x20"},
	}
	for _, tc := range cases {
		field := `<input id=b ` + tc.attributes + ` style="` + tc.style + `">`
		t.Run(tc.container+"/"+field, func(t *testing.T) {
			fl := layoutFallbackHTML(t, inputButtonPage(tc.container, field), nil)
			var got string
			for _, b := range collectTextBoxes(findBox(fl.root, byID("b")), nil) {
				if got != "" {
					t.Errorf("a second text %q at %s", b.Text, boxRect(b))
				}
				got = boxRect(b)
			}
			if got != tc.want {
				t.Errorf("the text is at %q, Chrome 159 has %q", got, tc.want)
			}
		})
	}
}

// A field's width goes by the average and the widest character of its font,
// and by the width of its "0" when the font's average is not to be used
// (LayoutTextControl::HasValidAvgCharWidth, core/layout/forms/
// layout_text_control.cc:95-190 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// The widths are Chrome 159's, of the content with size=20 and size=1. A
// variable font has the same ones wherever its axes are.
func TestTextFieldWidthByFont(t *testing.T) {
	faces := fontFaceRule("DejaVu Sans", "DejaVuSans.ttf", "") + fontFaceRule("Noto Serif", notoSerifVF, "")
	for _, tc := range []struct {
		family, size string
		twenty, one  float64
	}{
		{"Ahem", "13.3333px", 262, 14}, {"Ahem", "16px", 320, 16}, {"Ahem", "48px", 944, 48},
		{"Liberation Sans", "13.3333px", 177, 25}, {"Liberation Sans", "20px", 265, 37}, {"Liberation Sans", "48px", 621, 89},
		{"Liberation Serif", "13.3333px", 164, 24}, {"Liberation Serif", "20px", 245, 36}, {"Liberation Serif", "10px", 123, 18},
		{"Liberation Mono", "13.3333px", 168, 16}, {"Liberation Mono", "16px", 210, 20}, {"Liberation Mono", "20px", 253, 24},
		{"DejaVu Sans", "13.3333px", 171, 38}, {"DejaVu Sans", "16px", 200, 45}, {"DejaVu Sans", "10px", 125, 28},
		{"Noto Serif", "13.3333px", 199, 47}, {"Noto Serif", "20px", 298, 70},
		{"Noto Serif", "20px;font-variation-settings:'wdth' 62.5", 298, 70}, {"Noto Serif", "20px;font-variation-settings:'wght' 900", 298, 70},
	} {
		t.Run(tc.family+" "+tc.size, func(t *testing.T) {
			style := `style="padding:0;border:0;font-family:'` + tc.family + `';font-size:` + tc.size + `"`
			root := layoutWithFontFaces(t, faces, inputButtonPage("width:2000px", `<input id=twenty `+style+`><input id=one size=1 `+style+`>`))
			for id, want := range map[string]float64{"twenty": tc.twenty, "one": tc.one} {
				if got := findBoxByID(root, id).Width; got != want {
					t.Errorf("%s: the field is %v wide, Chrome 159 has %v", id, got, want)
				}
			}
		})
	}
}

// No fragment has the value of a password field: its text is a mark for each
// character (LayoutText::SecureText, core/layout/layout_text.cc:922 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestPasswordIsInNoFragment(t *testing.T) {
	for _, tc := range []struct{ value, want string }{
		{"secret", "••••••"}, {"a b", "•••"}, {"a\u0301bc", "•••"}, {"\U0001f600b", "••"}, {"", ""},
	} {
		for _, style := range []string{"", "text-transform:uppercase", "-webkit-text-security:none", "appearance:none"} {
			fl := layoutFallbackHTML(t, inputButtonPage("", `<input id=b type=password style="`+style+`" value="`+tc.value+`">`), nil)
			var got string
			for _, b := range collectTextBoxes(findBox(fl.root, byID("b")), nil) {
				got += b.Text
			}
			if got != tc.want {
				t.Errorf("value %q, style %q: the text is %q, want %q", tc.value, style, got, tc.want)
			}
		}
	}
}

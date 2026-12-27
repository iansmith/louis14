package layout

import (
	"fmt"
	"strings"
	"testing"
)

// inputButtonPage is the page of an input button in a containing block of
// 400x130 pixels, in which the text is 20px Ahem on lines of 25px. content is
// that of a div with the style container.
func inputButtonPage(container, content string) string {
	return `<!DOCTYPE html><style>
		body { margin: 0; font: 20px/25px Ahem }
		body > div { position: relative; width: 400px; height: 130px }
		input, button { font: 20px Ahem }
		.before::before, .before::after { content: "XX" }
		.letter::first-letter, .line::first-line { font-size: 40px }
		.marker::marker { content: "MM" }
	</style><body><div><div style="` + container + `">` + content + `</div></div></body>`
}

// An <input type=button|submit|reset> is a block container of its label, a
// text in its user-agent shadow tree (BaseButtonInputType::
// CreateShadowSubtree and ::CreateLayoutObject, core/html/forms/
// base_button_input_type.cc:56-60 and :86-89 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). want is the button's border box,
// after that of the text that follows it, both in Chrome 159.
func TestInputButtonBox(t *testing.T) {
	cases := []struct{ kind, attributes, style, container, before, want, after string }{
		// The label: the value as it is, white space and newlines too, or the type's own text.
		{want: "0,0 16x26"},
		{attributes: `value=""`, want: "0,0 16x26"},
		{attributes: `value="abc"`, want: "0,0 76x26"},
		{attributes: `value="a   b"`, want: "0,0 116x26"},
		{attributes: `value="   "`, want: "0,0 76x26"},
		{attributes: `value="a&#10;bcd"`, want: "0,0 76x46"},
		{attributes: `value="&#10;"`, want: "0,0 16x26"},
		{attributes: `value="a&#10;"`, want: "0,0 36x26"},
		{kind: "submit", want: "0,0 136x26"},
		{kind: "submit", attributes: `value=""`, want: "0,0 16x26"},
		{kind: "reset", want: "0,0 116x26"},
		{kind: "reset", attributes: `value=""`, want: "0,0 16x26"},

		// A size the author sets; other attributes of <input> set none.
		{attributes: `value="abc"`, style: "width:100px;height:80px", want: "0,0 100x80"},
		{attributes: `value=""`, style: "width:30px", want: "0,0 30x26"},
		{attributes: `value="abc"`, style: "min-width:100px", want: "0,0 100x26"},
		{attributes: `value="abc"`, style: "max-width:30px", want: "0,0 30x26"},
		{attributes: `value="abc"`, style: "width:0;height:0", want: "0,0 16x6"},
		{attributes: `value="abc"`, style: "box-sizing:content-box;width:100px;height:50px", want: "0,0 116x56"},
		{attributes: `value="abc"`, style: "width:50%", before: "xx", want: "40,0 200x26", after: "240,3 20x20"},
		{attributes: `value="abc" size=30`, want: "0,0 76x26"},
		{attributes: `value="abc" width=100 height=80`, want: "0,0 76x26"},

		// An empty button is as tall as a line, and has that line's baseline. With the theme's look the line is always normal, else line-height counts.
		{attributes: `value="abc"`, style: "width:100px", before: "xx", want: "40,0 100x26", after: "140,3 20x20"},
		{attributes: `value=""`, style: "width:100px", before: "xx", want: "40,0 100x26", after: "140,3 20x20"},
		{attributes: `value="abc"`, style: "height:80px", before: "xx", want: "40,0 76x80", after: "116,30 20x20"},
		{attributes: `value=""`, style: "height:80px", before: "xx", want: "40,0 16x80", after: "56,30 20x20"},
		{attributes: `value="abc"`, style: "line-height:60px", before: "xx", want: "40,0 76x26", after: "116,3 20x20"},
		{attributes: `value=""`, style: "line-height:60px", before: "xx", want: "40,0 16x26", after: "56,3 20x20"},
		{attributes: `value="abc"`, style: "line-height:60px;background:white", before: "xx", want: "40,0 76x66", after: "116,23 20x20"},
		{attributes: `value=""`, style: "line-height:60px;background:white", before: "xx", want: "40,0 16x66", after: "56,23 20x20"},
		{attributes: `value=""`, style: "line-height:60px;border:1px solid", before: "xx", want: "40,0 14x64", after: "54,22 20x20"},
		{attributes: `value=""`, style: "line-height:3;border-radius:3px", before: "xx", want: "40,0 16x66", after: "56,23 20x20"},
		{attributes: `value="abc"`, style: "line-height:60px;appearance:none", before: "xx", want: "40,0 76x66", after: "116,23 20x20"},
		{attributes: `value=""`, style: "line-height:60px;appearance:none", before: "xx", want: "40,0 16x66", after: "56,23 20x20"},
		{attributes: `value=""`, style: "line-height:3;background-image:none", before: "xx", want: "40,0 16x66", after: "56,23 20x20"},
		{attributes: `value="abc"`, style: "line-height:60px;background-repeat:no-repeat", before: "xx", want: "40,0 76x26", after: "116,3 20x20"},
		{attributes: `value="abc"`, style: "line-height:60px;background:revert", before: "xx", want: "40,0 76x26", after: "116,3 20x20"},
		{attributes: `value="abc"`, style: "line-height:60px;border-inline-start-color:red", before: "xx", want: "40,0 76x66", after: "116,23 20x20"},
		{attributes: `value="abc"`, style: "padding:0;border:0", before: "xx", want: "40,2 60x20", after: "100,2 20x20"},
		{attributes: `value=""`, style: "padding:0;border:0", before: "xx", want: "40,2 0x20", after: "40,2 20x20"},
		{attributes: `value="abc"`, style: "padding:10px", before: "xx", want: "40,0 84x44", after: "124,12 20x20"},
		{attributes: `value=""`, style: "padding:10px", before: "xx", want: "40,0 24x44", after: "64,12 20x20"},
		{attributes: `value="abc"`, style: "font-size:32px", before: "xx", want: "40,0 112x38", after: "152,13 20x20"},
		{attributes: `value=""`, style: "font-size:32px", before: "xx", want: "40,0 16x38", after: "56,13 20x20"},

		// Writing modes.
		{attributes: `value="abc"`, style: "writing-mode:vertical-rl", before: "xx", want: "40,0 26x76", after: "66,52 20x20"},
		{attributes: `value=""`, style: "writing-mode:vertical-rl", before: "xx", want: "40,10 26x16", after: "66,2 20x20"},
		{attributes: `value="abc"`, style: "writing-mode:vertical-lr", before: "xx", want: "40,0 26x76", after: "66,52 20x20"},
		{attributes: `value=""`, style: "writing-mode:vertical-lr", before: "xx", want: "40,10 26x16", after: "66,2 20x20"},
		{attributes: `value="abc"`, style: "writing-mode:vertical-rl;height:120px;width:90px", want: "0,0 90x120"},
		{attributes: `value=""`, style: "writing-mode:vertical-rl;height:120px;width:90px", want: "0,0 90x120"},

		// Whatever the display, the box is a block container, inline or not.
		{attributes: `value="abc"`, style: "display:block", want: "0,0 76x26"},
		{attributes: `value="abc"`, style: "display:inline", before: "xx", want: "40,0 76x26", after: "116,3 20x20"},
		{attributes: `value=""`, style: "display:inline", before: "xx", want: "40,0 16x26", after: "56,3 20x20"},
		{attributes: `value="abc"`, style: "display:flex", before: "xx", want: "0,25 76x26", after: "0,53 20x20"},
		{attributes: `value=""`, style: "display:flex", before: "xx", want: "0,25 16x26", after: "0,53 20x20"},
		{attributes: `value="abc"`, style: "display:grid", before: "xx", want: "0,25 76x26", after: "0,53 20x20"},
		{attributes: `value="abc"`, style: "display:inline-grid", before: "xx", want: "40,0 76x26", after: "116,3 20x20"},
		{attributes: `value="abc"`, style: "display:table", before: "xx", want: "0,25 76x26", after: "0,53 20x20"},
		{attributes: `value="abc"`, style: "display:inline-table", before: "xx", want: "40,0 76x26", after: "116,3 20x20"},
		{attributes: `value="abc"`, style: "display:table-cell", before: "xx", want: "40,0 76x26", after: "116,3 20x20"},
		{attributes: `value="abc"`, style: "display:list-item", before: "xx", want: "0,25 76x26", after: "0,53 20x20"},
		{attributes: `value="abc"`, style: "display:inline-flex;appearance:none", before: "xx", want: "40,0 76x26", after: "116,3 20x20"},
		{attributes: `value="abc"`, style: "display:inline;appearance:none", before: "xx", want: "40,0 76x26", after: "116,3 20x20"},
		{attributes: `value=""`, style: "display:inline;appearance:none", before: "xx", want: "40,0 16x26", after: "56,3 20x20"},
		{attributes: `value="abc"`, style: "display:table;appearance:none", before: "xx", want: "0,25 76x26", after: "0,53 20x20"},
		{attributes: `value="abc"`, style: "display:table-cell;appearance:none", before: "xx", want: "0,25 76x26", after: "0,53 20x20"},
		{attributes: `value=""`, style: "display:table-cell;appearance:none", before: "xx", want: "0,25 16x26", after: "0,53 20x20"},
		{attributes: `value="abc"`, style: "display:list-item;appearance:none", before: "xx", want: "0,25 76x26", after: "0,53 20x20"},

		// Out of flow and floating.
		{attributes: `value="abc"`, style: "float:left", before: "xx", want: "0,0 76x26", after: "116,2 20x20"},
		{attributes: `value=""`, style: "float:left", before: "xx", want: "0,0 16x26", after: "56,2 20x20"},
		{attributes: `value="abc"`, style: "position:absolute;inset:10px", want: "10,10 380x110"},
		{attributes: `value=""`, style: "position:absolute;inset:10px", want: "10,10 380x110"},
		{attributes: `value="abc"`, style: "position:absolute;top:10px;bottom:10px;width:50px", want: "0,10 50x110"},
		{attributes: `value="abc"`, style: "position:absolute;inset:10px;width:50px;height:50px;margin:auto", want: "175,40 50x50"},
		{attributes: `value=""`, style: "position:absolute;inset:10px;width:50px;height:50px;margin:auto", want: "175,40 50x50"},

		// Containment, aspect-ratio and alignment.
		{attributes: `value="abc"`, style: "contain:size", want: "0,0 16x6"},
		{attributes: `value="abc"`, style: "contain:layout", before: "xx", want: "40,0 76x26", after: "116,7 20x20"},
		{attributes: `value=""`, style: "contain:layout", before: "xx", want: "40,0 16x26", after: "56,7 20x20"},
		{attributes: `value="abc"`, style: "contain:strict", before: "xx", want: "40,15 16x6", after: "56,2 20x20"},
		{attributes: `value="abc"`, style: "aspect-ratio:1", want: "0,0 76x76"},
		{attributes: `value="abc"`, style: "align-content:end;height:80px", before: "xx", want: "40,0 76x80", after: "116,30 20x20"},
		{attributes: `value="abc"`, style: "align-content:start;height:80px", before: "xx", want: "40,0 76x80", after: "116,30 20x20"},

		// White space the author lets collapse.
		{attributes: `value="a   b"`, style: "white-space:normal", want: "0,0 76x26"},
		{attributes: `value=" a "`, style: "white-space:normal", want: "0,0 36x26"},
		{attributes: `value="a   b"`, style: "white-space:normal;width:60px", want: "0,0 60x46"},
		{attributes: `value="a b c d"`, style: "white-space:normal;width:60px", want: "0,0 60x86"},
		{attributes: `value="a&#10;b"`, style: "white-space:normal;width:60px", want: "0,0 60x46"},
		{attributes: `value="a&#10;b"`, style: "white-space:pre-line", want: "0,0 36x46"},

		// Flex and grid items.
		{attributes: `value="abc"`, container: "display:flex", want: "0,0 76x26", after: "76,0 20x26"},
		{attributes: `value=""`, container: "display:flex", want: "0,0 16x26", after: "16,0 20x26"},
		{attributes: `value="abc"`, style: "flex:1", container: "display:flex", want: "0,0 380x26", after: "380,0 20x26"},
		{attributes: `value=""`, container: "display:flex;align-items:center", want: "0,0 16x26", after: "16,0.5 20x25"},
		{attributes: `value="abc"`, container: "display:flex;align-items:baseline", want: "0,0 76x26", after: "76,1 20x25"},
		{attributes: `value=""`, container: "display:flex;align-items:baseline", want: "0,0 16x26", after: "16,1 20x25"},
		{attributes: `value=""`, container: "display:flex;flex-direction:column", want: "0,0 400x26", after: "0,26 400x25"},
		{attributes: `value="abc"`, container: "display:flex;width:50px", want: "0,0 76x26"},
		{attributes: `value="abc"`, style: "flex:1", container: "display:flex;width:50px", want: "0,0 76x26", after: "76,0 20x26"},
		{attributes: `value="abc"`, style: "height:50%;width:50%", container: "display:grid", want: "0,0 200x13"},
		{attributes: `value="abc"`, container: "display:grid", want: "0,0 400x26", after: "0,26 400x25"},
		{attributes: `value=""`, container: "display:grid", want: "0,0 400x26", after: "0,26 400x25"},
		{attributes: `value="abc"`, container: "display:grid;justify-items:center;align-items:center", want: "162,0 76x26", after: "190,26 20x25"},
		{attributes: `value=""`, container: "display:grid;justify-items:center;align-items:center", want: "192,0 16x26", after: "190,26 20x25"},
		{attributes: `value="abc"`, style: "height:50%;width:50%", container: "display:grid;justify-items:center;align-items:center", want: "100,6.5 200x13"},
		{attributes: `value="abc"`, container: "writing-mode:vertical-lr;display:flex", want: "0,0 26x76", after: "0,76 26x20"},

		// Other containers.
		{attributes: `value="abc"`, container: "writing-mode:vertical-rl", want: "0,0 26x76", after: "3,76 20x20"},
		{attributes: `value=""`, container: "writing-mode:vertical-rl", want: "0,0 26x16", after: "3,16 20x20"},
		{attributes: `value="abc"`, container: "float:left", want: "0,0 76x26", after: "76,3 20x20"},
		{attributes: `value=""`, container: "float:left", want: "0,0 16x26", after: "16,3 20x20"},
		{attributes: `value="abc"`, container: "direction:rtl", want: "324,0 76x26", after: "304,3 20x20"},
		{attributes: `value=""`, container: "direction:rtl", want: "384,0 16x26", after: "364,3 20x20"},

		// No generated content, no ::first-letter and no ::first-line.
		{attributes: `value="abc" class=before`, want: "0,0 76x26"},
		{attributes: `value="abc" class=letter`, want: "0,0 76x26"},
		{attributes: `value="abc" class=line`, want: "0,0 76x26"},
		{attributes: `value="abc" class=marker`, style: "display:list-item", want: "0,0 76x26"},
	}
	for _, tc := range cases {
		kind := tc.kind
		if kind == "" {
			kind = "button"
		}
		button := `<input type=` + kind + ` id=b ` + tc.attributes + ` style="` + tc.style + `">`
		checkInputBox(t, inputButtonPage, tc.container, tc.before, button, tc.want, tc.after)
	}
}

// checkInputBox lays out page(container, before + input) and compares the
// border box of the input, whose id is b, with want and, unless after is
// empty, that of a text put behind it with after, both from Chrome 159.
func checkInputBox(t *testing.T, page func(container, content string) string, container, before, input, want, after string) {
	t.Helper()
	t.Run(container+"/"+before+input, func(t *testing.T) {
		content := before + input
		if after != "" {
			content += `<span id=after>y</span>`
		}
		fl := layoutFallbackHTML(t, page(container, content), nil)
		if got := boxRect(findBox(fl.root, byID("b"))); got != want {
			t.Errorf("the input is at %s, Chrome 159 has %s", got, want)
		}
		if after == "" {
			return
		}
		if got := boxRect(findBox(fl.root, byID("after"))); got != after {
			t.Errorf("the text after it is at %s, Chrome 159 has %s", got, after)
		}
	})
}

// The label is where the text of a <button> with that text is. An input button
// lays its label out as a block container whatever its display, a <button>
// with display: flex as a flex item, so that one is compared with a block.
func TestInputButtonLabelPlacement(t *testing.T) {
	labels := func(t *testing.T, button string) []string {
		t.Helper()
		fl := layoutFallbackHTML(t, inputButtonPage("", button), nil)
		var labels []string
		for _, b := range collectTextBoxes(findBox(fl.root, byID("b")), nil) {
			labels = append(labels, b.Text+" "+boxRect(b))
		}
		return labels
	}
	for _, style := range []string{
		"", "width:200px;height:100px", "width:200px;text-align:right", "height:100px;align-content:end",
		"width:20px", "padding:3px 5px 7px 9px;border-width:1px 2px 3px 4px",
		"writing-mode:vertical-rl;width:90px;height:120px", "direction:rtl;width:200px;text-align:start",
		"white-space:normal;width:70px", "display:flex;width:200px;height:100px",
		"position:absolute;inset:10px",
	} {
		t.Run(style, func(t *testing.T) {
			got := labels(t, `<input type=button id=b value="ab c" style="`+style+`">`)
			buttonStyle := strings.Replace(style, "display:flex", "display:block", 1)
			want := labels(t, `<button id=b style="white-space:pre;`+buttonStyle+`">ab c</button>`)
			if len(want) == 0 || fmt.Sprint(got) != fmt.Sprint(want) {
				t.Errorf("label at %q, that of a <button> at %q", got, want)
			}
		})
	}
}

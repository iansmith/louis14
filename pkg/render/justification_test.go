package render_test

import (
	"image"
	"strings"
	"testing"

	"louis14/pkg/render"
)

// justificationPaintCase is a block 200px wide of the given style in 20px Ahem
// without a color, and where along its line Chrome 159 paints red, its
// decorations or its text, and lime, its backgrounds. The characters from
// selected[0] up to selected[1] of its first text are highlighted in lime. In
// the content "[]" is an inline-block 20px wide.
type justificationPaintCase struct {
	name, style, content string
	firstLine            bool // its first line is in capitals
	selected             [2]int
	red, lime            [][2]int
}

func checkJustificationPaint(t *testing.T, cases []justificationPaintCase) {
	t.Helper()
	for _, c := range cases {
		class := ""
		if c.firstLine {
			class = "first"
		}
		kinds := []string{""}
		if c.selected != [2]int{} {
			kinds = []string{"selection", "highlight"}
		}
		for _, kind := range kinds {
			t.Run(strings.TrimSuffix(c.name+"/"+kind, "/"), func(t *testing.T) {
				doc := render.ParsePage(t, `<!DOCTYPE html><style>body{margin:0;background:white}`+
					`#d{position:absolute;top:20px;left:0;width:200px;font:20px/20px Ahem;color:transparent;text-align-last:justify}`+
					`::selection,::highlight(h){background:lime;color:transparent}`+
					`.first::first-line{text-transform:uppercase}</style><div id=d class="`+class+`" style="`+c.style+`">`+
					strings.ReplaceAll(c.content, "[]", `<i style="display:inline-block;width:20px;height:1px"></i>`)+`</div>`)
				if kind != "" {
					highlightRange(doc, kind, render.CaretTextNode(doc.Root.ElementByID("d"), false), c.selected[0], c.selected[1])
				}
				img, _ := render.RenderDocument(t, doc, 260, 60, render.WithEditingState())
				assertSpans(t, colorSpans(img, canvasRed, false, 0, 60), c.red)
				lime := c.lime
				if kind == "highlight" && strings.Contains(c.content, "&#9;") {
					// The tabs are what is selected, and a custom highlight
					// paints nothing over them.
					lime = nil
				}
				assertSpans(t, colorSpans(img, inlineLayerLime, false, 0, 60), lime)
			})
		}
	}
}

// TestJustification_Decorations checks that the lines and the background of a
// justified text cover the space it is given, that underlines skip the ink of
// its glyphs where they are, and that an emphasis mark is over the middle of its
// character and the space the character is given.
func TestJustification_Decorations(t *testing.T) {
	const (
		skipInk        = `text-decoration:underline 4px red;text-underline-offset:0`
		underline      = skipInk + `;text-decoration-skip-ink:none`
		emphasis       = `text-emphasis:'I' red`
		interCharacter = `;text-justify:inter-character`
	)
	checkJustificationPaint(t, []justificationPaintCase{
		{name: "underline", style: underline, content: "字字X字", red: [][2]int{{0, 200}}},
		{name: "underline of a part", content: `字<u style="` + underline + `">字</u>字`, red: [][2]int{{90, 180}}},
		{name: "ink", style: skipInk, content: "XX X X", red: [][2]int{{44, 96}, {124, 176}}},
		{name: "ink, inter-character", style: skipInk + interCharacter, content: "XXX", red: [][2]int{{24, 86}, {114, 176}}},
		{name: "ink, space before a character", style: skipInk + interCharacter, content: "X[]X", red: [][2]int{{24, 90}, {110, 176}}},
		{name: "ink, right to left", style: skipInk, content: "<bdo dir=rtl>XX X X</bdo>", red: [][2]int{{24, 76}, {104, 156}}},
		{name: "background", content: `字<span style="background:lime">X X</span>字`, lime: [][2]int{{53, 147}}},

		{name: "emphasis", style: emphasis, content: "字字字", red: [][2]int{{40, 50}, {130, 140}, {185, 195}}},
		{name: "emphasis, inter-character", style: emphasis + interCharacter, content: "XXX", red: [][2]int{{40, 50}, {130, 140}, {185, 195}}},
		{name: "emphasis, spaces", style: emphasis, content: "XX X", red: [][2]int{{5, 15}, {25, 35}, {185, 195}}},
		{name: "emphasis, space before a character", style: emphasis + interCharacter, content: "X[]X", red: [][2]int{{40, 50}, {150, 160}}},
		{name: "emphasis, right to left", style: emphasis, content: "<bdo dir=rtl>字字X字</bdo>", red: [][2]int{{25, 35}, {65, 75}, {125, 135}, {185, 195}}},
		{name: "emphasis, letter-spacing", style: emphasis + `;letter-spacing:10px`, content: "字字字", red: [][2]int{{33, 43}, {118, 128}, {175, 185}}},
	})
}

// TestJustification_Highlights checks which part of a justified text a
// selection and a custom highlight cover.
func TestJustification_Highlights(t *testing.T) {
	const interCharacter = `text-justify:inter-character`
	checkJustificationPaint(t, []justificationPaintCase{
		{name: "ideographs", content: "字字X字", selected: [2]int{1, 3}, lime: [][2]int{{60, 140}}},
		{name: "space", content: "XX X X", selected: [2]int{1, 3}, lime: [][2]int{{20, 100}}},
		{name: "start", style: interCharacter, content: "XXXX", selected: [2]int{0, 2}, lime: [][2]int{{0, 120}}},
		{name: "end", style: interCharacter, content: "XXXX", selected: [2]int{3, 4}, lime: [][2]int{{180, 200}}},
		{name: "emphasis", style: `text-emphasis:'I' red`, content: "字字字", selected: [2]int{1, 2},
			red: [][2]int{{40, 50}, {130, 140}, {185, 195}}, lime: [][2]int{{90, 180}}},
		{name: "right to left", style: `direction:rtl`, content: "<bdo dir=rtl>XX X X</bdo>", selected: [2]int{1, 3}, lime: [][2]int{{100, 180}}},
		{name: "small capitals", style: interCharacter + `;font-variant-caps:small-caps`, content: "XXXX", selected: [2]int{1, 3}, lime: [][2]int{{60, 180}}},
		{name: "tab, no space left", style: `white-space:pre;tab-size:3`, content: "X&#9;&#9;&#9;X", selected: [2]int{2, 3}, lime: [][2]int{{60, 120}}},
		{name: "last tab", style: `white-space:pre;tab-size:1`, content: "X&#9;&#9;&#9;", selected: [2]int{2, 3}, lime: [][2]int{{100, 180}}},
		{name: "first tab", style: `white-space:pre;tab-size:1`, content: "X&#9;&#9;&#9;", selected: [2]int{1, 2}, lime: [][2]int{{20, 100}}},
	})
}

// TestJustification_TextFitTabs checks which part of the tabs of a text that
// text-fit made larger a selection covers.
func TestJustification_TextFitTabs(t *testing.T) {
	const grow = textFitGrow + `white-space:pre;tab-size:2;text-align-last:auto`
	checkJustificationPaint(t, []justificationPaintCase{
		{name: "last tab", style: grow, content: "X&#9;&#9;X", selected: [2]int{2, 3}, lime: [][2]int{{60, 100}}},
		{name: "first tab", style: grow, content: "X&#9;&#9;X", selected: [2]int{1, 2}, lime: [][2]int{{40, 60}}},
		{name: "tab at the start", style: grow, content: "&#9;&#9;X", selected: [2]int{0, 1}, lime: [][2]int{{0, 40}}},
		{name: "right to left", style: grow + `;direction:rtl`, content: "X&#9;&#9;X", selected: [2]int{1, 2}, lime: [][2]int{{120, 160}}},
		{name: "justified", style: grow + `;text-align-last:justify`, content: "X&#9;&#9;X", selected: [2]int{2, 3}, lime: [][2]int{{90, 180}}},
	})
}

// TestJustification_Characters checks where the characters of a justified text
// are painted, those too that are not painted from their shape result yet but
// as strings: the text of a first line in another case, and small capitals. The
// small capitals are of capital letters, as layout does not know yet that those
// of lowercase letters are smaller.
func TestJustification_Characters(t *testing.T) {
	const (
		interCharacter = ";text-justify:inter-character"
		smallCaps      = ";font-variant-caps:small-caps"
	)
	thirds := [][2]int{{0, 20}, {90, 110}, {180, 200}}
	afterBox := [][2]int{{0, 20}, {180, 200}}
	checkJustificationPaint(t, []justificationPaintCase{
		{name: "spaces", style: `color:red`, content: "XX X X", red: [][2]int{{0, 40}, {100, 120}, {180, 200}}},
		{name: "inter-character", style: `color:red` + interCharacter, content: "XXX", red: thirds},
		{name: "space before a character", style: `color:red` + interCharacter, content: "X[]X", red: afterBox},
		{name: "first line, spaces", style: `color:red`, firstLine: true, content: "xx x x", red: [][2]int{{0, 40}, {100, 120}, {180, 200}}},
		{name: "first line, inter-character", style: `color:red` + interCharacter, firstLine: true, content: "xxx", red: thirds},
		{name: "first line, space before a character", style: `color:red` + interCharacter, firstLine: true, content: "x[]x", red: afterBox},
		{name: "first line, right to left", style: `color:red`, firstLine: true, content: "<bdo dir=rtl>xx x x</bdo>", red: [][2]int{{0, 20}, {80, 100}, {160, 200}}},
		{name: "small capitals, inter-character", style: `color:red` + smallCaps + interCharacter, content: "XXX", red: thirds},
		{name: "small capitals, spaces", style: `color:red` + smallCaps, content: "XX X", red: [][2]int{{0, 40}, {180, 200}}},
		{name: "small capitals, space before a character", style: `color:red` + smallCaps + interCharacter, content: "X[]X", red: afterBox},
	})
}

// TestJustification_CaretPositions checks where the caret is in justified text.
func TestJustification_CaretPositions(t *testing.T) {
	const (
		justified      = "width:200px;text-align-last:justify"
		interCharacter = justified + ";text-justify:inter-character"
		block          = `<i style="display:inline-block;width:20px;height:1px"></i>`
	)
	runCaretCases(t, []caretCase{
		{name: "after an ideograph", css: justified, body: "字字X字", offsets: []int{1}, want: image.Pt(60, 0)},
		{name: "after two ideographs", css: justified, body: "字字X字", offsets: []int{2}, want: image.Pt(120, 0)},
		{name: "after a character without space", css: justified, body: "字字X字", offsets: []int{3}, want: image.Pt(140, 0)},
		{name: "inter-character", css: interCharacter, body: "XXXX", offsets: []int{3}, want: image.Pt(180, 0)},
		{name: "before the space before a character", css: interCharacter, body: "X" + block + "X", offsets: []int{0}, last: true, want: image.Pt(110, 0)},
		{name: "after the space before a character", css: interCharacter, body: "X" + block + "X", offsets: []int{1}, last: true, want: image.Pt(199, 0)},
		{name: "after a tab", css: justified + ";white-space:pre;tab-size:1", body: "X&#9;&#9;&#9;", offsets: []int{2}, want: image.Pt(100, 0)},
	})
}

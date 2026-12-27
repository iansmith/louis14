package render

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	"louis14/pkg/html"
)

// RenderWithCaret renders src after focusing #t, the way HTMLElement.focus()
// does (Document::SetFocusedElement, then Element::UpdateSelectionOnFocus).
// collapseAt, when non-nil, then collapses the selection there, as
// Selection.collapse(node, offset) does.
func RenderWithCaret(t *testing.T, src string, focus bool, collapseAt func(t *html.Node) (*html.Node, int)) *image.RGBA {
	t.Helper()
	return renderFocused(t, src, focus, func(doc *html.Document, target *html.Node) {
		if collapseAt != nil {
			n, off := collapseAt(target)
			doc.Selection = &html.Range{StartContainer: n, StartOffset: off, EndContainer: n, EndOffset: off}
		}
	})
}

// renderFocused renders src with its editing state: after focusing #t when
// focus is true, and then running after on the document.
func renderFocused(t *testing.T, src string, focus bool, after func(doc *html.Document, target *html.Node)) *image.RGBA {
	t.Helper()
	doc := ParsePage(t, src)
	target := doc.Root.ElementByID("t")
	if target == nil {
		t.Fatal("no #t")
	}
	if focus {
		doc.FocusElement(target, false, true)
	}
	after(doc, target)
	img, _ := RenderDocument(t, doc, 300, 120, WithEditingState())
	return img
}

// CaretTextNode returns the first text node under n, or the last.
func CaretTextNode(n *html.Node, last bool) *html.Node {
	if last {
		return lastTextNode(n)
	}
	return firstTextNode(n)
}

// px is a pixel a caret test expects.
type px struct {
	x, y int
	want color.RGBA
}

func checkPixels(t *testing.T, img *image.RGBA, pixels []px) {
	t.Helper()
	for _, p := range pixels {
		if got := img.RGBAAt(p.x, p.y); !approxColor(got, p.want, 2) {
			t.Errorf("pixel (%d,%d) = %v, want %v", p.x, p.y, got, p.want)
		}
	}
}

// TestFrameCaret_Paint checks the caret a focused contenteditable element
// paints at its collapsed selection, as Blink's FrameCaret /
// CaretDisplayItemClient::PaintCaret does (core/editing/
// caret_display_item_client.cc:253-261, :377-398, core/layout/inline/
// caret_rect.cc @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
//   - a block caret covers the next character, under the text (box_fragment_
//     painter.cc:755-768); with auto caret-color it is currentColor at alpha
//     0.5;
//   - a bar caret is 1px wide, over the text;
//   - an empty editable block gets a 1ch block caret
//     (LocalCaretRectForEmptyElement);
//   - a caret at the end of text before an atomic inline is 1ch wide;
//   - no caret paints without focus.
//
// Ahem's "p" is blank above its baseline (y < 80 in a 100px font), so the
// caret shows through there; its descent (y >= 80) is ink.
func TestFrameCaret_Paint(t *testing.T) {
	const base = `<!doctype html><style>body{margin:0;background:white}#t{font:100px/1 Ahem;color:black;width:300px;outline:none}</style>`
	lime := color.RGBA{0, 255, 0, 255}
	white := color.RGBA{255, 255, 255, 255}
	black := color.RGBA{0, 0, 0, 255}
	cases := []struct {
		name       string
		body       string
		focus      bool
		collapseAt func(t *html.Node) (*html.Node, int)
		pixels     []px
	}{
		{
			name:   "block caret covers the next character, under the text",
			body:   `<div id=t contenteditable style="caret-shape:block;caret-color:lime;caret-animation:manual">pp</div>`,
			focus:  true,
			pixels: []px{{50, 10, lime}, {150, 10, white}, {50, 90, black}},
		},
		{
			name:   "auto caret-color on a block caret is currentColor at alpha 0.5",
			body:   `<div id=t contenteditable style="caret-shape:block;color:blue;caret-animation:manual">pp</div>`,
			focus:  true,
			pixels: []px{{50, 10, color.RGBA{127, 127, 255, 255}}, {150, 10, white}},
		},
		{
			name:   "bar caret is 1px wide, over the text",
			body:   `<div id=t contenteditable style="caret-color:lime;caret-animation:manual">pp</div>`,
			focus:  true,
			pixels: []px{{0, 90, lime}, {0, 10, lime}, {2, 10, white}},
		},
		{
			name:   "empty editable block gets a 1ch block caret",
			body:   `<div id=t contenteditable style="width:100px;caret-shape:block;caret-color:lime;caret-animation:manual"></div>`,
			focus:  true,
			pixels: []px{{50, 50, lime}},
		},
		{
			// LocalCaretRectForEmptyElement centres FontMetrics::Height(), 50px,
			// in the line (core/layout/layout_box_model_object.cc:911-913 @
			// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
			name: "the caret of an empty block has the overridden font height",
			body: `<style>@font-face{font-family:Low;src:url(Ahem.ttf);ascent-override:40%;descent-override:10%}#t{font-family:Low}</style>
				<div id=t contenteditable style="width:100px;caret-shape:block;caret-color:lime;caret-animation:manual"></div>`,
			focus:  true,
			pixels: []px{{50, 20, white}, {50, 30, lime}, {50, 70, lime}, {50, 80, white}},
		},
		{
			name:  "caret at the end of text before an atomic inline is 1ch wide",
			body:  `<div id=t contenteditable style="caret-shape:block;caret-color:lime;caret-animation:manual">p<span style="display:inline-block;width:100px;height:100px"></span></div>`,
			focus: true,
			collapseAt: func(t *html.Node) (*html.Node, int) {
				return t, 1
			},
			pixels: []px{{150, 50, lime}, {50, 10, white}},
		},
		{
			name:  "no caret without focus",
			body:  `<div id=t contenteditable style="caret-shape:block;caret-color:lime;caret-animation:manual">pp</div>`,
			focus: false,
			collapseAt: func(t *html.Node) (*html.Node, int) {
				return t, 0
			},
			pixels: []px{{50, 10, white}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			checkPixels(t, RenderWithCaret(t, base+tc.body, tc.focus, tc.collapseAt), tc.pixels)
		})
	}
}

// TestFrameCaret_TextArea checks the caret of a focused <textarea>, whose
// selection is in the control (Range.TextControl). Mirrors
// FrameCaret::ShouldShowCaret (core/editing/frame_caret.cc:320-353 @
// feb46ee808abee961e9321277b70b55697d3f8ad) and
// FrameSelection::SelectionHasFocus (core/editing/frame_selection.cc:731-756
// @ feb46ee808abee961e9321277b70b55697d3f8ad): the control must be enabled
// and itself have the focus. A readonly control's text is not editable, so its
// caret is a bar whatever caret-shape says, in the text's color
// (CaretDisplayItemClient::UpdateStyleAndLayoutIfNeeded,
// core/editing/caret_display_item_client.cc:250-257 @
// feb46ee808abee961e9321277b70b55697d3f8ad). Chrome 159 paints the same.
func TestFrameCaret_TextArea(t *testing.T) {
	const base = `<!doctype html><style>body{margin:0;background:white}textarea{display:block;margin:0;border:0;padding:0;resize:none;width:300px;height:100px;font:100px/1 Ahem;color:black;outline:none;caret-animation:manual}</style>`
	const block = `style="caret-shape:block;caret-color:lime" `
	lime := color.RGBA{0, 255, 0, 255}
	blue := color.RGBA{0, 0, 255, 255}
	white := color.RGBA{255, 255, 255, 255}
	black := color.RGBA{0, 0, 0, 255}
	// inControl collapses the selection at the start of the <textarea> in #t,
	// or #t itself, as a selection in the control.
	inControl := func(doc *html.Document, target *html.Node) {
		ta := target
		if !ta.HasHTMLTagName("textarea") {
			ta = ta.Children[0]
		}
		doc.Selection = &html.Range{StartContainer: ta, EndContainer: ta, TextControl: ta}
	}
	cases := []struct {
		name   string
		body   string
		after  func(doc *html.Document, target *html.Node)
		pixels []px
	}{
		{
			name:   "block caret covers the first character, under the text",
			body:   `<textarea id=t ` + block + `>pp</textarea>`,
			pixels: []px{{50, 10, lime}, {150, 10, white}, {50, 90, black}},
		},
		{
			name:   "empty textarea gets a 1ch block caret",
			body:   `<textarea id=t ` + block + `></textarea>`,
			pixels: []px{{50, 50, lime}, {150, 50, white}},
		},
		{
			name:   "readonly textarea gets a bar caret in the text's color",
			body:   `<textarea id=t readonly style="caret-shape:block;color:blue">pp</textarea>`,
			pixels: []px{{0, 10, blue}, {2, 10, white}, {50, 10, white}},
		},
		{
			name:   "empty readonly textarea gets a bar caret",
			body:   `<textarea id=t readonly ` + block + `></textarea>`,
			pixels: []px{{0, 50, lime}, {2, 50, white}, {50, 50, white}},
		},
		{
			name:   "no caret in a disabled textarea",
			body:   `<textarea id=t disabled ` + block + `>pp</textarea>`,
			after:  inControl,
			pixels: []px{{50, 10, white}},
		},
		{
			name:   "no caret when an ancestor of the control has the focus",
			body:   `<div id=t tabindex=0><textarea ` + block + `>pp</textarea></div>`,
			after:  inControl,
			pixels: []px{{50, 10, white}},
		},
		{
			name: "no caret for a selection at the textarea that is not in the control",
			body: `<textarea id=t ` + block + `>pp</textarea>`,
			after: func(doc *html.Document, target *html.Node) {
				doc.Selection = &html.Range{StartContainer: target, EndContainer: target}
			},
			pixels: []px{{50, 10, white}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			img := renderFocused(t, base+tc.body, true, func(doc *html.Document, target *html.Node) {
				if tc.after != nil {
					tc.after(doc, target)
				}
			})
			checkPixels(t, img, tc.pixels)
		})
	}
}

// A soft hyphen is in no fragment's text, so the caret after one steps over
// it: after the first letter past the break at it, the caret is where it is
// with the hyphen written out and the line broken by hand.
func TestFrameCaret_OffsetPastSoftHyphen(t *testing.T) {
	const style = `<!doctype html><style>body{margin:0;background:white}#t{font:20px/20px Ahem;color:transparent;width:70px;outline:none;caret-color:lime;caret-animation:manual;hyphenate-character:"Z"}</style>`
	// The caret at offset off of the child of #t at index child.
	caretAt := func(src string, child, off int) *image.RGBA {
		return RenderWithCaret(t, style+`<div id=t contenteditable>`+src+`</div>`, true,
			func(target *html.Node) (*html.Node, int) { return target.Children[child], off })
	}
	got := caretAt("XX&shy;YYYY", 0, 4)
	want := caretAt("XXZ<br>YYYY", 2, 1)
	if bytes.Equal(want.Pix, caretAt("XXZ<br>YYYY", 2, 0).Pix) {
		t.Fatal("the caret after the letter paints where the caret before it does: the test tells nothing")
	}
	if !bytes.Equal(got.Pix, want.Pix) {
		t.Errorf("the caret after the first letter past a soft hyphen is not there")
	}
}

// The caret of a focused text field is in its inner editor, a line tall and
// centred in the field, at the start of the value or where the value would
// start. Chrome 159 paints the same; the pixels are around the box it has.
func TestFrameCaret_TextField(t *testing.T) {
	const base = `<!doctype html><style>body{margin:0;background:white}input{font:20px Ahem;margin:0;outline:none;caret-color:blue;caret-animation:manual}</style>`
	blue := color.RGBA{0, 0, 255, 255}
	white := color.RGBA{255, 255, 255, 255}
	// bar is a caret 1 pixel wide and 20 tall with its top left corner at x, y.
	bar := func(x, y int) []px {
		return []px{{x, y, blue}, {x, y + 15, blue}, {x + 2, y + 8, white}, {x - 1, y + 8, white}, {x, y - 1, white}, {x, y + 20, white}}
	}
	none := []px{{4, 5, white}, {5, 10, white}, {4, 20, white}}
	for _, tc := range []struct {
		field  string
		pixels []px
	}{
		{`<input id=t value=ppp>`, bar(4, 3)},
		{`<input id=t>`, bar(4, 3)},
		{`<input id=t type=password value=ppp>`, bar(4, 3)},
		{`<input id=t type=number>`, bar(4, 3)},
		{`<input id=t readonly value=ppp>`, bar(4, 3)},
		{`<input id=t style="height:80px">`, bar(4, 33)},
		{`<input id=t style="height:80px" value=ppp>`, bar(4, 33)},
		{`<input id=t style="line-height:60px">`, bar(4, 23)},
		{`<input id=t style="text-align:center;width:200px">`, bar(104, 3)},
		{`<input id=t style="text-align:right;width:200px">`, bar(203, 3)},
		{`<input id=t style="direction:rtl;width:200px">`, bar(203, 3)},
		{`<input id=t style="direction:rtl;width:200px" value=ppp>`, bar(203, 3)},
		{`<input id=t type=email style="padding:10px">`, bar(12, 12)},
		{`<input id=t style="writing-mode:vertical-rl;height:110px">`, []px{{3, 4, blue}, {18, 4, blue}, {10, 6, white}}},
		{`<input id=t style="caret-shape:block">`, []px{{4, 3, blue}, {22, 20, blue}, {25, 10, white}}},
		{`<input id=t style="caret-shape:block" value=ppp>`, []px{{4, 3, blue}, {22, 10, blue}, {25, 10, white}}},
		{`<input id=t style="caret-shape:block" value=ppp readonly>`, bar(4, 3)},
		{`<input id=t disabled value=ppp>`, none},
		{`<input id=t type=date>`, none},
	} {
		t.Run(tc.field, func(t *testing.T) {
			img := renderFocused(t, base+tc.field, true, func(*html.Document, *html.Node) {})
			checkPixels(t, img, tc.pixels)
		})
	}
}

// The caret in a password goes by its marks: one for a letter with its
// combining accent, and one for a character outside the BMP.
func TestFrameCaret_PasswordOffset(t *testing.T) {
	const base = `<!doctype html><style>body{margin:0;background:white}input{font:20px Ahem;margin:0;outline:none;caret-color:blue;color:transparent;caret-animation:manual}</style>`
	blue := color.RGBA{0, 0, 255, 255}
	white := color.RGBA{255, 255, 255, 255}
	for _, tc := range []struct {
		value     string
		offset, x int
	}{
		{"abc", 2, 44}, {"a\u0301bc", 2, 24}, {"a\u0301bc", 3, 44}, {"\U0001f600b", 2, 24}, {"\U0001f600b", 3, 44},
	} {
		img := renderFocused(t, base+`<input id=t type=password value="`+tc.value+`">`, true, func(doc *html.Document, _ *html.Node) {
			if doc.Selection == nil || len(doc.Selection.StartContainer.Children) == 0 {
				t.Fatal("no selection in the inner editor")
			}
			r := *doc.Selection
			r.StartContainer = r.StartContainer.Children[0]
			r.StartOffset = tc.offset
			r.EndContainer, r.EndOffset = r.StartContainer, r.StartOffset
			doc.Selection = &r
		})
		checkPixels(t, img, []px{{tc.x, 5, blue}, {tc.x + 2, 5, white}, {tc.x - 2, 5, white}})
	}
}

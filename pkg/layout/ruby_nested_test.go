package layout

import (
	"testing"

	"louis14/pkg/text"
)

// rubyTextBoxes lays out body in rubyPage and returns the height of the
// block and its text boxes by their text, in box-tree order.
func rubyTextBoxes(t *testing.T, body string) (blockHeight float64, texts map[string][]*Box) {
	t.Helper()
	root := layoutRootTestHTML(t, rubyPage(body))
	block := findBoxByID(root, "c")
	if block == nil {
		t.Fatal("no box for #c")
	}
	texts = map[string][]*Box{}
	for _, b := range collectTextBoxes(root, nil) {
		texts[b.Text] = append(texts[b.Text], b)
	}
	return block.Height, texts
}

// oneTextBox is the only text box with the given text.
func oneTextBox(t *testing.T, texts map[string][]*Box, content string) *Box {
	t.Helper()
	if len(texts[content]) != 1 {
		t.Fatalf("%d text boxes %q, want 1", len(texts[content]), content)
	}
	return texts[content][0]
}

// expectStacked checks that the text boxes, given from the base outward,
// are stacked without overlap: each above the one before when over, else
// below it.
func expectStacked(t *testing.T, over bool, boxes ...*Box) {
	t.Helper()
	for i := 1; i < len(boxes); i++ {
		near, far := boxes[i-1], boxes[i]
		if over && far.Y+far.Height > near.Y {
			t.Errorf("%q spans y %v..%v, want it above %q at %v", far.Text, far.Y, far.Y+far.Height, near.Text, near.Y)
		}
		if !over && far.Y < near.Y+near.Height {
			t.Errorf("%q is at y %v, want it below %q, which ends at %v", far.Text, far.Y, near.Text, near.Y+near.Height)
		}
	}
}

// rubySides are the two sides a ruby annotation and an emphasis mark can be
// on, with the ruby-position and text-emphasis-position that put them there.
var rubySides = []struct {
	name, rubyPosition, emphasisPosition string
	over                                 bool
}{
	{"over", "ruby-position:over", "text-emphasis-position:over right", true},
	{"under", "ruby-position:under", "text-emphasis-position:under right", false},
}

// TestNestedRuby_ColumnInBaseIsEmitted: a ruby in a ruby base is drawn, its
// base text on the line's baseline and its annotation on the first ruby
// line, where the annotation of a ruby that is not nested is, and the outer
// annotation on the second. Blink adds the base's items, a ruby column
// among them, to the line box (LogicalLineBuilder::PlaceRubyColumn calling
// HandleItemResults, third_party/blink/renderer/core/layout/inline/
// logical_line_builder.cc:598-600, :289-291 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), builds each annotation as a
// line (PlaceRubyAnnotation, :637-676) and places each on the ruby line of
// its level (RubyBlockPositionCalculator::HandleRubyLine and PlaceLines,
// ruby_utils.cc:985-1058, :1074-1156 @ the same SHA).
//
// A ruby line of 8px Ahem is 8 tall, so the line is 16 + 2 * 8.
func TestNestedRuby_ColumnInBaseIsEmitted(t *testing.T) {
	for _, side := range rubySides {
		t.Run(side.name, func(t *testing.T) {
			ruby := `<ruby style="` + side.rubyPosition + `">`
			height, texts := rubyTextBoxes(t, ruby+ruby+`d<rt>xx</rt></ruby><rt>y</rt></ruby>`+ruby+`e<rt>zz</rt></ruby>`)
			d, xx, y := oneTextBox(t, texts, "d"), oneTextBox(t, texts, "xx"), oneTextBox(t, texts, "y")
			e, zz := oneTextBox(t, texts, "e"), oneTextBox(t, texts, "zz")
			expectStacked(t, side.over, d, xx, y)
			if height != 32 {
				t.Errorf("line height = %v, want 32", height)
			}
			if d.Y != e.Y {
				t.Errorf("base of the ruby in the base at y %v, want %v, on the line's baseline as the other base is", d.Y, e.Y)
			}
			if xx.Y != zz.Y {
				t.Errorf("inner annotation at y %v, want %v, that of a ruby that is not nested", xx.Y, zz.Y)
			}
			// Each line of a column is as wide as it: 16px of base and of
			// inner annotation, 8px of outer annotation that is centred, whose
			// text has the insets with it (applyLeftAndRightExpansion).
			if d.X != 0 || xx.X != 0 || y.X != 0 || y.Width != 16 {
				t.Errorf("d, xx and y at x %v, %v and %v, want 0, and y %v wide, want 16", d.X, xx.X, y.X, y.Width)
			}
		})
	}
}

// TestNestedRuby_ColumnInRubyTextIsEmitted: a ruby in ruby text is drawn,
// its base on the annotation's line and its annotation on the ruby line
// past it. Blink builds an annotation line with a full CreateLine, so the
// ruby columns in it are placed like those of any line
// (LogicalLineBuilder::PlaceRubyAnnotation, logical_line_builder.cc:637-676
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), against the annotation's
// items (UpdateRubyColumnInlinePositions, ruby_utils.cc:869-896 @ the same
// SHA), on the level [1 1] or [-1 -1] (HandleRubyLine, :1026-1027).
//
// The ruby line of 8px Ahem is 8 tall and that of 4px Ahem 4, so the line
// is 16 + 8 + 4.
func TestNestedRuby_ColumnInRubyTextIsEmitted(t *testing.T) {
	for _, side := range rubySides {
		t.Run(side.name, func(t *testing.T) {
			ruby := `<ruby style="` + side.rubyPosition + `">`
			height, texts := rubyTextBoxes(t, `p`+ruby+`dd<rt>`+ruby+`a<rt>b</rt></ruby>q</rt></ruby>`)
			dd, a, b, q := oneTextBox(t, texts, "dd"), oneTextBox(t, texts, "a"), oneTextBox(t, texts, "b"), oneTextBox(t, texts, "q")
			expectStacked(t, side.over, dd, a, b)
			if height != 28 {
				t.Errorf("line height = %v, want 28", height)
			}
			if a.Y != q.Y {
				t.Errorf("base of the ruby in the ruby text at y %v, want %v, on the annotation's line", a.Y, q.Y)
			}
			// The column starts after "p" (16px); its annotation, 8px of
			// "a" and 8px of "q", is centred over 32px of base, and "b"
			// (4px) over "a". The texts have the insets with them.
			if a.X != 16 || q.X != 32 || b.X != 16 {
				t.Errorf("a, q and b at x %v, %v and %v, want 16, 32 and 16", a.X, q.X, b.X)
			}
		})
	}
}

// expectMarkClearsAnnotations lays out body with and without text-emphasis
// (its argument is the declaration, or nothing) and checks that the
// emphasized base "d" carries, on the ruby's side, all that the rubies add
// to the line, and that the line is as much taller as the mark is: 8, for a
// mark of 8px Ahem. 16px Ahem is 13 above the baseline and 3 below, which is
// its em height too. It returns the text boxes of the emphasized layout.
func expectMarkClearsAnnotations(t *testing.T, rubyOver bool, body func(emphasis string) string) map[string][]*Box {
	t.Helper()
	plain, _ := rubyTextBoxes(t, body(""))
	reach := plain - 16
	if reach <= 0 {
		t.Fatalf("the ruby does not grow the line: height %v", plain)
	}
	height, texts := rubyTextBoxes(t, body("text-emphasis:circle;"))
	want := text.FontHeight{Descent: reach}
	if rubyOver {
		want = text.FontHeight{Ascent: reach}
	}
	if got := oneTextBox(t, texts, "d").AnnotationMetrics; got != want {
		t.Errorf("annotation metrics of the base = %+v, want %+v", got, want)
	}
	if want := plain + 8; height != want {
		t.Errorf("line height = %v, want %v: the ruby's %v and a mark of 8", height, want, plain)
	}
	return texts
}

// TestTextEmphasis_MarkClearsAnnotationOfBase: the mark of emphasized text
// that is the base of a ruby column goes past the column's annotation on
// that side, and the line holds the annotation and the mark. Blink measures
// how far each column's annotations reach from the base baseline
// (RubyBlockPositionCalculator::UpdateColumnLayoutAnnotationMetrics and
// AccumulateColumnOffsets, third_party/blink/renderer/core/layout/inline/
// ruby_utils.cc:1174-1228 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b),
// stores on each emphasized text item how far that moves its edges
// (SetTextEmphasisAnnotationMetrics, :898-946), and grows the line by the
// mark past the moved edge (ComputeAnnotationOverflow, :768-781).
//
// The base's edge on the annotation's side moves by the ruby line,
// whichever side the mark is on; text outside a ruby, whose font box is its
// em height, has zero metrics.
func TestTextEmphasis_MarkClearsAnnotationOfBase(t *testing.T) {
	for _, ruby := range rubySides {
		for _, mark := range rubySides {
			t.Run("ruby "+ruby.name+", mark "+mark.name, func(t *testing.T) {
				texts := expectMarkClearsAnnotations(t, ruby.over, func(emphasis string) string {
					return `<span style="` + emphasis + mark.emphasisPosition + `">c<ruby style="` + ruby.rubyPosition + `">d<rt>xx</rt></ruby></span>`
				})
				if got := oneTextBox(t, texts, "c").AnnotationMetrics; got != (text.FontHeight{}) {
					t.Errorf("annotation metrics of text outside the ruby = %+v, want zero", got)
				}
			})
		}
	}
}

// TestTextEmphasis_MarkClearsOuterAnnotationOfNestedBase: for text in the
// base of a ruby in a ruby base, the column Blink reads is the first in the
// line's list whose base holds the item (SetTextEmphasisAnnotationMetrics,
// ruby_utils.cc:911-918 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which
// is the outer one: columns are listed in the order they are created
// (LogicalLineBuilder::PlaceRubyColumn, logical_line_builder.cc:587-596 @
// the same SHA). Its annotation is on the second ruby line, so the mark
// clears both.
func TestTextEmphasis_MarkClearsOuterAnnotationOfNestedBase(t *testing.T) {
	for _, side := range rubySides {
		t.Run(side.name, func(t *testing.T) {
			ruby := `<ruby style="` + side.rubyPosition + `">`
			expectMarkClearsAnnotations(t, side.over, func(emphasis string) string {
				return `<span style="` + emphasis + side.emphasisPosition + `">` + ruby + ruby + `d<rt>xx</rt></ruby><rt>y</rt></ruby></span>`
			})
		})
	}
}

// TestTextEmphasis_AnnotationMetricsWithoutRuby: emphasized text that is no
// ruby base has the em-height adjustment of its edges as its annotation
// metrics, negated: its marks sit on its em height, not on its font box
// (SetTextEmphasisAnnotationMetrics with no matched column, ruby_utils.cc:
// 920-939 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b;
// AdjustTextOverUnderOffsetsForEmHeight, :36-79). The serif font's ascent
// is more than its em height's, so the over edge does move.
func TestTextEmphasis_AnnotationMetricsWithoutRuby(t *testing.T) {
	_, texts := rubyTextBoxes(t, `<span style="font:32px serif;text-emphasis:circle">c</span>`)
	c := oneTextBox(t, texts, "c")
	fontPath := resolveFontPath(c.Style, text.DefaultFontConfig())
	over := text.EmHeightOverAdjustment(32, fontPath, nil, false)
	if over <= 0 {
		t.Fatalf("over adjustment of 32px serif = %v, want a font whose edge moves", over)
	}
	want := text.FontHeight{Ascent: -over, Descent: -EmHeightUnderAdjustment(32, fontPath, nil, false)}
	if c.AnnotationMetrics != want {
		t.Errorf("annotation metrics = %+v, want %+v", c.AnnotationMetrics, want)
	}
}

// TestNestedRuby_FirstInBaseSetsAnnotationRelativeOffset: the annotation of
// a ruby takes the relative offset at the first item of its base
// (InlineLayoutStateStack::ApplyRelativePositioning's
// accumulated_offsets[start_index], core/layout/inline/inline_box_state.cc:
// 979-983 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). In a base that starts
// with a ruby that is the first item of that ruby's base, not the first
// text of the base itself: a relatively positioned "e" after it does not
// move the outer annotation "y", a relatively positioned "d" in it does.
func TestNestedRuby_FirstInBaseSetsAnnotationRelativeOffset(t *testing.T) {
	yOf := func(d, e string) float64 {
		_, texts := rubyTextBoxes(t, `<ruby><ruby>`+d+`<rt>xx</rt></ruby>`+e+`<rt>y</rt></ruby>`)
		return oneTextBox(t, texts, "y").Y
	}
	relative := func(content string) string {
		return `<span style="position:relative;top:20px">` + content + `</span>`
	}
	static := yOf("d", "e")
	if got := yOf("d", relative("e")); got != static {
		t.Errorf("a relative box after the nested ruby moves the outer annotation from y %v to %v", static, got)
	}
	if got := yOf(relative("d"), "e"); got != static+20 {
		t.Errorf("outer annotation of a nested ruby with a relative base at y %v, want %v", got, static+20)
	}
}

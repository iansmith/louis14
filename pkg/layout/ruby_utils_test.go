package layout

import (
	"fmt"
	"slices"
	"testing"

	"louis14/pkg/text"
)

// mkItem is a tiny helper for building InlineItem slices in test
// fixtures. Tests don't care about offsets/styles; only Type matters
// for the parser.
func mkItem(t InlineItemType) *InlineItem {
	return &InlineItem{Type: t}
}

func TestParseRubyInInlineItems_BaseOnly(t *testing.T) {
	// Item stream for `<ruby>X</ruby>` (no <rt>):
	//   [Open, BasePlaceholder, Text("X"), Close]
	items := []*InlineItem{
		mkItem(InlineItemOpenRubyColumn),      // 0
		mkItem(InlineItemRubyLinePlaceholder), // 1
		mkItem(InlineItemText),                // 2
		mkItem(InlineItemCloseRubyColumn),     // 3
	}
	got := ParseRubyInInlineItems(items, 0)
	want := RubyItemIndexes{
		ColumnStart: 0, BaseEnd: 3, AnnotationStart: 3, ColumnEnd: 3,
	}
	if got != want {
		t.Errorf("BaseOnly: got %+v, want %+v", got, want)
	}
	if got.HasAnnotation() {
		t.Error("BaseOnly: HasAnnotation() should be false")
	}
}

func TestParseRubyInInlineItems_BaseAndAnnotation(t *testing.T) {
	// Item stream for `<ruby>X<rt>x</rt></ruby>`:
	//   [Open, BasePH, Text("X"), AnnoPH, RtOpen, Text("x"), RtClose, Close]
	items := []*InlineItem{
		mkItem(InlineItemOpenRubyColumn),      // 0
		mkItem(InlineItemRubyLinePlaceholder), // 1 (base)
		mkItem(InlineItemText),                // 2
		mkItem(InlineItemRubyLinePlaceholder), // 3 (annotation)
		mkItem(InlineItemOpenTag),             // 4 <rt>
		mkItem(InlineItemText),                // 5
		mkItem(InlineItemCloseTag),            // 6 </rt>
		mkItem(InlineItemCloseRubyColumn),     // 7
	}
	got := ParseRubyInInlineItems(items, 0)
	want := RubyItemIndexes{
		ColumnStart: 0, BaseEnd: 3, AnnotationStart: 3, ColumnEnd: 7,
	}
	if got != want {
		t.Errorf("BaseAndAnnotation: got %+v, want %+v", got, want)
	}
	if !got.HasAnnotation() {
		t.Error("BaseAndAnnotation: HasAnnotation() should be true")
	}
}

func TestParseRubyInInlineItems_NestedColumn(t *testing.T) {
	// Item stream with a nested column (Phase 2 doesn't emit these
	// but the parser must skip them correctly for Phase 3+ to layer on
	// without retouching ruby_utils.go).
	//
	// Outer: [Open0, BasePH, OpenInner, BasePH, Text, CloseInner,
	//         AnnoPH, OpenTag, Text, CloseTag, Close0]
	items := []*InlineItem{
		mkItem(InlineItemOpenRubyColumn),      // 0 outer open
		mkItem(InlineItemRubyLinePlaceholder), // 1 outer base
		mkItem(InlineItemOpenRubyColumn),      // 2 inner open
		mkItem(InlineItemRubyLinePlaceholder), // 3 inner base
		mkItem(InlineItemText),                // 4
		mkItem(InlineItemCloseRubyColumn),     // 5 inner close
		mkItem(InlineItemRubyLinePlaceholder), // 6 outer annotation
		mkItem(InlineItemOpenTag),             // 7
		mkItem(InlineItemText),                // 8
		mkItem(InlineItemCloseTag),            // 9
		mkItem(InlineItemCloseRubyColumn),     // 10 outer close
	}
	got := ParseRubyInInlineItems(items, 0)
	want := RubyItemIndexes{
		ColumnStart: 0, BaseEnd: 6, AnnotationStart: 6, ColumnEnd: 10,
	}
	if got != want {
		t.Errorf("NestedColumn outer: got %+v, want %+v", got, want)
	}

	// Inner column parses standalone.
	gotInner := ParseRubyInInlineItems(items, 2)
	wantInner := RubyItemIndexes{
		ColumnStart: 2, BaseEnd: 5, AnnotationStart: 5, ColumnEnd: 5,
	}
	if gotInner != wantInner {
		t.Errorf("NestedColumn inner: got %+v, want %+v", gotInner, wantInner)
	}
}

func TestParseRubyInInlineItems_EmptyColumn(t *testing.T) {
	// `<ruby></ruby>` (no children at all) — would be stripped by
	// closeOrStripRubyColumn before reaching the parser, but if a
	// caller does invoke us on it, return a sane range.
	items := []*InlineItem{
		mkItem(InlineItemOpenRubyColumn),      // 0
		mkItem(InlineItemRubyLinePlaceholder), // 1
		mkItem(InlineItemCloseRubyColumn),     // 2
	}
	got := ParseRubyInInlineItems(items, 0)
	want := RubyItemIndexes{
		ColumnStart: 0, BaseEnd: 2, AnnotationStart: 2, ColumnEnd: 2,
	}
	if got != want {
		t.Errorf("EmptyColumn: got %+v, want %+v", got, want)
	}
}

func TestParseRubyInInlineItems_NonOpenStart(t *testing.T) {
	// Defensive: if start doesn't point at an OpenRubyColumn, return
	// a zero range so the caller can skip without further access.
	items := []*InlineItem{mkItem(InlineItemText)}
	got := ParseRubyInInlineItems(items, 0)
	want := RubyItemIndexes{
		ColumnStart: 0, BaseEnd: 0, AnnotationStart: 0, ColumnEnd: 0,
	}
	if got != want {
		t.Errorf("NonOpenStart: got %+v, want %+v", got, want)
	}
}

func TestParseRubyInInlineItems_UnclosedColumn(t *testing.T) {
	// Malformed (no Close item). ColumnEnd should pin to len(items)
	// so callers can advance past without an infinite loop.
	items := []*InlineItem{
		mkItem(InlineItemOpenRubyColumn),      // 0
		mkItem(InlineItemRubyLinePlaceholder), // 1
		mkItem(InlineItemText),                // 2
	}
	got := ParseRubyInInlineItems(items, 0)
	if got.ColumnEnd != len(items) {
		t.Errorf("UnclosedColumn: ColumnEnd=%d, want %d (len)", got.ColumnEnd, len(items))
	}
}

// === Phase 0 (LOU-156, item 3) — HasAnnotation invariant locks ===
//
// CodeRabbit on PR #14 suggested tightening HasAnnotation to
// `AnnotationStart+1 < ColumnEnd` so a "zero-content annotation"
// (placeholder immediately before the column close) would not count.
//
// Blink alignment check (SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f):
// ruby_utils.cc:151 (inside ParseRubyInInlineItems, lines 147-176)
// initialises RubyItemIndexes with `annotation_start = kNotFound`, then
// assigns it at line 169 only when an annotation kOpenTag is encountered
// (`item.Type() == InlineItem::kOpenTag && item.GetLayoutObject()->IsInlineRubyText()`
// at lines 164-165). "Has annotation" in Blink is `annotation_start !=
// kNotFound` — i.e. it tests whether the annotation EXISTS at all, NOT
// whether the annotation has CONTENT. Adopting CodeRabbit's tightening would silently
// diverge from Blink semantics: a future emitter shape with an
// adjacent-placeholder degenerate case would be classified differently
// in louis14 than in Blink.
//
// louis14 uses a slightly different sentinel encoding (AnnotationStart
// collapses to ColumnEnd when no annotation), but the semantic is the
// same as Blink: `AnnotationStart < ColumnEnd` is exactly "annotation
// exists" — equivalent to Blink's `annotation_start != kNotFound`.
//
// The tests below codify both invariants so a future PR cannot silently
// adopt the misaligned tightening.

func TestHasAnnotation_NoAnnotation_AnnotationStartCollapsesToColumnEnd(t *testing.T) {
	// Invariant: for any column without an annotation, AnnotationStart
	// MUST equal ColumnEnd. This is louis14's sentinel encoding —
	// equivalent to Blink's annotation_start == kNotFound.
	items := []*InlineItem{
		mkItem(InlineItemOpenRubyColumn),      // 0
		mkItem(InlineItemRubyLinePlaceholder), // 1
		mkItem(InlineItemText),                // 2
		mkItem(InlineItemCloseRubyColumn),     // 3
	}
	got := ParseRubyInInlineItems(items, 0)
	if got.AnnotationStart != got.ColumnEnd {
		t.Errorf("no-annotation column: AnnotationStart=%d should equal ColumnEnd=%d (sentinel encoding)",
			got.AnnotationStart, got.ColumnEnd)
	}
	if got.HasAnnotation() {
		t.Error("no-annotation column: HasAnnotation() must return false")
	}
}

func TestHasAnnotation_AdjacentPlaceholderBeforeClose_HasAnnotationTrue(t *testing.T) {
	// Degenerate but well-formed shape: [Open, BasePH, AnnoPH, Close].
	// The annotation placeholder is emitted (so the annotation EXISTS
	// per Blink semantics) but no items follow it before the column close.
	//
	// Blink-aligned answer: HasAnnotation() == true (annotation exists,
	// even if its content range is empty). CodeRabbit's suggested
	// `AnnotationStart+1 < ColumnEnd` would return false here — that
	// would diverge from Blink. This test pins the Blink-aligned answer
	// so any future regression in the direction of CodeRabbit's
	// suggestion fails loudly.
	items := []*InlineItem{
		mkItem(InlineItemOpenRubyColumn),      // 0
		mkItem(InlineItemRubyLinePlaceholder), // 1 base PH
		mkItem(InlineItemRubyLinePlaceholder), // 2 annotation PH (degenerate: adjacent to Close)
		mkItem(InlineItemCloseRubyColumn),     // 3
	}
	got := ParseRubyInInlineItems(items, 0)
	if got.AnnotationStart != 2 {
		t.Errorf("adjacent-placeholder: AnnotationStart=%d, want 2", got.AnnotationStart)
	}
	if got.ColumnEnd != 3 {
		t.Errorf("adjacent-placeholder: ColumnEnd=%d, want 3", got.ColumnEnd)
	}
	if !got.HasAnnotation() {
		t.Error("adjacent-placeholder: HasAnnotation() must return true — annotation EXISTS (placeholder emitted), even though its content range is empty. CodeRabbit's `AnnotationStart+1 < ColumnEnd` tightening would silently return false here, diverging from Blink's `annotation_start != kNotFound` semantics.")
	}
}

// nestedRubySides are the sides of a ruby and of the ruby its base is, with
// how many ruby lines the inner annotation moves the baseline down and the
// outer annotation toward the block-end when each level has its ruby line.
var nestedRubySides = []struct {
	name, inner, outer        string
	baselineLines, outerLines float64
}{
	{"both over", "", "", 1, 0},
	{"both under", "ruby-position:under", "ruby-position:under", 0, 1},
	{"inner over, outer under", "ruby-position:over", "ruby-position:under", 1, 1},
	{"inner under, outer over", "ruby-position:under", "ruby-position:over", 0, 0},
}

// nestedRubyRects is where a ruby's line box, its ruby text's box and #m, an
// inline-block on the base baseline after it, are.
type nestedRubyRects struct{ line, outerText, marker fragRect }

// layoutNestedRuby lays out, in 16px/1 Ahem, a ruby alone and the same ruby
// with a ruby for its base, with the given ruby-position styles. The nested
// column itself is not drawn yet (emitSubLineTextFragments), so the tests
// read what is around it.
func layoutNestedRuby(t *testing.T, inner, outer string) (single, nested nestedRubyRects) {
	t.Helper()
	rects := func(base string) nestedRubyRects {
		t.Helper()
		body := `<ruby style="` + outer + `">` + base + `<rt id="y">y</rt></ruby>`
		r := rubyPageRects(t, body+rubyIB("m", 10, 10, ""))
		if len(r["y"]) == 0 || len(r["m"]) == 0 {
			t.Fatalf("%s: no box for #y or #m", body)
		}
		return nestedRubyRects{r["c"][0], r["y"][0], r["m"][0]}
	}
	single = rects("X")
	if single.line.h <= 16 {
		t.Fatalf("a single ruby does not grow the line: %+v", single.line)
	}
	return single, rects(`<ruby style="` + inner + `">X<rt>x</rt></ruby>`)
}

// TestNestedRuby_EveryLevelGrowsTheLine: a ruby in a ruby base has its
// annotation on the first ruby line and the outer ruby's on the second, so
// the line holds both (blink::RubyBlockPositionCalculator::HandleRubyLine and
// PlaceLines, third_party/blink/renderer/core/layout/inline/ruby_utils.cc:
// 985-1058, :1074-1156 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b; the line
// grows by AnnotationMetrics(), inline_layout_algorithm.cc:413-435 @ the
// same SHA).
//
// One ruby line of 8px Ahem is h tall, so a single ruby makes the line
// 16 + h. Two levels make it 16 + 2h whatever sides they are on, and the
// outer annotation is one ruby line further from the base.
//
// Laid out with rubyNestedColumnsEnabled, which says why it is off;
// TestNestedRuby_NotPlacedUntilEmitted pins what a layout gets meanwhile.
func TestNestedRuby_EveryLevelGrowsTheLine(t *testing.T) {
	enabled := rubyNestedColumnsEnabled
	rubyNestedColumnsEnabled = true
	t.Cleanup(func() { rubyNestedColumnsEnabled = enabled })
	for _, tc := range nestedRubySides {
		t.Run(tc.name, func(t *testing.T) {
			single, nested := layoutNestedRuby(t, tc.inner, tc.outer)
			h := single.line.h - 16
			if want := 16 + 2*h; nested.line.h != want {
				t.Errorf("line height = %v, want %v (two ruby lines of %v)", nested.line.h, want, h)
			}
			if want := single.marker.y + tc.baselineLines*h; nested.marker.y != want {
				t.Errorf("#m y = %v, want %v", nested.marker.y, want)
			}
			if want := single.outerText.y + tc.outerLines*h; nested.outerText.y != want {
				t.Errorf("outer annotation y = %v, want %v", nested.outerText.y, want)
			}
		})
	}
}

// TestNestedRuby_NotPlacedUntilEmitted pins a stand-in, not Blink's result:
// a ruby in a ruby base is not drawn (emitSubLineTextFragments, LOU-1201),
// and until it is its annotation has no ruby line
// (rubyNestedColumnsEnabled), so the outer annotation and the line are
// where the outer ruby alone has them.
// TestNestedRuby_EveryLevelGrowsTheLine has Blink's result.
func TestNestedRuby_NotPlacedUntilEmitted(t *testing.T) {
	for _, tc := range nestedRubySides {
		t.Run(tc.name, func(t *testing.T) {
			if single, nested := layoutNestedRuby(t, tc.inner, tc.outer); nested != single {
				t.Errorf("line, outer annotation and #m at %+v; want those of the outer ruby alone, %+v", nested, single)
			}
		})
	}
}

// expectRubyLines checks the calculator's ruby lines in the order it holds
// them, each as "<level>x<columns>": "[]x0" is the base level, "[1 -1]x2"
// two columns under the first over annotation.
func expectRubyLines(t *testing.T, rbpc *RubyBlockPositionCalculator, want ...string) {
	t.Helper()
	var got []string
	for _, l := range rbpc.rubyLines {
		got = append(got, fmt.Sprintf("%vx%d", []int32(l.level), len(l.columnList)))
	}
	if !slices.Equal(got, want) {
		t.Errorf("ruby lines = %v, want %v", got, want)
	}
}

// rubyLineAt is the calculator's ruby line of the given level.
func rubyLineAt(t *testing.T, rbpc *RubyBlockPositionCalculator, level ...int32) *rubyLine {
	t.Helper()
	for _, l := range rbpc.rubyLines {
		if slices.Equal(l.level, RubyLevel(level)) {
			return l
		}
	}
	t.Fatalf("no ruby line of level %v", level)
	return nil
}

// rubyTestCol is a LogicalRubyColumn over the items start..start+size, with
// the columns of the rubies in its annotation line.
func rubyTestCol(start, size int, position RubyPosition, nested ...*LogicalRubyColumn) *LogicalRubyColumn {
	return &LogicalRubyColumn{startIndex: start, size: size, rubyPosition: position, rubyColumnList: nested}
}

// TestRubyBlockPositionCalculator_GroupLines: the level each annotation is
// on. The cases are Blink's (RubyBlockPositionCalculatorTest.GroupLines*,
// third_party/blink/renderer/core/layout/inline/ruby_utils_test.cc:17-119 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) and those of LOU-1235.
func TestRubyBlockPositionCalculator_GroupLines(t *testing.T) {
	col := rubyTestCol
	over, under := RubyPositionOver, RubyPositionUnder
	for _, tc := range []struct {
		name    string
		columns []*LogicalRubyColumn
		want    []string
	}{
		{"no column", nil, []string{"[]x0"}},
		// Two columns with no overlap are on one level.
		{"one annotation level", []*LogicalRubyColumn{col(1, 1, over), col(10, 3, over)}, []string{"[]x0", "[1]x2"}},
		// A column in the base of another: the inner annotation is next to
		// the base and the outer one beyond it.
		{"nested", []*LogicalRubyColumn{col(1, 10, over), col(3, 4, over)}, []string{"[]x0", "[1]x1", "[2]x1"}},
		{"nested, both under", []*LogicalRubyColumn{col(1, 10, under), col(3, 4, under)}, []string{"[]x0", "[-1]x1", "[-2]x1"}},
		// Nested on the opposite side: each is the first on its side.
		{"both sides", []*LogicalRubyColumn{col(1, 10, over), col(2, 3, under), col(20, 10, over), col(22, 3, under)},
			[]string{"[]x0", "[-1]x2", "[1]x2"}},
		{"inner over, outer under", []*LogicalRubyColumn{col(1, 10, under), col(2, 3, over)}, []string{"[]x0", "[1]x1", "[-1]x1"}},
		// A ruby in the annotation of another is an annotation of that
		// annotation line.
		{"annotation for annotation", []*LogicalRubyColumn{col(1, 10, over, col(2, 3, under))}, []string{"[]x0", "[1]x1", "[1 -1]x1"}},
		{"annotation for annotation, both over", []*LogicalRubyColumn{col(1, 10, over, col(2, 3, over))}, []string{"[]x0", "[1]x1", "[1 1]x1"}},
		// The outer column closes when the next column starts past its end.
		{"nested, then a sibling", []*LogicalRubyColumn{col(1, 10, over), col(3, 4, over), col(11, 2, over)}, []string{"[]x0", "[1]x2", "[2]x1"}},
		{"three deep", []*LogicalRubyColumn{col(0, 12, over), col(1, 10, over), col(3, 4, over)}, []string{"[]x0", "[1]x1", "[2]x1", "[3]x1"}},
		// Two columns in one base: the outer column closes with the first,
		// which a sibling follows, so its level does not count the second
		// (should_close_column's by-copy capture, ruby_utils.cc:1016-1020 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		// With an under column first, the outer annotation is on [1] like
		// the second inner one, and with an under outer column and an over
		// one first, on [-1] like the second.
		{"two in one base", []*LogicalRubyColumn{col(0, 12, over), col(1, 3, over), col(5, 3, under)}, []string{"[]x0", "[1]x1", "[2]x1", "[-1]x1"}},
		{"two in one base, the second deeper", []*LogicalRubyColumn{col(0, 12, over), col(1, 3, under), col(5, 3, over)}, []string{"[]x0", "[-1]x1", "[1]x2"}},
		{"two in an under base, the second deeper", []*LogicalRubyColumn{col(0, 12, under), col(1, 3, over), col(5, 3, under)}, []string{"[]x0", "[1]x1", "[-1]x2"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var rbpc RubyBlockPositionCalculator
			expectRubyLines(t, rbpc.GroupLines(tc.columns), tc.want...)
		})
	}

	// The inner column is the one on the first level.
	outer, inner := col(1, 10, over), col(3, 4, over)
	var rbpc RubyBlockPositionCalculator
	rbpc.GroupLines([]*LogicalRubyColumn{outer, inner})
	if l := rubyLineAt(t, &rbpc, 1); len(l.columnList) != 1 || l.columnList[0] != inner {
		t.Errorf("level [1] does not hold the inner column")
	}
	if l := rubyLineAt(t, &rbpc, 2); len(l.columnList) != 1 || l.columnList[0] != outer {
		t.Errorf("level [2] does not hold the outer column")
	}

	// Grouping again starts the calculator anew.
	expectRubyLines(t, rbpc.GroupLines([]*LogicalRubyColumn{col(1, 1, under)}), "[]x0", "[-1]x1")
}

// rubyTestText is a text result with no style: an item of a line that has no
// em height.
func rubyTestText() InlineItemResult {
	return InlineItemResult{Item: mkItem(InlineItemText)}
}

// rubyTestLine is a sub-line of the given results.
func rubyTestLine(results ...InlineItemResult) *LineInfo {
	return &LineInfo{Results: results}
}

// rubyTestColumn is the result of a ruby column with the given base line and
// one annotation line on the given side, or none when annotation is nil.
func rubyTestColumn(base *LineInfo, position RubyPosition, annotation *LineInfo) InlineItemResult {
	column := &InlineItemResultRubyColumn{BaseLine: base}
	if annotation != nil {
		column.AnnotationLines = []*LineInfo{annotation}
		column.PositionList = []RubyPosition{position}
	}
	return InlineItemResult{Item: mkItem(InlineItemOpenRubyColumn), RubyColumn: column}
}

// TestLogicalRubyColumnBuilder: the LogicalRubyColumns of a line's results,
// in Blink's creation order: a column before the columns of its base, which
// are in the same list with their base ranges inside its own, and the
// columns of an annotation line in that column's own list
// (blink::LogicalLineBuilder::PlaceRubyColumn and PlaceRubyAnnotation,
// third_party/blink/renderer/core/layout/inline/logical_line_builder.cc:
// 587-600, :637-676 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// A base range holds the base line's two ruby-line placeholders, which are
// line items in Blink (inline_items_builder.cc:1604, :1631;
// logical_line_builder.cc:297-309 @ the same SHA), so it is never empty and
// the range of a column in a base is strictly inside the outer one's.
func TestLogicalRubyColumnBuilder(t *testing.T) {
	over, under := RubyPositionOver, RubyPositionUnder
	plain := func(position RubyPosition) InlineItemResult {
		return rubyTestColumn(rubyTestLine(rubyTestText()), position, rubyTestLine(rubyTestText()))
	}
	build := func(results ...InlineItemResult) (columnList []*LogicalRubyColumn, unannotated []rubyBaseEmHeight) {
		return (&logicalRubyColumnBuilder{nestedColumns: true}).build(rubyTestLine(results...), lineBaselineShifts{})
	}
	expectLevels := func(t *testing.T, columnList []*LogicalRubyColumn, want ...string) {
		t.Helper()
		var rbpc RubyBlockPositionCalculator
		expectRubyLines(t, rbpc.GroupLines(columnList), want...)
	}

	t.Run("siblings", func(t *testing.T) {
		columnList, _ := build(rubyTestText(), plain(over), rubyTestText(), plain(over))
		if len(columnList) != 2 {
			t.Fatalf("%d columns, want 2", len(columnList))
		}
		a, b := columnList[0], columnList[1]
		if a.size == 0 || b.size == 0 || a.endIndex() > b.startIndex {
			t.Errorf("base ranges [%d,%d) and [%d,%d): want two non-empty ranges, the second after the first", a.startIndex, a.endIndex(), b.startIndex, b.endIndex())
		}
		expectLevels(t, columnList, "[]x0", "[1]x2")
	})

	t.Run("in a base", func(t *testing.T) {
		inner := plain(over)
		outer := rubyTestColumn(rubyTestLine(inner), over, rubyTestLine(rubyTestText()))
		columnList, _ := build(outer)
		if len(columnList) != 2 {
			t.Fatalf("%d columns, want 2", len(columnList))
		}
		o, i := columnList[0], columnList[1]
		if o.column != outer.RubyColumn || i.column != inner.RubyColumn {
			t.Fatalf("the outer column is not created before the inner one")
		}
		if !(o.startIndex < i.startIndex && i.endIndex() < o.endIndex()) {
			t.Errorf("inner base range [%d,%d) is not inside the outer [%d,%d)", i.startIndex, i.endIndex(), o.startIndex, o.endIndex())
		}
		expectLevels(t, columnList, "[]x0", "[1]x1", "[2]x1")
	})

	// Bases with no result of their own: one that holds only a column, and
	// empty ones. Their placeholders still order them.
	t.Run("empty bases", func(t *testing.T) {
		inner := rubyTestColumn(rubyTestLine(), over, rubyTestLine())
		columnList, _ := build(rubyTestColumn(rubyTestLine(inner), over, rubyTestLine()), rubyTestColumn(rubyTestLine(), over, rubyTestLine()))
		expectLevels(t, columnList, "[]x0", "[1]x2", "[2]x1")
	})

	// The reference of css-text-decor/text-emphasis-ruby-001.html: four
	// rubies, the middle two around a ruby each. The marks of the plain
	// rubies and the kana of the inner ones are next to the base; the marks
	// of the outer ones are beyond the kana.
	t.Run("text-emphasis-ruby-001 reference", func(t *testing.T) {
		around := func() InlineItemResult {
			return rubyTestColumn(rubyTestLine(plain(over)), over, rubyTestLine(rubyTestText()))
		}
		columnList, _ := build(rubyTestText(), plain(over), around(), around(), plain(over), rubyTestText())
		expectLevels(t, columnList, "[]x0", "[1]x4", "[2]x2")
	})

	t.Run("in a base, opposite sides", func(t *testing.T) {
		columnList, _ := build(rubyTestColumn(rubyTestLine(plain(over)), under, rubyTestLine(rubyTestText())))
		expectLevels(t, columnList, "[]x0", "[1]x1", "[-1]x1")
	})

	t.Run("in an annotation", func(t *testing.T) {
		inner := plain(over)
		columnList, _ := build(rubyTestColumn(rubyTestLine(rubyTestText()), over, rubyTestLine(rubyTestText(), inner)))
		if len(columnList) != 1 {
			t.Fatalf("%d columns in the line's list, want 1", len(columnList))
		}
		if nested := columnList[0].rubyColumnList; len(nested) != 1 || nested[0].column != inner.RubyColumn {
			t.Fatalf("the column of the annotation line is not in its column's list")
		}
		expectLevels(t, columnList, "[]x0", "[1]x1", "[1 1]x1")
	})

	// One LogicalRubyColumn for each annotation line of a column, over the
	// same base (logical_line_builder.cc:592-596 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The later one closes first.
	t.Run("two annotation lines", func(t *testing.T) {
		column := &InlineItemResultRubyColumn{
			BaseLine:        rubyTestLine(rubyTestText()),
			AnnotationLines: []*LineInfo{rubyTestLine(rubyTestText()), rubyTestLine(rubyTestText())},
			PositionList:    []RubyPosition{over, under},
		}
		columnList, _ := build(InlineItemResult{Item: mkItem(InlineItemOpenRubyColumn), RubyColumn: column})
		if len(columnList) != 2 {
			t.Fatalf("%d columns, want 2", len(columnList))
		}
		a, b := columnList[0], columnList[1]
		if a.column != column || b.column != column || a.annotationIndex != 0 || b.annotationIndex != 1 {
			t.Errorf("columns name annotation lines %d and %d, want 0 and 1 of the one column", a.annotationIndex, b.annotationIndex)
		}
		if a.rubyPosition != over || b.rubyPosition != under || a.startIndex != b.startIndex || a.size != b.size {
			t.Errorf("columns %+v and %+v: want over and under on one base range", a, b)
		}
		expectLevels(t, columnList, "[]x0", "[-1]x1", "[1]x1")
	})

	// Without nestedColumns only the columns of the line itself are made,
	// and a column in a base or annotation line is one item of it.
	t.Run("nested columns off", func(t *testing.T) {
		around := rubyTestColumn(rubyTestLine(plain(under)), over, rubyTestLine(rubyTestText(), plain(over)))
		columnList, unannotated := (&logicalRubyColumnBuilder{}).build(rubyTestLine(around, rubyTestColumn(rubyTestLine(plain(over)), over, nil)), lineBaselineShifts{})
		if len(columnList) != 1 || len(columnList[0].rubyColumnList) != 0 || columnList[0].size != 3 {
			t.Fatalf("columns %+v: want the outer column alone, over its two placeholders and one item", columnList)
		}
		expectLevels(t, columnList, "[]x0", "[1]x1")
		if len(unannotated) != 1 {
			t.Errorf("%d unannotated bases, want 1", len(unannotated))
		}
	})

	// A column without an annotation has no LogicalRubyColumn; the columns
	// of its base are those of the line. Only one that is a result of the
	// line itself is held as an unannotated base (PlaceLines).
	t.Run("without annotation", func(t *testing.T) {
		bare := func(base ...InlineItemResult) InlineItemResult {
			return rubyTestColumn(rubyTestLine(base...), over, nil)
		}
		columnList, unannotated := build(bare(plain(under), bare(rubyTestText())), plain(over))
		expectLevels(t, columnList, "[]x0", "[-1]x1", "[1]x1")
		if len(unannotated) != 1 {
			t.Errorf("%d unannotated bases, want 1", len(unannotated))
		}
	})
}

// TestRubyEmHeight_NestedColumns: the base items of a ruby column in a base
// are items of the outer base, and those of one in an annotation line are
// items of that line, so both have their em height
// (blink::LogicalLineBuilder::PlaceRubyColumn adds the base's items to the
// line box it is given, third_party/blink/renderer/core/layout/inline/
// logical_line_builder.cc:598-600 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b;
// ComputeLogicalLineEmHeight, ruby_utils.cc:955-973 @ the same SHA). 32px
// Ahem has an em height of 26 over the baseline and 6 under it.
//
// Without nestedColumns such a column adds nothing to either, as before
// LOU-1235: it is not drawn, so the outer annotation must not be placed
// around it and its ruby line must not hold room for it.
func TestRubyEmHeight_NestedColumns(t *testing.T) {
	fc := text.DefaultFontConfig()
	big := newFontTestStyle(fc, map[string]string{"font-family": "Ahem", "font-size": "32px"})
	bigText := InlineItemResult{Item: &InlineItem{Type: InlineItemText, Style: big}}
	// A ruby whose base and whose annotation line each hold only a ruby.
	nested := func() InlineItemResult {
		return rubyTestColumn(rubyTestLine(bigText), RubyPositionOver, rubyTestLine(rubyTestText()))
	}
	outer := rubyTestColumn(rubyTestLine(nested()), RubyPositionOver, rubyTestLine(nested()))

	bigHeight := text.FontHeight{Ascent: 26, Descent: 6}
	for _, tc := range []struct {
		name           string
		nestedColumns  bool
		wantBase       rubyBaseEmHeight
		wantAnnotation text.FontHeight
	}{
		{"nested columns on", true, rubyBaseEmHeight{FontHeight: bigHeight, hasHeight: true}, bigHeight},
		{"nested columns off", false, rubyBaseEmHeight{}, text.FontHeight{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			builder := logicalRubyColumnBuilder{wdm: NewWritingDirectionMode(big), fonts: fc, nestedColumns: tc.nestedColumns}
			columnList, _ := builder.build(rubyTestLine(outer), lineBaselineShifts{})
			if len(columnList) == 0 || columnList[0].column != outer.RubyColumn {
				t.Fatalf("columns %+v: want the outer column first", columnList)
			}
			if got := columnList[0].baseEmHeight; got != tc.wantBase {
				t.Errorf("base em height = %+v, want %+v", got, tc.wantBase)
			}
			if got := columnList[0].annotationEmHeight; got != tc.wantAnnotation {
				t.Errorf("annotation em height = %+v, want %+v", got, tc.wantAnnotation)
			}
		})
	}
}

// rubyTestMetrics is rubyTestCol with the em height of its base items, base,
// and of its annotation line, annotation.
func rubyTestMetrics(start, size int, position RubyPosition, base, annotation text.FontHeight, nested ...*LogicalRubyColumn) *LogicalRubyColumn {
	c := rubyTestCol(start, size, position, nested...)
	c.baseEmHeight = rubyBaseEmHeight{FontHeight: base, hasHeight: true}
	c.annotationEmHeight = annotation
	return c
}

// TestRubyBlockPositionCalculator_PlaceLines: ruby lines are stacked from
// the em height of the base items of the first level outward, each on the
// one before (blink::RubyBlockPositionCalculator::PlaceLines, the sorted
// path, third_party/blink/renderer/core/layout/inline/ruby_utils.cc:
// 1096-1154 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestRubyBlockPositionCalculator_PlaceLines(t *testing.T) {
	over, under := RubyPositionOver, RubyPositionUnder
	base := text.FontHeight{Ascent: 13, Descent: 3}
	var horizontal WritingDirectionMode
	// place groups the columns and places their lines in a line box that
	// is 20 over the baseline and 8 under it toward the block edges.
	place := func(wdm WritingDirectionMode, unannotated []rubyBaseEmHeight, columns ...*LogicalRubyColumn) *RubyBlockPositionCalculator {
		var rbpc RubyBlockPositionCalculator
		return rbpc.GroupLines(columns).PlaceLines(unannotated, rubyLineBoxMetrics{ascent: 20, descent: 8}.lineRelative(wdm))
	}
	expectMetrics := func(t *testing.T, rbpc *RubyBlockPositionCalculator, wantAscent, wantDescent float64) {
		t.Helper()
		if ascent, descent := rbpc.AnnotationMetrics(); ascent != wantAscent || descent != wantDescent {
			t.Errorf("AnnotationMetrics = %v, %v; want %v, %v", ascent, descent, wantAscent, wantDescent)
		}
	}
	expectOffset := func(t *testing.T, rbpc *RubyBlockPositionCalculator, want float64, level ...int32) {
		t.Helper()
		if got := rubyLineAt(t, rbpc, level...).offset(); got != want {
			t.Errorf("offset of %v = %v, want %v", level, got, want)
		}
	}

	// A plain column beside a column around a column. Level 1 holds the
	// plain annotation {6, 2} and the inner one {7, 1}: 7 over its baseline
	// and 2 under. Level 2 is the outer annotation {5, 2}.
	t.Run("two levels over", func(t *testing.T) {
		rbpc := place(horizontal, nil,
			rubyTestMetrics(0, 1, over, base, text.FontHeight{Ascent: 6, Descent: 2}),
			rubyTestMetrics(1, 5, over, base, text.FontHeight{Ascent: 5, Descent: 2}),
			rubyTestMetrics(2, 3, over, base, text.FontHeight{Ascent: 7, Descent: 1}))
		// Level 1's baseline is its descent over the base's em height, and
		// level 2's its own descent over level 1's top (-15 - 7).
		expectOffset(t, rbpc, -13-2, 1)
		expectOffset(t, rbpc, -22-2, 2)
		if l := rubyLineAt(t, rbpc, 2); l.metrics != (text.FontHeight{Ascent: 5, Descent: 2}) {
			t.Errorf("metrics of [2] = %+v", l.metrics)
		}
		// The base's em ascent and both line heights.
		expectMetrics(t, rbpc, 13+9+7, 0)
	})

	t.Run("two levels under", func(t *testing.T) {
		rbpc := place(horizontal, nil,
			rubyTestMetrics(0, 1, under, base, text.FontHeight{Ascent: 6, Descent: 2}),
			rubyTestMetrics(1, 5, under, base, text.FontHeight{Ascent: 5, Descent: 2}),
			rubyTestMetrics(2, 3, under, base, text.FontHeight{Ascent: 7, Descent: 1}))
		expectOffset(t, rbpc, 3+7, -1)
		expectOffset(t, rbpc, 12+5, -2)
		expectMetrics(t, rbpc, 0, 3+9+7)
	})

	// Each side is stacked from the base items of its own first level.
	t.Run("inner over, outer under", func(t *testing.T) {
		rbpc := place(horizontal, nil,
			rubyTestMetrics(1, 5, under, text.FontHeight{Ascent: 13, Descent: 4}, text.FontHeight{Ascent: 5, Descent: 2}),
			rubyTestMetrics(2, 3, over, base, text.FontHeight{Ascent: 7, Descent: 1}))
		expectOffset(t, rbpc, -13-1, 1)
		expectOffset(t, rbpc, 4+5, -1)
		expectMetrics(t, rbpc, 13+8, 4+7)
	})

	// The annotations of an annotation line are stacked with the lines of
	// their side in level order: [1 -1] below [1] and [1 1] above it. This
	// is the sorted path; the tree path, which is behind the experimental
	// TreeRubyPlacement flag (ruby_utils.cc:1080-1094; platform/
	// runtime_enabled_features.json5:6435-6436 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), keeps them around their own
	// line.
	t.Run("annotations of an annotation", func(t *testing.T) {
		outer := rubyTestMetrics(0, 2, over, base, text.FontHeight{Ascent: 7, Descent: 1},
			rubyTestMetrics(0, 1, over, text.FontHeight{}, text.FontHeight{Ascent: 3, Descent: 1}),
			rubyTestMetrics(1, 1, under, text.FontHeight{}, text.FontHeight{Ascent: 4, Descent: 2}),
		)
		rbpc := place(horizontal, nil, outer)
		expectRubyLines(t, rbpc, "[]x0", "[1 -1]x1", "[1]x1", "[1 1]x1")
		expectOffset(t, rbpc, -13-2, 1, -1)
		expectOffset(t, rbpc, -19-1, 1)
		expectOffset(t, rbpc, -27-1, 1, 1)
		expectMetrics(t, rbpc, 13+6+8+4, 0)
		// The height of a column's annotations with those nested in them
		// (LogicalRubyColumn::annotation_metrics, ruby_utils.cc:1027-1042 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		if want := (text.FontHeight{Ascent: 8 + 4, Descent: 6}); outer.annotationMetrics != want {
			t.Errorf("annotationMetrics = %+v, want %+v", outer.annotationMetrics, want)
		}
	})

	// Base items without an em height: the line box stands in for them
	// (ruby_utils.cc:1114-1116, :1139-1141; the fixture of
	// RubyBlockPositionCalculatorTest.
	// PlaceLinesTreePlacementDisabledAndEnabled, ruby_utils_test.cc:121-150 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	// Over is the block-end side in vertical-lr.
	t.Run("no em height", func(t *testing.T) {
		columns := []*LogicalRubyColumn{rubyTestCol(0, 1, over), rubyTestCol(1, 1, under)}
		expectMetrics(t, place(horizontal, nil, columns...), 20, 8)
		expectMetrics(t, place(WritingDirectionMode{WM: WritingModeVerticalLR}, nil, columns...), 8, 20)
	})

	// A column without an annotation holds its base's em height on the
	// over side (the stand-in TestRubyBaseLine_TopBottomAlignedIsNotCountedTwice
	// pins), with the first over level and without one.
	t.Run("unannotated base", func(t *testing.T) {
		tall := []rubyBaseEmHeight{{FontHeight: text.FontHeight{Ascent: 26, Descent: 6}, hasHeight: true}}
		expectMetrics(t, place(horizontal, tall), 26, 0)
		rbpc := place(horizontal, tall, rubyTestMetrics(0, 1, over, base, text.FontHeight{Ascent: 7, Descent: 1}))
		expectOffset(t, rbpc, -26-1, 1)
	})

	// A calculator that has grouped nothing has no base level to place
	// from (Blink: `DCHECK(!ruby_lines_.empty()) << "This must be called
	// after GroupLines()."`, ruby_utils.cc:1077 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): no line and no metrics.
	t.Run("without GroupLines", func(t *testing.T) {
		var rbpc RubyBlockPositionCalculator
		expectMetrics(t, rbpc.PlaceLines(nil, text.FontHeight{Ascent: 20, Descent: 8}), 0, 0)
	})
}

package render

// Tests for LOU-344 ::selection paint-time bookkeeping: given a DOM Range
// (html.Document.Selection) and a text fragment's originating *html.Node +
// node-local character range, compute the sub-range (if any) of that
// fragment's text that falls inside the selection. Mirrors Blink's
// FrameSelection boundary-point containment check, simplified to the single
// text-node-vs-range case this engine needs (see html.Range's doc comment
// in pkg/html/dom.go).

import (
	"louis14/pkg/css"
	"louis14/pkg/html"
	"louis14/pkg/layout"
	"slices"
	"testing"
)

func textNode(text string) *html.Node {
	return &html.Node{Type: html.TextNode, Text: text}
}

func TestSelectionOverlapForTextNode_FullySelected(t *testing.T) {
	// div::selection spans selectNodeContents(div) — start=(div,0), end=(div,1)
	// (div has one text-node child). The text node itself is fully covered.
	div := &html.Node{Type: html.ElementNode, TagName: "div"}
	tn := textNode("Selected Text")
	div.Children = []*html.Node{tn}
	tn.Parent = div

	rng := &html.Range{StartContainer: div, StartOffset: 0, EndContainer: div, EndOffset: 1}

	start, end, ok := selectionOverlapForTextNode(rng, tn, 0, len(tn.Text))
	if !ok {
		t.Fatal("expected overlap for a text node fully inside selectNodeContents(parent)")
	}
	if start != 0 || end != len(tn.Text) {
		t.Errorf("got [%d,%d), want [0,%d)", start, end, len(tn.Text))
	}
}

func TestSelectionOverlapForTextNode_PartialRange(t *testing.T) {
	// selection-originating-decoration-color.html: range.setStart(textNode,1);
	// range.setEnd(textNode,4) on a single "ppppp" text node (len 5).
	tn := textNode("ppppp")
	rng := &html.Range{StartContainer: tn, StartOffset: 1, EndContainer: tn, EndOffset: 4}

	start, end, ok := selectionOverlapForTextNode(rng, tn, 0, len(tn.Text))
	if !ok {
		t.Fatal("expected overlap")
	}
	if start != 1 || end != 4 {
		t.Errorf("got [%d,%d), want [1,4)", start, end)
	}
}

// TestSelectionOverlapForTextNode_UTF16OffsetNonASCII reproduces
// selection-background-painting-order.html's setStart(node,0)/setEnd(node,3)
// on the text node "ii∫∫∫" (∫ = U+222B, 1 UTF-16 code unit but 3 UTF-8
// bytes). Per DOM §5.4, Range offsets into a text node are UTF-16 code-unit
// offsets (html.Range's doc comment) — offset 3 means "ii∫" (3 JS
// characters), NOT byte 3, which lands mid-way through the first ∫'s UTF-8
// encoding ("ii\xe2") and previously corrupted both the selected and
// unselected text fed to the shaper (observed as notdef/tofu glyph boxes
// for the unselected remainder). selectionOverlapForTextNode must return
// byte offsets that fall on rune boundaries.
func TestSelectionOverlapForTextNode_UTF16OffsetNonASCII(t *testing.T) {
	tn := textNode("ii∫∫∫")
	rng := &html.Range{StartContainer: tn, StartOffset: 0, EndContainer: tn, EndOffset: 3}

	start, end, ok := selectionOverlapForTextNode(rng, tn, 0, len(tn.Text))
	if !ok {
		t.Fatal("expected overlap")
	}
	wantEnd := len("ii∫") // byte length of the 3-UTF-16-unit prefix "ii∫"
	if start != 0 || end != wantEnd {
		t.Errorf("got [%d,%d), want [0,%d) (= byte length of \"ii∫\")", start, end, wantEnd)
	}
	// The split must land on UTF-8 rune boundaries, not mid-encoding.
	selected := tn.Text[start:end]
	unselected := tn.Text[end:]
	if selected != "ii∫" {
		t.Errorf("selected segment = %q, want %q", selected, "ii∫")
	}
	if unselected != "∫∫" {
		t.Errorf("unselected segment = %q, want %q", unselected, "∫∫")
	}
}

func TestSelectionOverlapForTextNode_FragmentSubrange(t *testing.T) {
	// A single DOM text node line-wrapped into two fragments: fragment A
	// covers node-local [0,5), fragment B covers [5,11). Selection covers
	// node-local [3,8) (spans both fragments) — each fragment's overlap
	// query must clip to its own [fragStart,fragEnd) and return
	// FRAGMENT-LOCAL offsets (not node-local), since drawText slices
	// box.Text (the fragment's own string), not the whole node's text.
	tn := textNode("Hello world") // len 11; fragment split at index 5
	rng := &html.Range{StartContainer: tn, StartOffset: 3, EndContainer: tn, EndOffset: 8}

	// Fragment A: node-local [0,5) ("Hello")
	startA, endA, okA := selectionOverlapForTextNode(rng, tn, 0, 5)
	if !okA {
		t.Fatal("expected overlap in fragment A")
	}
	if startA != 3 || endA != 5 {
		t.Errorf("fragment A: got [%d,%d), want [3,5) (fragment-local)", startA, endA)
	}

	// Fragment B: node-local [5,11) ("world")
	startB, endB, okB := selectionOverlapForTextNode(rng, tn, 5, 11)
	if !okB {
		t.Fatal("expected overlap in fragment B")
	}
	if startB != 0 || endB != 3 {
		t.Errorf("fragment B: got [%d,%d), want [0,3) (fragment-local: node-local [5,8) minus fragStart 5)", startB, endB)
	}
}

func TestSelectionOverlapForTextNode_NoOverlap(t *testing.T) {
	tn := textNode("Hello world")
	other := textNode("unrelated")
	rng := &html.Range{StartContainer: other, StartOffset: 0, EndContainer: other, EndOffset: len(other.Text)}

	_, _, ok := selectionOverlapForTextNode(rng, tn, 0, len(tn.Text))
	if ok {
		t.Error("expected no overlap for a range targeting a different text node")
	}
}

func TestSelectionOverlapForTextNode_NilRange(t *testing.T) {
	tn := textNode("Hello")
	_, _, ok := selectionOverlapForTextNode(nil, tn, 0, len(tn.Text))
	if ok {
		t.Error("expected no overlap for a nil range")
	}
}

// TestSelectionOverlapForTextNode_NestedAncestorContainer mirrors
// active-selection-018.html: selectNodeContents(div#parent) where
// div#parent contains "Selected Text " (a direct text-node child) followed
// by <span>FAIL</span> (a TWO-levels-deep text node — div > span > #text).
// The selection boundary container is the GRANDPARENT of the span's text
// node, not its direct parent — nodeLocalBoundary must walk up the
// ancestor chain to find that the <span> subtree itself is included.
func TestSelectionOverlapForTextNode_NestedAncestorContainer(t *testing.T) {
	div := &html.Node{Type: html.ElementNode, TagName: "div"}
	leadingText := textNode("Selected Text ")
	leadingText.Parent = div
	span := &html.Node{Type: html.ElementNode, TagName: "span"}
	span.Parent = div
	spanText := textNode("FAIL")
	spanText.Parent = span
	span.Children = []*html.Node{spanText}
	div.Children = []*html.Node{leadingText, span}

	// selectNodeContents(div): start=(div,0), end=(div,2) (2 children).
	rng := &html.Range{StartContainer: div, StartOffset: 0, EndContainer: div, EndOffset: 2}

	start, end, ok := selectionOverlapForTextNode(rng, spanText, 0, len(spanText.Text))
	if !ok {
		t.Fatal("expected the nested span's text node to be included in selectNodeContents(div#parent)")
	}
	if start != 0 || end != len(spanText.Text) {
		t.Errorf("got [%d,%d), want [0,%d) (span text fully selected)", start, end, len(spanText.Text))
	}
}

// The TestCaretBlockExtent_ tests lock the caret's block extent, which is
// the ::selection rule from before LOU-959, until LOU-960 moves the caret to
// Blink's text-fragment block size. Their history is the ::selection bugs
// that rule was written for.
//
// TestCaretBlockExtent_UsesSiblingBackgroundFragment reproduces
// selection-contenteditable-011.html's ~3px red sliver: a
// `display: inline` div with `background-color: red` (own background) and
// `font-size: 300%` (so line-height: normal's 1.2x default exceeds the
// font's em box). pkg/layout/inline_layout.go emits that own background
// as a SEPARATE sibling PhysicalFragment from the text fragment, sized
// max(em box, line box) and anchored at the line-box top — taller than,
// and starting higher than, the text fragment's own (always em-box-sized)
// box. Using the text fragment's own (Y, Height) for the ::selection
// background rect left a gap at the top where the originating red
// background showed through. caretBlockExtent must return the
// SIBLING background fragment's (Y, Height), not the text box's own.
func TestCaretBlockExtent_UsesSiblingBackgroundFragment(t *testing.T) {
	divNode := &html.Node{Type: html.ElementNode, TagName: "div"}
	parent := &layout.Box{Node: nil} // anonymous block, like the real tree

	bgBox := &layout.Box{Node: divNode, Parent: parent, Y: 8.00, Height: 50.83} // line-box-anchored
	textBox := &layout.Box{Node: divNode, Parent: parent, Y: 11.92, Height: 48.00, Text: "Selected Text"}
	parent.Children = []*layout.Box{bgBox, textBox}

	y, height := caretBlockExtent(textBox, false)
	if y != bgBox.Y || height != bgBox.Height {
		t.Errorf("caretBlockExtent = (%v, %v), want the sibling background fragment's (%v, %v) — using the text box's own (%v, %v) leaves the top sliver of the originating background exposed",
			y, height, bgBox.Y, bgBox.Height, textBox.Y, textBox.Height)
	}
}

// TestCaretBlockExtent_NoSiblingBackgroundFallsBackToOwnBox covers
// the common case (no inline background-fragment sibling exists, e.g. the
// originating element has no background-color of its own — most LOU-344
// target tests): caretBlockExtent must fall back to the text
// box's own (Y, Height) rather than panicking or returning zero.
func TestCaretBlockExtent_NoSiblingBackgroundFallsBackToOwnBox(t *testing.T) {
	divNode := &html.Node{Type: html.ElementNode, TagName: "div"}
	parent := &layout.Box{Node: nil}
	textBox := &layout.Box{Node: divNode, Parent: parent, Y: 11.92, Height: 48.00, Text: "Selected Text"}
	parent.Children = []*layout.Box{textBox}

	y, height := caretBlockExtent(textBox, false)
	if y != textBox.Y || height != textBox.Height {
		t.Errorf("caretBlockExtent = (%v, %v), want the text box's own (%v, %v) when no background-fragment sibling exists",
			y, height, textBox.Y, textBox.Height)
	}
}

// TestCaretBlockExtent_LineHeightNormalFallsBackToBlockAncestor
// mirrors LOU-354's selection-over-highlight-001.html: a block-level
// originating <div> with `line-height: normal` (the UA default — style is
// either unset or literally "normal") and no own background-color, so
// layout emits no inline background-fragment sibling. The box tree shape
// is div(line-box height) -> anonymous line box(same height) -> text(em
// box, shorter and lower) — reproduced here with the div's own box as
// textBox.Parent.Parent, sharing textBox.Node. Before this fix,
// caretBlockExtent fell all the way through to the text's own
// shorter/lower em box, leaving a 1px sliver at the top of the highlight
// overlay uncovered (confirmed against the WPT reference, whose real
// `background-color: lightblue` <div> covers the full line-box height).
func TestCaretBlockExtent_LineHeightNormalFallsBackToBlockAncestor(t *testing.T) {
	divNode := &html.Node{Type: html.ElementNode, TagName: "div"}
	blockBox := &layout.Box{Node: divNode, Y: 8.000, Height: 16.938}
	anonLineBox := &layout.Box{Node: nil, Parent: blockBox, Y: 8.000, Height: 16.938}
	textStyle := css.NewStyle() // line-height unset == "normal" per IsLineHeightNormal's doc comment
	textBox := &layout.Box{Node: divNode, Parent: anonLineBox, Y: 9.469, Height: 16.000, Text: "Selected Text", Style: textStyle}
	blockBox.Children = []*layout.Box{anonLineBox}
	anonLineBox.Children = []*layout.Box{textBox}

	y, height := caretBlockExtent(textBox, false)
	if y != blockBox.Y || height != blockBox.Height {
		t.Errorf("caretBlockExtent = (%v, %v), want the block ancestor box's (%v, %v) under line-height:normal — using the text box's own (%v, %v) leaves a top sliver uncovered",
			y, height, blockBox.Y, blockBox.Height, textBox.Y, textBox.Height)
	}
}

// TestCaretBlockExtent_ExplicitLineHeightDoesNotUseBlockAncestor
// guards the regression the block-ancestor fallback above must NOT
// reintroduce: active-selection-014/025/027.html's `line-height: 1` case,
// where pkg/layout's block box is taller than its own text's em-box for
// unrelated reasons (a pre-existing line-height/block-height computation
// gap — see caretBlockExtent's doc comment) — falling back to that
// taller block box over-extends the highlighted background above the text.
// With an explicit (non-"normal") line-height, caretBlockExtent
// must keep using the text box's own (Y, Height), not the block ancestor.
func TestCaretBlockExtent_ExplicitLineHeightDoesNotUseBlockAncestor(t *testing.T) {
	divNode := &html.Node{Type: html.ElementNode, TagName: "div"}
	blockBox := &layout.Box{Node: divNode, Y: 48.938, Height: 50.828}
	anonLineBox := &layout.Box{Node: nil, Parent: blockBox, Y: 48.938, Height: 50.828}
	textStyle := css.NewStyle()
	textStyle.Set("line-height", "1")
	textBox := &layout.Box{Node: divNode, Parent: anonLineBox, Y: 52.859, Height: 48.000, Text: "Selected Text", Style: textStyle}
	blockBox.Children = []*layout.Box{anonLineBox}
	anonLineBox.Children = []*layout.Box{textBox}

	y, height := caretBlockExtent(textBox, false)
	if y != textBox.Y || height != textBox.Height {
		t.Errorf("caretBlockExtent = (%v, %v), want the text box's own (%v, %v) under an explicit line-height — using the block ancestor's (%v, %v) over-extends the highlight",
			y, height, textBox.Y, textBox.Height, blockBox.Y, blockBox.Height)
	}
}

// TestCaretBlockExtent_NilBox guards the nil-safety the rest of
// the caret relies on (it's only ever called with a
// non-nil box in practice, but defends against the zero value the same
// way selectionOverlapForTextNode's nil-Range case does).
func TestCaretBlockExtent_NilBox(t *testing.T) {
	y, height := caretBlockExtent(nil, false)
	if y != 0 || height != 0 {
		t.Errorf("caretBlockExtent(nil, false) = (%v, %v), want (0, 0)", y, height)
	}
}

// TestLineStartX_FindsNearestAncestorWithStyle mirrors
// drawTextWithTabs's line-start lookup (CSS Text 3 §4.2: tab stops are
// measured from the line's start, i.e. the containing block's content
// edge): lineStartX walks up from a text fragment box to the nearest
// ancestor carrying a Style and returns its content-box left edge
// (X + Padding.Left + Border.Left). measureSegmentVisualWidthWithTabs
// (LOU-344's active-selection-063.html fix) relies on this returning the
// SAME line start drawTextWithTabs would use, or the ::selection
// highlight rect's tab-stop phase would disagree with where the glyphs
// actually land.
func TestLineStartX_FindsNearestAncestorWithStyle(t *testing.T) {
	lineBox := &layout.Box{X: 8, Style: css.NewStyle()}
	anonBlock := &layout.Box{X: 0, Parent: lineBox} // no Style — must be skipped
	textBox := &layout.Box{X: 33, Parent: anonBlock}

	got := lineStartX(textBox)
	if got != 8 {
		t.Errorf("lineStartX = %v, want 8 (the nearest ancestor WITH a Style, skipping the anonymous no-Style box)", got)
	}
}

// TestLineStartX_PaddingAndBorderOffsetContentEdge covers the
// Padding.Left/Border.Left contribution: the line start is the CONTENT
// edge, not the border edge.
func TestLineStartX_PaddingAndBorderOffsetContentEdge(t *testing.T) {
	lineBox := &layout.Box{
		X:       8,
		Style:   css.NewStyle(),
		Padding: css.BoxEdge{Left: 5},
		Border:  css.BoxEdge{Left: 2},
	}
	textBox := &layout.Box{X: 15, Parent: lineBox}

	got := lineStartX(textBox)
	want := 8.0 + 5.0 + 2.0
	if got != want {
		t.Errorf("lineStartX = %v, want %v (X + Padding.Left + Border.Left)", got, want)
	}
}

// TestLineStartX_NoStyledAncestorFallsBackToOwnX covers the case
// drawTextWithTabs's original loop also handled: no ancestor with a
// Style at all (lineStart initialized to box.X, loop never finds a
// match) — falls back to the box's own X rather than 0.
func TestLineStartX_NoStyledAncestorFallsBackToOwnX(t *testing.T) {
	textBox := &layout.Box{X: 42}
	got := lineStartX(textBox)
	if got != 42 {
		t.Errorf("lineStartX = %v, want 42 (own X when no styled ancestor exists)", got)
	}
}

// TestTargetTextOverlapsForTextNode_SingleRange mirrors
// TestSelectionOverlapForTextNode_FullySelected's shape for the LOU-349
// multi-range entry point: one Range, fully covering the fragment, should
// produce exactly one [start,end) span.
func TestTargetTextOverlapsForTextNode_SingleRange(t *testing.T) {
	tn := textNode("match me")
	ranges := []*html.Range{
		{StartContainer: tn, StartOffset: 0, EndContainer: tn, EndOffset: len(tn.Text)},
	}
	spans := targetTextOverlapsForTextNode(ranges, tn, nil, tn.Text, 0)
	if len(spans) != 1 {
		t.Fatalf("got %d spans, want 1: %+v", len(spans), spans)
	}
	if spans[0].start != 0 || spans[0].end != len(tn.Text) {
		t.Errorf("span = [%d,%d), want [0,%d)", spans[0].start, spans[0].end, len(tn.Text))
	}
}

// TestTargetTextOverlapsForTextNode_NonOverlapping covers
// target-text-003.html's shape: two independent directives matching
// disjoint sub-ranges of the SAME text node must produce two separate,
// non-contiguous spans (not merged into one).
func TestTargetTextOverlapsForTextNode_NonOverlapping(t *testing.T) {
	tn := textNode("match me and you") // len 16
	ranges := []*html.Range{
		{StartContainer: tn, StartOffset: 0, EndContainer: tn, EndOffset: 5},  // "match"
		{StartContainer: tn, StartOffset: 9, EndContainer: tn, EndOffset: 16}, // "and you"
	}
	spans := targetTextOverlapsForTextNode(ranges, tn, nil, tn.Text, 0)
	if len(spans) != 2 {
		t.Fatalf("got %d spans, want 2: %+v", len(spans), spans)
	}
	if spans[0].start != 0 || spans[0].end != 5 {
		t.Errorf("span 0 = [%d,%d), want [0,5)", spans[0].start, spans[0].end)
	}
	if spans[1].start != 9 || spans[1].end != 16 {
		t.Errorf("span 1 = [%d,%d), want [9,16)", spans[1].start, spans[1].end)
	}
}

// TestTargetTextOverlapsForTextNode_OverlappingMerged mirrors
// target-text-009.html's shape: "match me and me" with selectors "match me"
// ([0,8)) and "me and me" ([6,16)) overlapping at [6,8) — must merge into
// ONE continuous [0,16) span so the highlight paints as a single
// uninterrupted band (the WPT reference renders the whole phrase as one
// color block, not two abutting/overlapping rects).
func TestTargetTextOverlapsForTextNode_OverlappingMerged(t *testing.T) {
	tn := textNode("match me and me") // len 15
	ranges := []*html.Range{
		{StartContainer: tn, StartOffset: 0, EndContainer: tn, EndOffset: 8},  // "match me"
		{StartContainer: tn, StartOffset: 6, EndContainer: tn, EndOffset: 15}, // "me and me"
	}
	spans := targetTextOverlapsForTextNode(ranges, tn, nil, tn.Text, 0)
	if len(spans) != 1 {
		t.Fatalf("got %d spans, want 1 (merged): %+v", len(spans), spans)
	}
	if spans[0].start != 0 || spans[0].end != 15 {
		t.Errorf("merged span = [%d,%d), want [0,15)", spans[0].start, spans[0].end)
	}
}

// TestTargetTextOverlapsForTextNode_NoRanges covers the "no target-text
// context configured" fast path: nil/empty ranges slice yields no spans.
func TestTargetTextOverlapsForTextNode_NoRanges(t *testing.T) {
	tn := textNode("hello")
	if spans := targetTextOverlapsForTextNode(nil, tn, nil, tn.Text, 0); len(spans) != 0 {
		t.Errorf("got %d spans for nil ranges, want 0", len(spans))
	}
	if spans := targetTextOverlapsForTextNode([]*html.Range{}, tn, nil, tn.Text, 0); len(spans) != 0 {
		t.Errorf("got %d spans for empty ranges, want 0", len(spans))
	}
}

// mustParseColor parses a CSS color literal from a resolved pseudo style
// property, failing the test on a missing/unparseable value.
func mustParseColor(t *testing.T, style *css.Style, property string) css.Color {
	t.Helper()
	if style == nil {
		t.Fatalf("pseudo style is nil")
	}
	val, ok := style.Get(property)
	if !ok {
		t.Fatalf("pseudo style has no %q", property)
	}
	c, ok := css.ParseColor(val)
	if !ok {
		t.Fatalf("pseudo style %q = %q, not a parseable color", property, val)
	}
	return c
}

// TestResolveTargetTextPseudoStyle_InheritsThroughHighlightCascade reproduces
// LOU-352 / target-text-009.html: a tag-qualified `p::target-text` rule with
// the matched text inside a nested <span>. Per CSS Pseudo-4's highlight
// cascade, highlight pseudo styles inherit through the element tree — the
// span's ::target-text style is the parent <p>'s ::target-text style, NOT a
// fresh UA-default (purple/black) pair. Mirrors Blink's inherited
// ComputedStyle::HighlightData (computed_style_extra_fields.json5:540-548,
// `inherited: true`) + Element::RecalcHighlightStyles' highlight_parent
// chain (core/dom/element.cc:7091-7195), both verified @ Chromium main
// 72259ecfb56eacf259e21783dd2b31608ac951a3.
func TestResolveTargetTextPseudoStyle_InheritsThroughHighlightCascade(t *testing.T) {
	stylesheet, err := css.ParseStylesheet(`
		p::target-text { color: darkgrey; background-color: orange; }
	`, nil)
	if err != nil {
		t.Fatalf("ParseStylesheet: %v", err)
	}
	stylesheets := []*css.Stylesheet{stylesheet}

	p := &html.Node{Type: html.ElementNode, TagName: "p"}
	span := &html.Node{Type: html.ElementNode, TagName: "span"}
	tn := textNode("match me and me")
	p.Children = []*html.Node{span}
	span.Parent = p
	span.Children = []*html.Node{tn}
	tn.Parent = span

	r := &Renderer{
		selectionStylesheets: stylesheets,
		selectionViewportW:   800,
		selectionViewportH:   600,
		nodeBoxIndex:         map[*html.Node]*layout.Box{},
	}

	style := r.resolveTargetTextPseudoStyle(span)
	darkgrey := css.Color{R: 169, G: 169, B: 169, A: 1}
	orange := css.Color{R: 255, G: 165, B: 0, A: 1}
	if got := mustParseColor(t, style, "background-color"); got != orange {
		t.Errorf("span ::target-text background-color = %+v, want p's inherited orange %+v (not the UA default pair)", got, orange)
	}
	if got := mustParseColor(t, style, "color"); got != darkgrey {
		t.Errorf("span ::target-text color = %+v, want p's inherited darkgrey %+v (not the UA default pair)", got, darkgrey)
	}
}

// TestResolveTargetTextPseudoStyle_ChildRulesLayerOverInheritedParent covers
// the second half of Blink's highlight-cascade model: when rules DO match
// the nested element directly, its highlight style is computed with the
// parent element's same-highlight style as the inheritance base for ALL
// properties (StyleResolver::InitStyle's CreateNewClonedStyle(*parent_style),
// core/css/resolver/style_resolver.cc:1521-1546 @
// 72259ecfb56eacf259e21783dd2b31608ac951a3: "the spec requires that we
// default all properties (whether or not defined as inherited) to parent
// values") — so a span authoring only `color` keeps the parent's authored
// background-color rather than resetting it to the paired-cascade initial
// (transparent) or the UA default.
func TestResolveTargetTextPseudoStyle_ChildRulesLayerOverInheritedParent(t *testing.T) {
	stylesheet, err := css.ParseStylesheet(`
		p::target-text { background-color: orange; }
		span::target-text { color: blue; }
	`, nil)
	if err != nil {
		t.Fatalf("ParseStylesheet: %v", err)
	}
	stylesheets := []*css.Stylesheet{stylesheet}

	p := &html.Node{Type: html.ElementNode, TagName: "p"}
	span := &html.Node{Type: html.ElementNode, TagName: "span"}
	tn := textNode("match me")
	p.Children = []*html.Node{span}
	span.Parent = p
	span.Children = []*html.Node{tn}
	tn.Parent = span

	r := &Renderer{
		selectionStylesheets: stylesheets,
		selectionViewportW:   800,
		selectionViewportH:   600,
		nodeBoxIndex:         map[*html.Node]*layout.Box{},
	}

	style := r.resolveTargetTextPseudoStyle(span)
	blue := css.Color{R: 0, G: 0, B: 255, A: 1}
	orange := css.Color{R: 255, G: 165, B: 0, A: 1}
	if got := mustParseColor(t, style, "color"); got != blue {
		t.Errorf("span ::target-text color = %+v, want its own authored blue %+v", got, blue)
	}
	if got := mustParseColor(t, style, "background-color"); got != orange {
		t.Errorf("span ::target-text background-color = %+v, want p's inherited orange %+v (highlight cascade inherits ALL properties, not paired-initial transparent)", got, orange)
	}
}

// partLayer returns layers' entry for the highlight layer of the given
// kind and name.
func partLayer(t *testing.T, layers []highlightPartLayer, kind, name string) *highlightPartLayer {
	t.Helper()
	for i := range layers {
		if layers[i].id.kind == kind && layers[i].id.name == name {
			return &layers[i]
		}
	}
	t.Fatalf("no %s %q layer in %+v", kind, name, layers)
	return nil
}

// TestHighlightLayerStackColors_BottomLayerTextShadowCurrentColorUsesOriginatingColor
// covers a CodeRabbit-flagged gap (LOU-354 PR #150), reproducing
// highlight-painting-currentcolor-004.html's exact ::selection rule
// (`color: currentColor; text-shadow: 0 2em red, 0 4em currentColor`) but
// applied to a segment with NO custom highlight below it (that test's
// space character hits this same code path, but a space has no visible
// glyph, so a wrong color there is invisible in pixels — see that test's
// -004a sibling and this function's own doc comment for the "currentColor
// falls through to the layer below" mechanism this exercises).
//
// `color: currentColor` is explicit author input here (authorSet["color"]
// = true), so applyHighlightPairedColorCascade does NOT force the UA
// default pair over it (see that function's doc comment) — the literal
// "currentColor" string survives onto pseudoStyle, ParseColor can't parse
// the keyword, and resolveHighlightColors' hc.foreground genuinely stays
// nil. With nothing below ::selection in the stack (the part's foreground
// nil too), the layer's currentcolor shadow must NOT be hardcoded black —
// it must use the originating element's own resolved color (Blink's layer
// 0 in the highlight-overlay-stack always has a concrete color).
func TestHighlightLayerStackColors_BottomLayerTextShadowCurrentColorUsesOriginatingColor(t *testing.T) {
	stylesheet, err := css.ParseStylesheet(`
		div { color: blue; }
		div::selection { color: currentColor; text-shadow: 0 2em currentColor; }
	`, nil)
	if err != nil {
		t.Fatalf("ParseStylesheet: %v", err)
	}
	stylesheets := []*css.Stylesheet{stylesheet}

	div := &html.Node{Type: html.ElementNode, TagName: "div"}
	tn := textNode("hello")
	div.Children = []*html.Node{tn}
	tn.Parent = div

	divStyle := css.ComputeStyle(div, stylesheets, 800, 600, nil)
	box := &layout.Box{Node: div, Style: divStyle}

	r := &Renderer{
		selectionStylesheets: stylesheets,
		selectionViewportW:   800,
		selectionViewportH:   600,
		nodeBoxIndex:         map[*html.Node]*layout.Box{div: box},
	}

	hc := r.highlightLayerStackColors(div, []highlightLayerName{{kind: "selection"}})
	shadows := partLayer(t, hc.layers, "selection", "").textShadows
	if len(shadows) != 1 {
		t.Fatalf("::selection shadows = %+v, want exactly 1 shadow", shadows)
	}
	gotColor := shadows[0].Color
	wantColor := divStyle.GetColor() // originating div's own resolved `color: blue`
	if gotColor != wantColor {
		t.Errorf("bottom-layer text-shadow currentColor resolved to %+v, want the originating element's own color %+v (not hardcoded black)", gotColor, wantColor)
	}
}

// TestHighlightLayerStackColors_EachLayerKeepsItsOwnShadows: when two
// layers in the stack each declare a text-shadow (a custom ::highlight(foo)
// below ::selection, as in highlight-painting-shadows-horizontal.html),
// each layer keeps its own, for drawText to paint in that layer's pass over
// the layer's background (HighlightPart::text_shadows, one
// HighlightTextShadow per layer, core/paint/highlight_overlay.cc:712-714 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A higher layer's text-shadow
// does not replace a lower one's (LOU-355).
func TestHighlightLayerStackColors_EachLayerKeepsItsOwnShadows(t *testing.T) {
	stylesheet, err := css.ParseStylesheet(`
		div::highlight(foo) { text-shadow: 1px 1px blue; }
		div::selection { text-shadow: 2px 2px green; }
	`, nil)
	if err != nil {
		t.Fatalf("ParseStylesheet: %v", err)
	}
	stylesheets := []*css.Stylesheet{stylesheet}

	div := &html.Node{Type: html.ElementNode, TagName: "div"}
	tn := textNode("hello")
	div.Children = []*html.Node{tn}
	tn.Parent = div

	divStyle := css.ComputeStyle(div, stylesheets, 800, 600, nil)
	box := &layout.Box{Node: div, Style: divStyle}

	r := &Renderer{
		selectionStylesheets: stylesheets,
		selectionViewportW:   800,
		selectionViewportH:   600,
		nodeBoxIndex:         map[*html.Node]*layout.Box{div: box},
	}

	hc := r.highlightLayerStackColors(div, []highlightLayerName{
		{kind: "custom", name: "foo"},
		{kind: "selection"},
	})
	blue := css.Color{R: 0, G: 0, B: 255, A: 1}
	green := css.Color{R: 0, G: 128, B: 0, A: 1}
	if got := partLayer(t, hc.layers, "custom", "foo").textShadows; len(got) != 1 || got[0].Color != blue {
		t.Errorf("::highlight(foo) shadows = %+v, want its own blue one", got)
	}
	if got := partLayer(t, hc.layers, "selection", "").textShadows; len(got) != 1 || got[0].Color != green {
		t.Errorf("::selection shadows = %+v, want its own green one", got)
	}
}

// TestHighlightLayerStackColors_CustomHighlightBackgroundOnlyDefersForeground
// covers a CodeRabbit finding on LOU-352's PR (#159): a chain-root
// ::highlight() rule authoring ONLY background-color must leave the
// highlight's foreground DEFERRED (hc.foreground == nil, drawText's "use
// the fragment's own per-fragment TextColor" signal — see
// highlightLayerStackColors' doc comment for why nil is load-bearing for
// per-fragment color variation like ::first-letter). Before the fix, the
// authored background set HasAuthorHighlightColors, which skipped the
// custom-highlight non-author-color cleanup in computePseudoElementStyle,
// so the originating element's copied `color` leaked onto the pseudo style
// and hc.foreground came back as a concrete (flattened) color. Blink model:
// an unauthored highlight `color` is currentColor (ColorIsCurrentColor
// defaults true, computed_style_extra_fields.json5:912-918 @ 72259ecf) and
// MaybeResolveColor then defers it to the previous overlay layer
// (highlight_style_utils.cc:300-315) — deferral is per-property, NOT
// disabled by an authored background-color.
func TestHighlightLayerStackColors_CustomHighlightBackgroundOnlyDefersForeground(t *testing.T) {
	stylesheet, err := css.ParseStylesheet(`
		div { color: blue; }
		div::highlight(foo) { background-color: yellow; }
	`, nil)
	if err != nil {
		t.Fatalf("ParseStylesheet: %v", err)
	}
	stylesheets := []*css.Stylesheet{stylesheet}

	div := &html.Node{Type: html.ElementNode, TagName: "div"}
	tn := textNode("hello")
	div.Children = []*html.Node{tn}
	tn.Parent = div

	divStyle := css.ComputeStyle(div, stylesheets, 800, 600, nil)
	box := &layout.Box{Node: div, Style: divStyle}

	r := &Renderer{
		selectionStylesheets: stylesheets,
		selectionViewportW:   800,
		selectionViewportH:   600,
		nodeBoxIndex:         map[*html.Node]*layout.Box{div: box},
	}

	hc := r.highlightLayerStackColors(div, []highlightLayerName{{kind: "custom", name: "foo"}})
	yellow := css.Color{R: 255, G: 255, B: 0, A: 1}
	if bg := partLayer(t, hc.layers, "custom", "foo").background; bg == nil || *bg != yellow {
		t.Fatalf("::highlight(foo) background = %+v, want authored yellow", bg)
	}
	if hc.foreground != nil {
		t.Errorf("hc.foreground = %+v, want nil (defer to the fragment's own color) — the originating element's non-author color must not leak onto a background-only ::highlight() style", *hc.foreground)
	}
}

// TestComputeSelectionSegments_PartialNonCoextensiveOverlap closes LOU-353:
// ::selection and ::target-text PARTIALLY overlapping on the same text node
// (not the coextensive case LOU-349's target-text-004/-005.html exercise).
// Before LOU-354's general highlightSegmentsFromLayers rewrite,
// computeSelectionSegments short-circuited on the first ::selection overlap
// and ignored ::target-text entirely, so the target-text-only portion
// outside the selection got no highlight treatment at all (CodeRabbit,
// LOU-349 PR #149, tagged "Heavy lift" — confirmed real but explicitly out
// of that ticket's scope).
//
// LOU-354's N-layer boundary-point sub-segmentation subsumed this: each
// sub-segment independently resolves its own active layer stack, so a
// target-text range extending beyond (or only partially inside) the
// selection now gets correctly layered without any LOU-353-specific code —
// this test exists to lock that behavior in as a permanent regression
// guard, not to introduce a new fix.
//
// ranges: target-text covers [0,10) ("match text"), selection covers
// [5,15) (" text here") — [0,5) is target-text-only, [5,10) is the overlap
// (selection sits above target-text in the highlight-overlay-stack, so
// its background paints over target-text's), [10,15) is selection-only.
func TestComputeSelectionSegments_PartialNonCoextensiveOverlap(t *testing.T) {
	stylesheet, err := css.ParseStylesheet(`
		p::selection { background-color: cyan; }
		p::target-text { background-color: yellow; }
	`, nil)
	if err != nil {
		t.Fatalf("ParseStylesheet: %v", err)
	}
	stylesheets := []*css.Stylesheet{stylesheet}

	p := &html.Node{Type: html.ElementNode, TagName: "p"}
	tn := textNode("match text here") // len 15: "match"[0:5] " text"[5:10] " here"[10:15]
	p.Children = []*html.Node{tn}
	tn.Parent = p

	box := &layout.Box{Node: p, Text: tn.Text}

	r := &Renderer{
		selectionStylesheets: stylesheets,
		selectionViewportW:   800,
		selectionViewportH:   600,
		nodeBoxIndex:         map[*html.Node]*layout.Box{p: box},
		selectionRange:       &html.Range{StartContainer: tn, StartOffset: 5, EndContainer: tn, EndOffset: 15},
		targetTextRanges:     []*html.Range{{StartContainer: tn, StartOffset: 0, EndContainer: tn, EndOffset: 10}},
	}

	segs, _ := r.computeSelectionSegments(box, tn.Text)

	find := func(start, end int) *selectionSegment {
		for i := range segs {
			if segs[i].start == start && segs[i].end == end {
				return &segs[i]
			}
		}
		t.Fatalf("no segment [%d,%d) in %+v", start, end, segs)
		return nil
	}
	yellow := css.Color{R: 255, G: 255, B: 0, A: 1}
	cyan := css.Color{R: 0, G: 255, B: 255, A: 1}

	// backgrounds: the segment's layer backgrounds, bottom layer first.
	backgrounds := func(seg *selectionSegment) []css.Color {
		var got []css.Color
		for i, pl := range seg.layers {
			if i > 0 && pl.index <= seg.layers[i-1].index {
				t.Errorf("[%d,%d) layers are not bottom layer first: %+v", seg.start, seg.end, seg.layers)
			}
			if pl.background != nil {
				got = append(got, *pl.background)
			}
		}
		return got
	}
	if got := backgrounds(find(0, 5)); !slices.Equal(got, []css.Color{yellow}) {
		t.Errorf("[0,5) (target-text-only) backgrounds = %+v, want target-text's yellow", got)
	}
	if got := backgrounds(find(5, 10)); !slices.Equal(got, []css.Color{yellow, cyan}) {
		t.Errorf("[5,10) (overlap) backgrounds = %+v, want target-text's yellow below selection's cyan", got)
	}
	if got := backgrounds(find(10, 15)); !slices.Equal(got, []css.Color{cyan}) {
		t.Errorf("[10,15) (selection-only) backgrounds = %+v, want selection's cyan", got)
	}
}

// TestHighlightLayerStackColors_BackgroundCurrentColorUsesLayerColor
// (LOU-550): `background-color: currentColor` on a highlight pseudo resolves
// against THIS layer's resolved current color — its own `color`, which for
// `color: currentColor` is the layer below's color, or the originating
// element's color when no layer below has one — not the layer below's
// background-color. Mirrors HighlightStyleUtils::HighlightBackgroundColor →
// ResolveColor(current_layer_color) (core/highlight/highlight_style_utils.cc:
// 255-271, 341-381 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b);
// highlight-painting-currentcolor-002/002a/002b.html.
func TestHighlightLayerStackColors_BackgroundCurrentColorUsesLayerColor(t *testing.T) {
	stylesheet, err := css.ParseStylesheet(`
		div { color: black; }
		div::highlight(b) { color: lime; background-color: blue; }
		div::selection { color: currentColor; background-color: currentColor; }
	`, nil)
	if err != nil {
		t.Fatalf("ParseStylesheet: %v", err)
	}
	stylesheets := []*css.Stylesheet{stylesheet}

	div := &html.Node{Type: html.ElementNode, TagName: "div"}
	tn := textNode("hello")
	div.Children = []*html.Node{tn}
	tn.Parent = div

	divStyle := css.ComputeStyle(div, stylesheets, 800, 600, nil)
	box := &layout.Box{Node: div, Style: divStyle}
	r := &Renderer{
		selectionStylesheets: stylesheets,
		selectionViewportW:   800,
		selectionViewportH:   600,
		nodeBoxIndex:         map[*html.Node]*layout.Box{div: box},
	}

	lime := css.Color{R: 0, G: 255, B: 0, A: 1}
	hc := r.highlightLayerStackColors(div, []highlightLayerName{
		{kind: "custom", name: "b"},
		{kind: "selection"},
	})
	if bg := partLayer(t, hc.layers, "selection", "").background; bg == nil || *bg != lime {
		t.Errorf("selection over ::highlight(b): background = %v, want the layer's current color lime", bg)
	}

	black := divStyle.GetColor()
	hc = r.highlightLayerStackColors(div, []highlightLayerName{{kind: "selection"}})
	if bg := partLayer(t, hc.layers, "selection", "").background; bg == nil || *bg != black {
		t.Errorf("selection alone: background = %v, want the originating color %v", bg, black)
	}
}

// TestSelectionRectCrossAxis_UnitesTextAndLineBox pins Blink's selection
// rect in the block direction: the text fragment's rect united with its
// containing line box's, min of the tops and max of the bottoms
// (InlineCursor::CurrentLocalSelectionRectForText → ExpandSelectionRectToLineHeight,
// core/layout/inline/inline_cursor.cc:520-546 and :57-79 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which HighlightPainter paints
// (SelectionPaintState::ComputeSelectionRectIfNeeded,
// core/paint/highlight_painter.cc:317-324, same SHA).
func TestSelectionRectCrossAxis_UnitesTextAndLineBox(t *testing.T) {
	for _, tc := range []struct {
		name                 string
		line, text           layout.Box
		vertical             bool
		wantOrigin, wantSize float64
	}{
		{"line taller than text", layout.Box{Y: 0, Height: 40}, layout.Box{Y: 11, Height: 17}, false, 0, 40},
		{"text taller than line", layout.Box{Y: 5, Height: 8}, layout.Box{Y: 0, Height: 17}, false, 0, 17},
		{"text overhangs the line's end", layout.Box{Y: 0, Height: 10}, layout.Box{Y: 4, Height: 17}, false, 0, 21},
		{"vertical: X and Width", layout.Box{X: 0, Width: 40}, layout.Box{X: 11, Width: 17}, true, 0, 40},
	} {
		line, text := tc.line, tc.text
		line.IsLineBox = true
		text.Text = "x"
		text.Parent = &line
		line.Children = []*layout.Box{&text}
		if o, s := selectionRectCrossAxis(&text, tc.vertical); o != tc.wantOrigin || s != tc.wantSize {
			t.Errorf("%s: selection cross axis = (%v, %v), want (%v, %v)", tc.name, o, s, tc.wantOrigin, tc.wantSize)
		}
	}
}

// highlightPartDecorations recolors the originating decorations with the
// part's color, gives a layer decoration with no color yet the fragment's
// originating color, and points every layer decoration at the fragment's
// style, which the painters read the direction from.
func TestHighlightPartDecorations(t *testing.T) {
	red := css.Color{R: 255, A: 1}
	lime := css.Color{G: 255, A: 1}
	blue := css.Color{B: 255, A: 1}
	fuchsia := css.Color{R: 255, B: 255, A: 1}
	decorating, pseudo, fragment := css.NewStyle(), css.NewStyle(), css.NewStyle()

	got := highlightPartDecorations(
		[]css.AppliedTextDecoration{{Lines: css.TextDecorationLineUnderline, Color: blue, HasColor: true, SourceStyle: decorating}},
		[]css.AppliedTextDecoration{
			{Lines: css.TextDecorationLineLineThrough, SourceStyle: pseudo},
			{Lines: css.TextDecorationLineOverline, Color: fuchsia, HasColor: true, SourceStyle: pseudo},
		},
		red, lime, fragment)

	want := []struct {
		lines  css.TextDecorationLine
		color  css.Color
		source *css.Style
	}{
		{css.TextDecorationLineUnderline, lime, decorating},
		{css.TextDecorationLineLineThrough, red, fragment},
		{css.TextDecorationLineOverline, fuchsia, fragment},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d decorations, want %d", len(got), len(want))
	}
	for i, w := range want {
		if got[i].Lines != w.lines || got[i].Color != w.color || !got[i].HasColor || got[i].SourceStyle != w.source {
			t.Errorf("decoration %d = {lines %v, color %v, hasColor %v, source %p}, want {%v, %v, true, %p}",
				i, got[i].Lines, got[i].Color, got[i].HasColor, got[i].SourceStyle, w.lines, w.color, w.source)
		}
	}
	if got := highlightPartDecorations(nil, nil, red, lime, fragment); got != nil {
		t.Errorf("no decorations: got %v, want nil", got)
	}
}

// TestComputeSelectionSegments_SelectionOnly: selectionOnly is the marker
// half of HighlightPainter::ComputePaintCase's kFastSelection
// (core/paint/highlight_painter.cc:660-706 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The selection must be over
// the fragment, and the fragment's text node must carry no ::target-text or
// ::highlight() range anywhere: Blink's target_ and custom_ are the node's
// markers, so one outside the fragment still means overlay painting.
func TestComputeSelectionSegments_SelectionOnly(t *testing.T) {
	const text = "match text here" // two fragments: "match text" and " here"
	rng := func(tn *html.Node, start, end int) *html.Range {
		return &html.Range{StartContainer: tn, StartOffset: start, EndContainer: tn, EndOffset: end}
	}
	for _, tc := range []struct {
		name      string
		selection [2]int
		target    *[2]int // a ::target-text range, if any
		custom    *[2]int // a ::highlight(h) range, if any
		want      bool
	}{
		{name: "selection alone", selection: [2]int{0, 5}, want: true},
		{name: "selection in the other fragment", selection: [2]int{10, 15}, want: false},
		{name: "target-text over the selection", selection: [2]int{0, 5}, target: &[2]int{2, 8}, want: false},
		{name: "target-text in the other fragment", selection: [2]int{0, 5}, target: &[2]int{11, 15}, want: false},
		{name: "custom highlight in the other fragment", selection: [2]int{0, 5}, custom: &[2]int{11, 15}, want: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := &html.Node{Type: html.ElementNode, TagName: "p"}
			tn := textNode(text)
			p.Children = []*html.Node{tn}
			tn.Parent = p
			box := &layout.Box{Node: p, Text: text[:10]}
			r := &Renderer{
				nodeBoxIndex:   map[*html.Node]*layout.Box{p: box},
				selectionRange: rng(tn, tc.selection[0], tc.selection[1]),
			}
			if tc.target != nil {
				r.targetTextRanges = []*html.Range{rng(tn, tc.target[0], tc.target[1])}
			}
			if tc.custom != nil {
				r.customHighlights = map[string][]*html.Range{"h": {rng(tn, tc.custom[0], tc.custom[1])}}
				r.customHighlightOrder = []string{"h"}
			}
			if _, got := r.computeSelectionSegments(box, box.Text); got != tc.want {
				t.Errorf("selectionOnly = %v, want %v", got, tc.want)
			}
		})
	}
}

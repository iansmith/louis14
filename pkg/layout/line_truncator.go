package layout

import (
	"regexp"
	"slices"
	"sort"
	"strings"

	xbidi "golang.org/x/text/unicode/bidi"

	"louis14/pkg/css"
	"louis14/pkg/text"
)

// LineTruncator truncates a line that overflows a block with
// 'text-overflow' other than clip: it hides the children past the ellipsis,
// truncates the child the ellipsis follows, and places the ellipsis, in the
// line's style, next to it. Mirrors Blink's LineTruncator
// (inline/line_truncator.cc @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// Not ported: TruncateLineInTheMiddle (<input type=file>) and the line-clamp
// ellipsis.
type LineTruncator struct {
	lineStyle      *css.Style
	availableWidth float64
	lineDirection  Direction
	fonts          text.FontConfig

	ellipsisShapeResults []ellipsisShapeResult // in visual order
	ellipsisWidth        float64
}

// ellipsisShapeResult is one run of the ellipsis. Mirrors
// LineTruncator::EllipsisShapeResult (line_truncator.h:106-119 @ feb46ee8).
type ellipsisShapeResult struct {
	text        string // logical order
	bidiLevel   int
	shapeResult *text.ShapeResult
	width       float64
}

// NewLineTruncator creates a truncator for a line whose style (the block's,
// or its first-line style on the first line) is lineStyle and whose line
// opportunity, less text-indent, is availableWidth. Mirrors the
// LineTruncator constructor (line_truncator.cc:30-40).
func NewLineTruncator(lineStyle *css.Style, availableWidth float64, lineDirection Direction, fonts text.FontConfig) *LineTruncator {
	return &LineTruncator{
		lineStyle:      lineStyle,
		availableWidth: availableWidth,
		lineDirection:  lineDirection,
		fonts:          fonts,
	}
}

// LineBoxPlacement is what TruncateLine needs from the line box builder to
// place the ellipsis: the text-align offset already folded into the
// children's inline offsets (Blink applies it to the line box after
// truncating, inline_layout_algorithm.cc:470-479), the line's baseline
// position, and the paint group of fragments on the line. no Blink analog:
// Blink reads these from InlineLayoutStateStack and FontHeight.
type LineBoxPlacement struct {
	LineOffsetForTextAlign float64
	MaxAscent              float64
	WritingDirection       WritingDirectionMode
	CentralBaseline        bool
	PaintGroup             *InlineItem
}

func (t *LineTruncator) isLtr() bool { return t.lineDirection != DirectionRTL }

// ComputeEllipsisText returns the <string> value of text-overflow, its forced
// line breaks suppressed, else U+2026, or "..." when the line style's font has
// no glyph for it. Mirrors LineTruncator::ComputeEllipsisText
// (line_truncator.cc:97-107 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (t *LineTruncator) ComputeEllipsisText() string {
	if t.lineStyle.GetTextOverflow() == css.TextOverflowString {
		return suppressLineBreaks(t.lineStyle.GetTextOverflowString())
	}
	fontSize, _, _, _, _ := fontPropsFromStyle(t.lineStyle)
	if text.GlyphForCharacter(resolveFontPath(t.lineStyle, t.fonts), fontSize, '…') != 0 {
		return "…"
	}
	return "..."
}

// forcedLineBreaks matches a sequence of the forced line breaks of CSS Text 3
// (IsForcedLineBreak, line_truncator.cc:38-42 @ feb46ee8).
var forcedLineBreaks = regexp.MustCompile("[\n\v\f\u0085\u2028\u2029]+")

// suppressLineBreaks replaces each sequence of forced line breaks in s with
// one space. Mirrors SuppressLineBreaks (line_truncator.cc:44-76 @ feb46ee8).
func suppressLineBreaks(s string) string {
	return forcedLineBreaks.ReplaceAllString(s, " ")
}

// SetupEllipsis shapes the ellipsis text and sums its inline size. Text that
// may hold right-to-left characters is split into bidi runs if the line is
// right-to-left or the text has both directions: the runs are in visual order,
// the line's direction being the base direction, and each is shaped alone in
// its own direction. Other text is one run of level 0, shaped in the line's
// direction. Mirrors LineTruncator::SetupEllipsis (line_truncator.cc:109-142
// @ feb46ee8).
func (t *LineTruncator) SetupEllipsis() {
	t.ellipsisShapeResults, t.ellipsisWidth = nil, 0
	ellipsisText := t.ComputeEllipsisText()
	if maybeBidiRtl(ellipsisText) && (!t.isLtr() || isMixedInLtrParagraph(ellipsisText)) {
		runes := []rune(ellipsisText)
		levels, _ := resolveBidiRunes(runes, func([]rune) int { return t.lineDirection.level() })
		for _, run := range visualBidiRuns(levels) {
			t.addEllipsisShapeResult(string(runes[run.start:run.end]), run.level, run.level)
		}
		return
	}
	t.addEllipsisShapeResult(ellipsisText, t.lineDirection.level(), 0)
}

// addEllipsisShapeResult adds s, shaped in the direction of shapeLevel, to
// the end of the ellipsis as a run of bidiLevel.
func (t *LineTruncator) addEllipsisShapeResult(s string, shapeLevel, bidiLevel int) {
	result := textShapeResult(s, t.lineStyle, shapeLevel, t.fonts)
	width := result.SnappedWidth().Float64()
	t.ellipsisShapeResults = append(t.ellipsisShapeResults, ellipsisShapeResult{
		text:        s,
		bidiLevel:   bidiLevel,
		shapeResult: result,
		width:       width,
	})
	t.ellipsisWidth += width
}

// maybeBidiRtl reports whether s may hold right-to-left text: whether it has
// a character in the ranges of unicode::MaybeBidiRtl (platform/text/
// character.h:303-336 @ feb46ee8), which are wider than the right-to-left
// scripts. Blink tests UTF-16 units, so every character above U+FFFF, a
// surrogate pair, is in them.
func maybeBidiRtl(s string) bool {
	return strings.ContainsFunc(s, func(c rune) bool {
		return c > 0xFFFF || c >= 0x0590 && c < 0xFF00 &&
			c != 0x200B && // zero width space
			!(c >= 0x2010 && c <= 0x2029) && // general punctuation
			!(c >= 0x206A && c <= 0xD7FF) // CJK etc., up to the surrogates
	})
}

// isMixedInLtrParagraph reports whether ICU finds both directions in s, set in
// a left-to-right paragraph, so that BidiParagraph::IsUnidirectional does not
// hold. The paragraph level supplies the left-to-right direction, so
// right-to-left text alone is mixed. The other is a right-to-left letter,
// embedding, override or isolate, or an Arabic number together with a
// character that may turn neutral, anywhere in s. Mirrors directionFromFlags
// (unicode-org/icu, icu4c/source/common/ubidi.cpp:1017-1027 @
// 37111b824325da8a7d0500c7073372d2d65c0334), on each character's own bidi
// class.
func isMixedInLtrParagraph(s string) bool {
	arabicNumber, neutral := false, false
	for _, c := range s {
		props, _ := xbidi.LookupRune(c)
		switch props.Class() {
		case xbidi.R, xbidi.AL, xbidi.RLE, xbidi.RLO, xbidi.RLI:
			return true
		case xbidi.AN:
			arabicNumber = true
		case xbidi.ON, xbidi.CS, xbidi.ES, xbidi.ET, xbidi.WS, xbidi.B, xbidi.S, xbidi.BN,
			xbidi.LRE, xbidi.LRO, xbidi.PDF, xbidi.LRI, xbidi.FSI, xbidi.PDI:
			neutral = true
		}
	}
	return arabicNumber && neutral
}

// bidiRun is the runes from start to before end, all of one level
// (BidiParagraph::Run).
type bidiRun struct{ start, end, level int }

// visualBidiRuns returns the runs of equal level of levels in visual order, by
// UAX#9 rule L2. Mirrors BidiParagraph::GetVisualRuns
// (platform/text/bidi_paragraph.cc:131-152 @ feb46ee8).
func visualBidiRuns(levels []int) []bidiRun {
	var runs []bidiRun
	highest := 0
	for start, end := 0, 1; start < len(levels); start, end = end, end+1 {
		for end < len(levels) && levels[end] == levels[start] {
			end++
		}
		runs = append(runs, bidiRun{start, end, levels[start]})
		highest = max(highest, levels[start])
	}
	// From the highest level down, reverse each stretch of runs at that level
	// or above.
	for level := highest; level > 0; level-- {
		for i := 0; i < len(runs); i++ {
			j := i
			for j < len(runs) && runs[j].level >= level {
				j++
			}
			slices.Reverse(runs[i:j])
			i = j
		}
	}
	return runs
}

// TruncateLine truncates lineBox, whose content is lineWidth wide, and
// returns the line's new inline size. Mirrors LineTruncator::TruncateLine
// (line_truncator.cc:173-240).
func (t *LineTruncator) TruncateLine(lineWidth float64, lineBox *LogicalLineItems, p LineBoxPlacement) float64 {
	t.SetupEllipsis()

	// The in-flow children in visual order: Blink's line box holds them in
	// that order, louis14's in paint order (inline box backgrounds first).
	var inFlow []int
	for i := range *lineBox {
		if (*lineBox)[i].HasInFlowFragment() {
			inFlow = append(inFlow, i)
		}
	}
	if len(inFlow) == 0 {
		return lineWidth
	}
	sort.SliceStable(inFlow, func(a, b int) bool {
		return (*lineBox)[inFlow[a]].Offset.InlineOffset < (*lineBox)[inFlow[b]].Offset.InlineOffset
	})

	// Loop children from the logical last to the logical first to determine
	// where to place the ellipsis.
	ellipsized := -1
	var truncated *LogicalLineItem
	if t.isLtr() {
		first := inFlow[0]
		for k := len(inFlow) - 1; k >= 0; k-- {
			i := inFlow[k]
			if ok, tc := t.EllipsizeChild(lineWidth, i == first, &(*lineBox)[i], p); ok {
				ellipsized, truncated = i, tc
				break
			}
		}
	} else {
		first := inFlow[len(inFlow)-1]
		for _, i := range inFlow {
			if ok, tc := t.EllipsizeChild(lineWidth, i == first, &(*lineBox)[i], p); ok {
				ellipsized, truncated = i, tc
				break
			}
		}
	}

	// Abort if ellipsis could not be placed.
	if ellipsized < 0 {
		return lineWidth
	}

	// Truncate the text fragment if needed: hide the original and insert
	// the truncated one after it.
	if truncated != nil {
		toTruncate := (*lineBox)[ellipsized]
		if !t.isLtr() {
			truncated.Offset.InlineOffset += toTruncate.InlineSize - truncated.InlineSize
		}
		lineBox.InsertChild(ellipsized+1, *truncated)
		t.HideChild(&(*lineBox)[ellipsized])
		ellipsized++
	}

	ellipsisOffset := t.PlaceEllipsisNextTo(lineBox, ellipsized, p)
	return max(ellipsisOffset-p.LineOffsetForTextAlign+t.ellipsisWidth, lineWidth)
}

// PlaceEllipsisNextTo adds the ellipsis next to the child at index
// ellipsized, a fragment for each of its runs from left to right, and returns
// its inline offset. Mirrors LineTruncator::PlaceEllipsisNextTo
// (line_truncator.cc:144-189 @ feb46ee8): the ellipsis is styled by the line
// style and sits on the line's baseline.
func (t *LineTruncator) PlaceEllipsisNextTo(lineBox *LogicalLineItems, ellipsized int, p LineBoxPlacement) float64 {
	child := (*lineBox)[ellipsized]
	offset := child.Offset.InlineOffset + child.InlineSize
	if !t.isLtr() {
		offset = child.Offset.InlineOffset - t.ellipsisWidth
	}
	ascent, textHeight := textFragmentMetrics(t.lineStyle, t.fonts, p.WritingDirection, p.CentralBaseline)
	node := child.Fragment.Node
	if child.LayoutResult != nil && node != nil {
		// The ellipsis is associated with the atomic inline, but it is text
		// of the block, not a box of the atomic inline's element.
		node = flatTreeParentNode(node)
	}
	style := unspacedStyle(t.lineStyle)
	runOffset := offset
	for _, run := range t.ellipsisShapeResults {
		lineBox.AddChild(LogicalLineItem{
			Fragment: &PhysicalFragment{
				Size: oldSizeToGeom(ToPhysicalSize(LogicalSize{
					InlineSize: run.width,
					BlockSize:  textHeight,
				}, p.WritingDirection.WM)),
				Type:             FragmentText,
				TextContent:      run.text,
				TextShapeResult:  run.shapeResult,
				Node:             node,
				Style:            style,
				WritingDirection: p.WritingDirection,
				PaintGroup:       p.PaintGroup,
				IsEllipsis:       true,
				BidiLevel:        run.bidiLevel,
			},
			Offset:         LogicalOffset{InlineOffset: runOffset, BlockOffset: p.MaxAscent - ascent},
			RelativeOffset: child.RelativeOffset,
			InlineSize:     run.width,
		})
		runOffset += run.width
	}
	return offset
}

// unspacedStyle returns style without letter-spacing and word-spacing, the
// style of the ellipsis and hyphen boxes: Blink shapes both with no
// ShapeResultSpacing, and paint spaces a box's text as its style says. They
// still have no ligatures in letter-spaced text (text.GetFontFeatures).
func unspacedStyle(style *css.Style) *css.Style {
	if style.GetLetterSpacing() == 0 && style.GetWordSpacing() == 0 {
		return style
	}
	unspaced := style.Clone()
	if style.GetLetterSpacing() != 0 {
		unspaced.Set("font-variant-ligatures", "none")
	}
	unspaced.Set("letter-spacing", "normal")
	unspaced.Set("word-spacing", "normal")
	return unspaced
}

// HideChild hides child from paint, keeping its geometry. Mirrors
// LineTruncator::HideChild (line_truncator.cc:450-475). An atomic inline's
// fragment may be a cached layout result's, so it is hidden through a copy.
func (t *LineTruncator) HideChild(child *LogicalLineItem) {
	if child.LayoutResult != nil {
		// Need to propagate OOF descendants in this inline-block child.
		if len(child.LayoutResult.PropagatedOOFCandidates) > 0 {
			return
		}
		hidden := *child.Fragment
		child.Fragment = &hidden
	}
	child.Fragment.IsHiddenForPaint = true
}

// EllipsizeChild reports whether the ellipsis goes next to child; it may
// return the truncated child to put in its place, and may hide child.
// Mirrors LineTruncator::EllipsizeChild (line_truncator.cc:480-529).
func (t *LineTruncator) EllipsizeChild(lineWidth float64, isFirstChild bool, child *LogicalLineItem, p LineBoxPlacement) (bool, *LogicalLineItem) {
	// Can't place ellipsis if this child is completely outside of the box.
	inlineOffset := child.Offset.InlineOffset - p.LineOffsetForTextAlign
	childInlineOffset := inlineOffset
	if !t.isLtr() {
		childInlineOffset = lineWidth - (inlineOffset + child.InlineSize)
	}
	spaceForChild := t.availableWidth - childInlineOffset
	if spaceForChild <= 0 {
		// This child is outside of the content box, but we still need to
		// hide it.
		if !isFirstChild {
			t.HideChild(child)
		}
		return false, nil
	}

	// If child can fit in the space, truncate this line at its end.
	spaceForChild -= t.ellipsisWidth
	if spaceForChild >= child.InlineSize {
		return true, nil
	}

	// If not all of this child can fit, try to truncate.
	if ok, truncated := t.TruncateChild(spaceForChild, isFirstChild, child, p); ok {
		return true, truncated
	}

	// This child is partially in the box, but it can't be truncated to
	// fit. It should not be visible because an earlier sibling will be
	// truncated.
	if !isFirstChild {
		t.HideChild(child)
	}
	return false, nil
}

// TruncateChild truncates child to spaceForChild. It reports true, with a
// nil child, for a first child that cannot be truncated: the spec clips
// rather than ellipses the first character or atomic inline of a line.
// Mirrors LineTruncator::TruncateChild (line_truncator.cc:536-570).
func (t *LineTruncator) TruncateChild(spaceForChild float64, isFirstChild bool, child *LogicalLineItem, p LineBoxPlacement) (bool, *LogicalLineItem) {
	// If the space is not enough, try the next child.
	if spaceForChild <= 0 && !isFirstChild {
		return false, nil
	}

	// Only text fragments can be truncated.
	if !child.InlineItem.hasTextFragment() {
		return isFirstChild, nil
	}

	clusters := clusterEnds(child.Fragment)
	offsetToFit := t.OffsetToFit(child, clusters, spaceForChild)
	switch {
	case offsetToFit == 0 && !isFirstChild:
		return false, nil
	case offsetToFit == 0:
		offsetToFit = min(1, len(clusters))
	case offsetToFit == len(clusters) && isFirstChild:
		offsetToFit--
	}
	// All of a later child fits when only the letter-spacing after it does
	// not: the segment of a cut fragment holds that spacing
	// (segmentFontOrientation).
	truncated := t.TruncateText(child, clusters, offsetToFit, p.WritingDirection)
	return true, &truncated
}

// keepsLogicalStart reports whether truncating child keeps the start of its
// text: the part next to the line's start edge is the text's logical start
// when the text runs in the line's direction, its logical end otherwise.
func (t *LineTruncator) keepsLogicalStart(child *LogicalLineItem) bool {
	return t.lineDirection == DirectionFromLevel(child.Fragment.BidiLevel)
}

// clusterEnds are the offsets in the text of fragment, its end included, it can
// be cut at: between two grapheme clusters (UAX #29) that no glyph, as that of
// a ligature, holds both of.
func clusterEnds(fragment *PhysicalFragment) []int {
	ends := text.GraphemeClusterEnds(fragment.TextContent)
	if fragment.TextShapeResult == nil {
		return ends
	}
	glyphs := fragment.TextShapeResult.Clusters()
	return slices.DeleteFunc(ends, func(end int) bool {
		_, startsGlyph := slices.BinarySearchFunc(glyphs, end, func(c text.ShapeResultCluster, end int) int { return c.Start - end })
		return !startsGlyph && end < len(fragment.TextContent)
	})
}

// keptRange is the range of the text of child that truncating it to n clusters
// keeps.
func (t *LineTruncator) keptRange(child *LogicalLineItem, clusters []int, n int) (from, to int) {
	size := len(child.Fragment.TextContent)
	switch {
	case t.keepsLogicalStart(child):
		if n == 0 {
			return 0, 0
		}
		return 0, clusters[n-1]
	case n == len(clusters):
		return 0, size
	}
	return clusters[len(clusters)-n-1], size
}

// keptInlineSize is the inline size of the text truncating child to n clusters
// keeps, in the shape result of child. Tabs keep the widths their place on the
// line gave them: only the leftmost of them, in either direction of the text,
// can have another width than the tab stops are apart (see
// LineBreaker.tabsSize), and a left-to-right line keeps the left end of child.
func (t *LineTruncator) keptInlineSize(child *LogicalLineItem, clusters []int, n int) float64 {
	interval := child.Fragment.TabStopInterval
	switch {
	case !child.InlineItem.isTab():
		from, to := t.keptRange(child, clusters, n)
		return widthInResult(child.Fragment.TextShapeResult, child.Fragment.TextContent, from, to, child.Fragment.Style)
	case n == 0:
		return 0
	case t.lineDirection == DirectionLTR || n == len(clusters):
		return child.InlineSize - float64(len(clusters)-n)*interval
	}
	return float64(n) * interval
}

// OffsetToFit returns how many clusters of child, counted from the line's start
// edge, fit in width. Stands in for ShapeResult::OffsetToFit
// (platform/fonts/shaping/shape_result.cc:683-693 @ a9f50e52, :802-812 @
// feb46ee8), which reads the positions of the shape result with the spacing in
// them.
func (t *LineTruncator) OffsetToFit(child *LogicalLineItem, clusters []int, width float64) int {
	// The kept width grows with the cluster count: binary-search it.
	return sort.Search(len(clusters), func(n int) bool {
		return t.keptInlineSize(child, clusters, n+1) > width+offsetToFitEpsilon
	})
}

// TruncateText returns child truncated to n clusters from the
// line's start edge, at child's offset, with the range of the text it keeps.
// Mirrors LineTruncator::TruncateText (line_truncator.cc:612-631 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (t *LineTruncator) TruncateText(child *LogicalLineItem, clusters []int, n int, wdm WritingDirectionMode) LogicalLineItem {
	from, to := t.keptRange(child, clusters, n)
	inlineSize := t.keptInlineSize(child, clusters, n)
	frag := *child.Fragment
	kept := frag.TextContent[from:to]
	frag.TextContent = kept
	frag.setTextRange(frag.TextOffset, frag.laidText, from, to)
	// The kept text is measured with no spacing after its last character, and
	// that of child is another character's. A tab's size is its tab stop's.
	frag.LeftOutSpacing = 0
	if !child.InlineItem.isTab() {
		frag.LeftOutSpacing = leftOutLetterSpacing(frag.Style, kept)
	}
	frag.TextShapeResult = shapeResultPart(frag.TextShapeResult, kept, from, frag.Style, t.fonts)
	frag.Size = oldSizeToGeom(ToPhysicalSize(LogicalSize{
		InlineSize: inlineSize,
		BlockSize:  ToLogicalSize(geomSizeToOld(child.Fragment.Size), wdm.WM).BlockSize,
	}, wdm.WM))
	truncated := *child
	truncated.Fragment = &frag
	truncated.InlineSize = inlineSize
	return truncated
}

// offsetToFitEpsilon absorbs float error when comparing a measured width
// with the space for it.
const offsetToFitEpsilon = 1.0 / 128

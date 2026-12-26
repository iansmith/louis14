package layout

import (
	"math"
	"strings"

	"louis14/pkg/css"
	"louis14/pkg/html"
	"louis14/pkg/text"
)

// surfaceRubyColumnOOFCandidates surfaces out-of-flow descendants buried in a
// ruby column's base and annotation sub-lines as OOF candidates, queued with
// add for the outer line. An OOF child of a ruby element (e.g. an abs-pos <span>
// inside an <rb>) is collected into the column's sub-LineInfo by
// CreateSubLineInfo, so it never appears in the outer line.Results and would
// otherwise be dropped. The inline containing block comes from the
// already-built positionedInlineMap (keyed by the shared *InlineItem
// pointers), which maps the OOF to its nearest positioned inline ancestor
// (the rel <rb>/<rbc>/<ruby>). Recurses into nested ruby columns.
//
// Mirrors Blink's InlineLayoutAlgorithm propagating positioned descendants
// found inside ruby columns into the algorithm's OOF candidate list (ruby
// vetted @ Chromium 4883d11fef4a8713e32cd582ecef6dc5457c8c3f). The surfaced
// candidate is later resolved by the normal ComputeInlineContainerGeometry
// path; correct geometry for <rb>/<rbc> additionally needs their sub-line box
// fragments (LOU-311).
func surfaceRubyColumnOOFCandidates(
	column *InlineItemResultRubyColumn,
	lineWDM WritingDirectionMode,
	inlineOrigin, blockOffset float64,
	positionedInlineMap map[*InlineItem]*html.Node,
	add func(OutOfFlowCandidate),
) {
	if column == nil {
		return
	}
	surfaceSubLineOOFCandidates(column.BaseLine, lineWDM, inlineOrigin, blockOffset, positionedInlineMap, add)
	for _, anno := range column.AnnotationLines {
		surfaceSubLineOOFCandidates(anno, lineWDM, inlineOrigin, blockOffset, positionedInlineMap, add)
	}
}

func surfaceSubLineOOFCandidates(
	line *LineInfo,
	lineWDM WritingDirectionMode,
	inlineOrigin, blockOffset float64,
	positionedInlineMap map[*InlineItem]*html.Node,
	add func(OutOfFlowCandidate),
) {
	if line == nil {
		return
	}
	for i := range line.Results {
		r := &line.Results[i]
		if r.Item == nil {
			continue
		}
		if r.RubyColumn != nil {
			surfaceRubyColumnOOFCandidates(r.RubyColumn, lineWDM, inlineOrigin, blockOffset, positionedInlineMap, add)
			continue
		}
		if r.Item.Type != InlineItemOutOfFlow || r.Item.LayoutNode == nil {
			continue
		}
		// All sub-line OOFs are stamped at the column's inline start
		// (inlineOrigin); we do not advance per item within the sub-line. The
		// static position only matters for OOFs auto-positioned on the inline
		// axis (no left/right) — the abs-in-ruby cases resolve via insets.
		add(inlineOOFCandidate(r.Item, lineWDM, inlineOrigin, blockOffset, positionedInlineMap[r.Item]))
	}
}

// rubyColumnEmitter is what emitting the ruby columns of a line needs from
// the line: where its ruby lines are, its size and baseline, and the line
// box the fragments go in. no Blink analog: Blink's LogicalLineBuilder adds
// a column's items to the line box before the ruby lines are placed and
// RubyBlockPositionCalculator moves them; louis14 places the ruby lines
// first (createLineBoxEx) and emits each item where it belongs.
type rubyColumnEmitter struct {
	// rbpc holds the line's ruby lines, placed, and its columns' layout
	// annotation metrics.
	rbpc *RubyBlockPositionCalculator
	// lineHeight is the line's block size and maxAscent its baseline from
	// its block-start, both with the annotations it grew by.
	lineHeight, maxAscent float64
	// textContent is the outer InlineItemsData.TextContent: the sub-line
	// breaker (CreateSubLineInfo) shares the same backing buffer, so item
	// TextStart/TextEnd offsets index directly into it.
	textContent string
	// textOffsets gives where each item of a text node starts in its text.
	textOffsets nodeTextOffsets
	// blockStyle is the outer InlineItemsData.ContainerStyle.
	blockStyle      *css.Style
	wdm             WritingDirectionMode
	fonts           text.FontConfig
	centralBaseline bool
	lineBox         *LogicalLineItems
	// atomicInlines is what placeAtomicInline needs from the line.
	atomicInlines subLineAtomicInlines
}

// subLinePlacement is where the items of a ruby base or annotation line go
// in the block direction.
type subLinePlacement struct {
	// blockBaseline is the block-axis position of the baseline for text.
	blockBaseline float64
	// atomicBaseline is the baseline atomic inlines are placed from:
	// blockBaseline before it is rounded for text.
	atomicBaseline float64
	// boxBandTop and boxBandHeight are the line band an inline box fills; a
	// zero band is the font-box model (emitInlineBox).
	boxBandTop, boxBandHeight float64
	// isBaseLine marks a line whose items are items of the line box: the
	// base line of a column of the line, or of a column in such a base
	// line. Its text is part of the line's in-flow content: Blink adds the
	// base's items to the line box and the annotations' to their own lines
	// (LogicalLineBuilder::PlaceRubyColumn, inline/logical_line_builder.cc:
	// 598-616 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	isBaseLine bool
	// rubyTextOuterGroup is the paint group around the ruby-text box whose
	// annotation the line is, or is in; nil outside ruby text (paintGroup).
	rubyTextOuterGroup *InlineItem
}

// paintGroup is the paint group of a sub-line's fragment whose item is in the
// group g. A group around a ruby-text box is not its contents':
// blink::LayoutObject::PaintingLayer goes from ruby-text to its containing
// block, not to its parent, as "physical fragments and fragment items for
// ruby-text boxes are not managed by inline parents" (core/layout/
// layout_object.cc:1218-1222 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b;
// :1340-1344, ContainingBox, @ feb46ee808abee961e9321277b70b55697d3f8ad).
// Content with no layer of its own is therefore in no group of the ruby or of
// the inline boxes around it. A group inside the box keeps its
// EnclosingPaintGroup: its layer still nests in the outer ones.
//
// placeAtomicInline does not ask: an atomic inline with a layer of its own, or
// holding one, stays in the outer groups. One with neither stays in them too,
// where Chrome paints it outside them (not modeled).
func (p subLinePlacement) paintGroup(g *InlineItem) *InlineItem {
	if g == p.rubyTextOuterGroup {
		return nil
	}
	return g
}

// emitRubyColumnFragments emits the fragments of a ruby column: its base
// line at base, and each annotation line on the ruby line of its level.
// columnInlineOffset is where the column starts in the line.
//
// The base's items go where base says: on the line's baseline for a column
// of the line, and where the items around it are for a column in a base or
// annotation line, whose items Blink adds to that same line
// (LogicalLineBuilder::PlaceRubyColumn handing its line box to
// HandleItemResults, third_party/blink/renderer/core/layout/inline/
// logical_line_builder.cc:598-600, :289-291 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// An annotation goes on the ruby line of its level
// (LogicalRubyColumn.rubyLine), whose block-start edge annotationBlockStart
// places (= 0 in line-local coords for the default `ruby-position: over`
// case where the line grew its ascent to make room above) and whose
// baseline is the ruby line's metrics from that edge. Every annotation of a
// level is on that one baseline. That holds for the annotation of a ruby in
// ruby text too: its ruby line is placed from the line's base baseline like
// the others (RubyBlockPositionCalculator.PlaceLines).
//
// A sub-line narrower than the column is aligned in it by ApplyRubyAlign,
// each with its own line style.
//
// emphasisColumn is the column the text-emphasis marks of the items around
// this column clear (RubyBlockPositionCalculator.matchedColumn), nil for a
// column of the line or of an annotation line.
//
// createLineBoxEx has placed the ruby lines before it calls this (see its
// RubyBlockPositionCalculator step for the Blink flow).
func (c rubyColumnEmitter) emitRubyColumnFragments(
	column *InlineItemResultRubyColumn,
	columnInlineOffset float64,
	base subLinePlacement,
	relativeOffset LogicalOffset,
	emphasisColumn *LogicalRubyColumn,
) (firstItemRelativeOffset LogicalOffset) {
	// The base line is aligned in the column by its ruby-align
	// (blink::LogicalLineBuilder::PlaceRubyColumn, third_party/blink/
	// renderer/core/layout/inline/logical_line_builder.cc:582-585 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). louis14 never treats it as
	// on a line edge: PlaceRubyColumn sets on_start_edge / on_end_edge only
	// for a justified outer line (:556-580), which is not ported, and never
	// for a column in a ruby line.
	//
	// relativeOffset is that of the inline boxes the column is in. The
	// annotation lines start with the offset at the base's first item
	// (emitSubLineTextFragments), which is the result: the first item of
	// this base is that of a base it starts too.
	firstItemRelativeOffset = relativeOffset
	if column.BaseLine != nil {
		lineLeft, _, expansion := ApplyRubyAlign(column.InlineSize, false, false, column.BaseLine, c.textContent)
		firstItemRelativeOffset = subLineEmitter{
			rubyColumnEmitter: c,
			subLinePlacement:  base,
			justifyExpansion:  expansion,
			relativeOffset:    relativeOffset,
			emphasisColumn:    c.rbpc.matchedColumn(emphasisColumn, column),
		}.emitSubLineTextFragments(column.BaseLine, columnInlineOffset+lineLeft)
	}

	for i, anno := range column.AnnotationLines {
		if anno == nil {
			continue
		}
		logicalColumn := c.rbpc.logicalColumn(column, i)
		if logicalColumn == nil {
			// The calculator was not given this column, so there is nowhere
			// to put its annotation. createLineBoxEx groups every column
			// under line.Results before it emits them, so this does not
			// happen.
			continue
		}
		rubyLine := logicalColumn.rubyLine
		annotationBlockTop := annotationBlockStart(c.maxAscent, rubyLine.start, rubyLine.metrics.LineHeight(), c.lineHeight, rubyLine.side(), c.wdm)
		// The ruby line's metrics toward the block-start, which is
		// line-under in flipped lines.
		annotationAscent, _ := c.wdm.lineToBlock(rubyLine.metrics.Ascent, rubyLine.metrics.Descent)
		// Each annotation line is aligned in the column by its own style
		// (blink::LogicalLineBuilder::PlaceRubyAnnotation,
		// logical_line_builder.cc:643-649, :667-668 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), never on a line edge.
		lineLeft, _, expansion := ApplyRubyAlign(column.InlineSize, false, false, anno, c.textContent)
		// The line's first item is the ruby-text box's open tag.
		var outerGroup *InlineItem
		if len(anno.Results) > 0 {
			outerGroup = anno.Results[0].Item.EnclosingPaintGroup
		}
		// The ruby line's baseline is annotationAscent below its block top
		// (the ruby line's metrics, RubyLine::UpdateMetrics,
		// ruby_utils.cc:1385-1404 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; ComputeEmHeight gives
		// text whole pixels on the alphabetic baseline, possibly a half
		// pixel on the central one). Atomic inlines sit on it as it is.
		// Text sits on it rounded, to match the integer ascent paint snaps
		// to (`int_ascent_` via `lroundf`, text_fragment_painter.cc:517-522
		// @ 574216cbb0c2b86a39c1d41ad85b2891a050b44c), which emitTextItem
		// subtracts from blockBaseline to get blockPos, so the painted
		// baseline lands where the renderer paints any other text fragment
		// and where emphasis-mark Y is measured from.
		//
		// Annotation inline boxes keep the font-box (baseline-anchored)
		// model: a zero band. The marks of an annotation's own text clear
		// nothing: the columns in an annotation line are matched against
		// that line's items only (SetTextEmphasisAnnotationMetrics,
		// ruby_utils.cc:942-946 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		subLineEmitter{
			rubyColumnEmitter: c,
			subLinePlacement: subLinePlacement{
				blockBaseline:      annotationBlockTop + math.Round(annotationAscent),
				atomicBaseline:     annotationBlockTop + annotationAscent,
				rubyTextOuterGroup: outerGroup,
			},
			justifyExpansion: expansion,
			relativeOffset:   firstItemRelativeOffset,
		}.emitSubLineTextFragments(anno, columnInlineOffset+lineLeft)
	}
	return firstItemRelativeOffset
}

// openSubLineBox tracks an inline box (<rb>/<rbc>/<span>…) opened inside a
// ruby sub-line so its matching close tag can emit a box fragment spanning the
// content between them.
type openSubLineBox struct {
	// item is the box's open tag.
	item        *InlineItem
	style       *css.Style
	startInline float64
	// outerRelativeOffset is the emitter's relativeOffset outside the box,
	// restored at its close tag.
	outerRelativeOffset LogicalOffset
	// lineIndex is where in the line box the box's content starts.
	lineIndex int
}

// subLineEmitter carries the context for emitting the fragments of one ruby
// base or annotation line: the line's (rubyColumnEmitter), where the
// sub-line is in it (subLinePlacement), and what changes from item to item.
type subLineEmitter struct {
	rubyColumnEmitter
	subLinePlacement
	// justifyExpansion is the per-space-character inline expansion applied
	// for ruby-align: space-between / space-around.
	justifyExpansion float64
	// relativeOffset is the sum of the relative offsets of the inline boxes
	// open at the current item, the ones the sub-line starts in included:
	// createLineBoxEx's relativeOffset for a ruby line.
	relativeOffset LogicalOffset
	// emphasisColumn is the ruby column whose annotations the text-emphasis
	// marks of the sub-line's text clear, or nil
	// (RubyBlockPositionCalculator.matchedColumn).
	emphasisColumn *LogicalRubyColumn
}

// subLineAtomicInlines is the line's context for placing the atomic inlines
// of a ruby column's base and annotation lines: the line box a base's are
// aligned in, the percentage basis of their relative offsets, the inline
// containers of their out-of-flow descendants (BuildPositionedInlineMap),
// and the line's list of propagated out-of-flow candidates. no Blink analog:
// Blink's LogicalLineBuilder holds these as its box states, constraint space
// and line box.
type subLineAtomicInlines struct {
	lineBox               rubyLineBoxMetrics
	relativeAvailableSize LogicalSize
	containers            map[*InlineItem]AtomicInlineContainers
	oofCandidates         *[]OutOfFlowCandidate
}

// relativeOffsetIn is the relative offset of what is in a box of the given
// style at the current item, or of an atomic inline of that style: the
// emitter's plus the style's own.
func (e subLineEmitter) relativeOffsetIn(style *css.Style) LogicalOffset {
	if style == nil {
		return e.relativeOffset
	}
	return e.relativeOffset.Add(ComputeRelativeOffsetForInline(e.wdm, e.atomicInlines.relativeAvailableSize, style))
}

// lineItem is the InlineItem the line box's item for item carries: base
// content has it, so that the line truncator sees it; annotation content does
// not.
func (p subLinePlacement) lineItem(item *InlineItem) *InlineItem {
	if !p.isBaseLine {
		return nil
	}
	return item
}

// emitSubLineTextFragments walks a sub-LineInfo's Results and emits a
// PhysicalFragment for each text run and inline box, and the fragments of
// each ruby column in it. inlineOrigin is where the sub-line's first item
// starts (in line-local coords).
//
// This is a slimmed-down version of the createLineBoxEx text path: no
// vertical-align stack, no first-letter / first-line styling, no decorating-box
// metadata. Inline box fragments carry no BoxData, so no border or padding.
// Atomic inlines are placed by placeAtomicInline.
//
// e.relativeOffset is the relative offset the sub-line starts with, that of
// the inline boxes it is in; each relatively positioned box of the sub-line
// adds its own for its text, its atomic inlines and itself, as on any line
// (blink::InlineLayoutStateStack::ApplyRelativePositioning, third_party/
// blink/renderer/core/layout/inline/inline_box_state.cc:940-985 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; createLineBoxEx's
// relativeOffset). The result is the offset at the sub-line's first text or
// atomic inline, those of the bases of its ruby columns included: Blink's accumulated_offsets[start_index] for a base line,
// which the column's annotation lines start with (:979-983). For a sub-line
// with no such item louis14 returns e.relativeOffset; Blink reads the line
// item that follows the column.
func (e subLineEmitter) emitSubLineTextFragments(subLine *LineInfo, inlineOrigin float64) (firstItemRelativeOffset LogicalOffset) {
	inlinePos := inlineOrigin
	var boxStack []openSubLineBox
	firstItemRelativeOffset, hasFirstItem := e.relativeOffset, false
	for i := range subLine.Results {
		r := subLine.Results[i]
		if t := r.Item.fragmentItemType(); !hasFirstItem && (t == InlineItemText || t == InlineItemAtomicInline) {
			firstItemRelativeOffset, hasFirstItem = e.relativeOffset, true
		}
		switch r.Item.fragmentItemType() {
		case InlineItemText:
			start := len(*e.lineBox)
			inlinePos = e.emitTextItem(r, inlinePos)
			for _, c := range (*e.lineBox)[start:] {
				c.Fragment.itemResult = &subLine.Results[i]
			}
		case InlineItemAtomicInline:
			inlinePos = e.placeAtomicInline(&subLine.Results[i], inlinePos)
		case InlineItemOpenTag:
			// The box starts past its inline-start margin and its content
			// past its border and padding too, which the tag's result is as
			// wide as (LineBreaker.handleOpenTag); the close tag spans to
			// its own margin.
			style := r.EffectiveStyle()
			boxStack = append(boxStack, openSubLineBox{
				item: r.Item, style: style, startInline: inlinePos + r.Margins.InlineStart,
				outerRelativeOffset: e.relativeOffset,
				lineIndex:           len(*e.lineBox),
			})
			e.relativeOffset = e.relativeOffsetIn(style)
			inlinePos += r.InlineSize
		case InlineItemCloseTag:
			// The box moves by its own offset too; what follows it does not.
			if n := len(boxStack); n > 0 {
				outer := boxStack[n-1].outerRelativeOffset
				boxStack = e.emitInlineBox(boxStack, inlinePos+r.InlineSize-r.Margins.InlineEnd)
				e.relativeOffset = outer
			}
			inlinePos += r.InlineSize
		case InlineItemRubyLinePlaceholder, InlineItemCloseRubyColumn:
			// Zero-width markers — no glyph contribution, no advance.
		case InlineItemOpenRubyColumn:
			// A ruby in this ruby line: its base's items are items of this
			// line, placed as this line's are, and its annotations go on
			// their own ruby lines (blink::LogicalLineBuilder::
			// HandleItemResults calling PlaceRubyColumn with the line box
			// it is filling, logical_line_builder.cc:289-291, :598-600 @
			// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, for a base line
			// from PlaceRubyColumn and for an annotation line from
			// PlaceRubyAnnotation's CreateLine, :665-666). A column without
			// a result is a ruby with no ruby-text or a placeholder, whose
			// items are this line's own.
			if r.RubyColumn != nil {
				columnRelativeOffset := e.emitRubyColumnFragments(
					r.RubyColumn,
					inlinePos+r.RubyColumn.lineLeftMargin(subLine.BaseDirection),
					e.subLinePlacement,
					e.relativeOffset,
					e.emphasisColumn,
				)
				if !hasFirstItem {
					firstItemRelativeOffset, hasFirstItem = columnRelativeOffset, true
				}
			}
			inlinePos += r.InlineSize
		default:
			// Floats and out-of-flow boxes in a ruby line are not rendered
			// here, but their inline size is already in the column width,
			// so advance the cursor to keep later fragments correctly
			// placed.
			inlinePos += r.InlineSize
		}
	}
	return firstItemRelativeOffset
}

// placeAtomicInline places the atomic inline r of a ruby base or annotation
// line at inlinePos and returns the inline cursor past it and its margins.
// Ports blink::LogicalLineBuilder::PlaceAtomicInline and PlaceLayoutResult
// (third_party/blink/renderer/core/layout/inline/logical_line_builder.cc:
// 466-528 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which Blink reaches
// for a base line from PlaceRubyColumn's HandleItemResults (:598-600) and
// for an annotation line from PlaceRubyAnnotation's CreateLine (:665-666).
//
// A base line's items are items of the line, so the box is aligned in the
// line box as createLineBoxEx aligns one (rubyBaseAtomicInlineBlockOffset);
// the line box is the one before annotations grew the line, which then moves
// as a whole (blink::InlineLayoutAlgorithm::SetAnnotationOverflow,
// inline_layout_algorithm.cc:434-435). An annotation line is its own line in
// Blink; louis14 keeps only its baseline
// (rubyAnnotationAtomicInlineBlockOffset). The box's metrics reach the line
// through computeLineMetricsEx (base) and the em heights
// RubyBlockPositionCalculator.PlaceLines unites, which read the same block
// offsets.
//
// Not carried here, as for the text of these lines: the vertical-align
// length of enclosing inline boxes, the ::first-line paint group, and bidi
// reordering.
func (e subLineEmitter) placeAtomicInline(r *InlineItemResult, inlinePos float64) float64 {
	// Ruby lines are placed in logical order (they are not bidi-reordered),
	// so the inline-start margin always leads.
	inlinePos += r.Margins.InlineStart
	if r.LayoutResult != nil {
		var blockPos float64
		if e.isBaseLine {
			blockPos = e.atomicBaseline + rubyBaseAtomicInlineBlockOffset(r, e.atomicInlines.lineBox, e.wdm, e.centralBaseline)
		} else {
			blockPos = e.atomicBaseline + rubyAnnotationAtomicInlineBlockOffset(r, e.wdm, e.centralBaseline)
		}
		relativeOffset := e.relativeOffsetIn(r.Item.Style)
		r.LayoutResult.Fragment.PaintGroup = r.Item.EnclosingPaintGroup
		r.LayoutResult.Fragment.itemResult = r
		offset := LogicalOffset{InlineOffset: inlinePos, BlockOffset: blockPos}
		e.lineBox.AddChild(LogicalLineItem{
			Fragment:       r.LayoutResult.Fragment,
			InlineItem:     e.lineItem(r.Item),
			LayoutResult:   r.LayoutResult,
			Offset:         offset,
			RelativeOffset: relativeOffset,
			InlineSize:     r.InlineSize,
		})
		propagateAtomicInlineOOFCandidates(r, e.wdm, offset.Add(relativeOffset),
			e.atomicInlines.containers, e.atomicInlines.oofCandidates)
	}
	return inlinePos + r.InlineSize + r.Margins.InlineEnd
}

// emitTextItem emits the fragment(s) for one InlineItemText result and returns
// the advanced inline cursor.
func (e subLineEmitter) emitTextItem(r InlineItemResult, inlinePos float64) float64 {
	laid := e.textContent[r.TextStart:r.TextEnd]
	if len(laid) == 0 {
		return inlinePos + r.InlineSize
	}
	content := shownText(laid)
	// No hyphen is drawn here: the line of a ruby column is as long as its
	// content (CreateSubLineInfo), and a line that ends the content loses its
	// hyphen (BreakLine calling removeHyphen). Breaking inside a column would
	// need the hyphen as createLineBoxEx emits it.

	// The item's style on this line: its ::first-line style on the first
	// (applyFirstLineStyles).
	style := r.EffectiveStyle()
	fontSize, ascent, textHeight := textFragmentMetrics(style, e.fonts, e.wdm, e.centralBaseline)
	blockPos := e.blockBaseline - ascent

	parentNode := textFragmentNode(r.Item.Node)

	if content == "" {
		e.lineBox.AddChild(unshownTextItem(PhysicalFragment{
			TextNode:   r.Item.Node,
			TextOffset: e.textOffsets.of(r.Item, r.TextStart, r.TextEnd),
		}, r.Item, style, e.wdm, textHeight, LogicalOffset{InlineOffset: inlinePos, BlockOffset: blockPos}, e.relativeOffset))
		return inlinePos + r.InlineSize
	}

	// ruby-align space-between/space-around: split at spaces, expand each.
	if e.justifyExpansion > 0 && strings.Contains(content, " ") {
		return e.emitJustifiedText(r, content, inlinePos, blockPos, fontSize, textHeight, parentNode)
	}

	e.addText(r, content, 0, r.InlineSize, textHeight, parentNode, LogicalOffset{InlineOffset: inlinePos, BlockOffset: blockPos})
	return inlinePos + r.InlineSize
}

// addText adds the fragment of content, a part of what the text item result r
// shows that starts at its offset from, or one for each of its orientation
// segments.
func (e subLineEmitter) addText(r InlineItemResult, content string, from int, size, textHeight float64, parentNode *html.Node, offset LogicalOffset) {
	laid := e.textContent[r.TextStart:r.TextEnd]
	offsets := e.textOffsets.of(r.Item, r.TextStart, r.TextEnd)
	style := r.EffectiveStyle()
	// Those of the whole item, whichever part content is.
	annotationMetrics := textEmphasisAnnotationMetrics(style, e.wdm, e.fonts, e.textContent[r.TextStart:r.TextEnd], e.emphasisColumn)
	tabInterval := tabStopInterval(&r, e.blockStyle, e.fonts, e.wdm)
	shownEnd := len(shownText(laid))
	for _, segment := range segmentFontOrientation(content, size, style, e.wdm, r.Item.BidiLevel, e.fonts) {
		frag := &PhysicalFragment{
			Size: oldSizeToGeom(ToPhysicalSize(LogicalSize{
				InlineSize: segment.size,
				BlockSize:  textHeight,
			}, e.wdm.WM)),
			Type:              FragmentText,
			PaintGroup:        e.paintGroup(r.Item.EnclosingPaintGroup),
			TextContent:       segment.text,
			TextShapeResult:   textShapeResult(segment.text, segment.style, r.Item.BidiLevel, e.fonts),
			TextNode:          r.Item.Node,
			BidiLevel:         r.Item.BidiLevel,
			Node:              parentNode,
			Style:             segment.style,
			WritingDirection:  e.wdm,
			AnnotationMetrics: annotationMetrics,
			TabStopInterval:   tabInterval,
		}
		frag.setTextRange(offsets, laid, from+segment.start, from+segment.start+len(segment.text))
		if from+segment.start+len(segment.text) == shownEnd {
			frag.LeftOutSpacing = r.leftOutSpacing(e.textContent)
		}
		e.lineBox.AddChild(LogicalLineItem{Fragment: frag, InlineItem: e.lineItem(r.Item), Offset: LogicalOffset{InlineOffset: offset.InlineOffset + segment.offset, BlockOffset: offset.BlockOffset}, RelativeOffset: e.relativeOffset, InlineSize: segment.size})
	}
}

// emitJustifiedText emits one text run split at spaces, expanding each space by
// justifyExpansion (ruby-align space-between/space-around). Mirrors the
// justify-expansion path in createLineBoxEx applied to ruby sub-lines.
//
// The run keeps the width the column was sized from: the pieces and spaces
// are placed at the offsets their text has within the unexpanded run and
// together span r.InlineSize, so the run grows by its expansion and nothing
// else. Blink likewise adds the expansion to the item's shape result and
// inline size and shapes nothing again (blink::JustifyResults,
// third_party/blink/renderer/core/layout/inline/justification_utils.cc:
// 115-178 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b; text items :122-132).
func (e subLineEmitter) emitJustifiedText(r InlineItemResult, content string, inlinePos, blockPos, fontSize, textHeight float64, parentNode *html.Node) float64 {
	style := r.EffectiveStyle()
	font := resolveFont(style, e.fonts)
	letterSpacing := style.GetLetterSpacing()
	wordSpacing := style.GetWordSpacing()
	features := text.GetFontFeatures(style)
	orientation := measurementOrientation(style, e.wdm)
	// offsetAt is where byte k of content starts in the unexpanded run: the
	// advance of the text before it, measured as the line breaker measured
	// the run, plus the letter spacing that follows that text.
	offsetAt := func(k int) float64 {
		if k <= 0 {
			return 0
		}
		if k >= len(content) {
			return r.InlineSize
		}
		before := measureTextContent(content[:k], fontSize, font, features, letterSpacing, wordSpacing, orientation)
		return min(before+letterSpacing, r.InlineSize)
	}
	// pos is the unexpanded offset of the next fragment, expanded the
	// expansion of the spaces emitted so far. emit adds content up to byte
	// end as one fragment.
	pos, expanded := 0.0, 0.0
	emit := func(fragmentText string, end int, expansion float64) {
		next := offsetAt(end)
		size := next - pos + expansion
		e.addText(r, fragmentText, end-len(fragmentText), size, textHeight, parentNode, LogicalOffset{InlineOffset: inlinePos + pos + expanded, BlockOffset: blockPos})
		pos, expanded = next, expanded+expansion
	}
	for start := 0; start < len(content); {
		space := strings.IndexByte(content[start:], ' ')
		if space < 0 {
			emit(content[start:], len(content), 0)
			break
		}
		space += start
		if space > start {
			emit(content[start:space], space, 0)
		}
		emit(" ", space+1, e.justifyExpansion)
		start = space + 1
	}
	return inlinePos + r.InlineSize + expanded
}

// emitInlineBox pops the innermost open box and, if inlineBoxPaintsOrContains,
// emits its box fragment before the box's content: what paints its background,
// and the rect ComputeInlineContainerGeometry resolves an OOF descendant
// against (LOU-311/LOU-312). Returns the updated stack. BoxData is omitted, so
// the box has no border or padding.
func (e subLineEmitter) emitInlineBox(boxStack []openSubLineBox, inlinePos float64) []openSubLineBox {
	if len(boxStack) == 0 {
		return boxStack
	}
	ob := boxStack[len(boxStack)-1]
	boxStack = boxStack[:len(boxStack)-1]
	node := ob.item.Node
	if node == nil || ob.style == nil {
		return boxStack
	}
	// Gate like the normal inline path (createLineBoxEx).
	if !inlineBoxPaintsOrContains(ob.style, node) {
		return boxStack
	}
	// A self-painting box is in its own paint group, as on any line
	// (createLineBoxEx's span backgrounds).
	paintGroup := e.paintGroup(ob.item.EnclosingPaintGroup)
	selfPainting := IsInlinePaintGroup(ob.item.Style, node)
	if selfPainting {
		paintGroup = ob.item
	}
	// Vertical model from createLineBoxEx (spanContentBlock): fill the line band
	// when the font is shorter than the line, else a font box on the baseline.
	// A self-painting box is always its font box, as every inline box is in
	// Blink (InlineLayoutStateStack::AddBoxFragmentPlaceholder, core/layout/
	// inline/inline_box_state.cc:503-544 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the band reaches into the
	// annotation lines, which its layer would paint over.
	_, boxAscent, boxTextHeight := textFragmentMetrics(ob.style, e.fonts, e.wdm, e.centralBaseline)
	boxTop, boxBlockSize := e.blockBaseline-boxAscent, boxTextHeight
	if !selfPainting && e.boxBandHeight > 0 && boxTextHeight < e.boxBandHeight {
		boxTop, boxBlockSize = e.boxBandTop, e.boxBandHeight
	}
	// The box goes before its content, which was added first: it paints
	// under the content when both are in the box's own layer.
	e.lineBox.InsertChild(ob.lineIndex, LogicalLineItem{Fragment: &PhysicalFragment{
		Size: oldSizeToGeom(ToPhysicalSize(LogicalSize{
			InlineSize: inlinePos - ob.startInline,
			BlockSize:  boxBlockSize,
		}, e.wdm.WM)),
		Type:             FragmentBox,
		PaintGroup:       paintGroup,
		Node:             node,
		Style:            ob.style,
		WritingDirection: e.wdm,
	}, Offset: LogicalOffset{InlineOffset: ob.startInline, BlockOffset: boxTop}, RelativeOffset: e.relativeOffset, InlineSize: inlinePos - ob.startInline})
	return boxStack
}

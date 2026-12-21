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

// emitRubyColumnFragments paints a single ruby column's base + annotation
// sub-line glyphs into lineBox, positioned at the given inline /
// block offsets within the outer line.
//
//   - baseBlockBaseline is the outer line's main baseline (= the line's
//     maxAscent before the ruby annotation-growth, i.e. the line's
//     font-derived ascent).
//   - rbpc holds the line's ruby lines: an annotation goes on the one of
//     its level (RubyBlockPositionCalculator.lineOf), whose block-start edge
//     annotationBlockStart places (= 0 in line-local coords for the default
//     `ruby-position: over` case where the line grew its ascent to make room
//     above) and whose baseline is the ruby line's metrics from that edge.
//     Every annotation of a level is on that one baseline.
//
// `textContent` is the outer InlineItemsData.TextContent — the
// sub-LineBreaker (CreateSubLineInfo) shares the same backing buffer,
// so item TextStart/TextEnd offsets index directly into it.
//
// A sub-line narrower than the column is aligned in it by ApplyRubyAlign,
// each with its own line style.
//
// A ruby column in a base or annotation line is not emitted yet
// (emitSubLineTextFragments), so this is called for the columns of the line
// itself only. Nor has its annotation a ruby line without
// rubyNestedColumnsEnabled: emitted so (LOU-1201), it would be left out.
// createLineBoxEx has placed the ruby lines before it calls this (see its
// RubyBlockPositionCalculator step for the Blink flow).
func emitRubyColumnFragments(
	column *InlineItemResultRubyColumn,
	columnInlineOffset float64,
	baseBlockBaseline float64,
	rbpc *RubyBlockPositionCalculator,
	lineHeight float64,
	maxAscent float64,
	textContent string,
	wdm WritingDirectionMode,
	fonts text.FontConfig,
	centralBaseline bool,
	lineBox *LogicalLineItems,
	atomicInlines subLineAtomicInlines,
	relativeOffset LogicalOffset,
) {
	// The base line is aligned in the column by its ruby-align
	// (blink::LogicalLineBuilder::PlaceRubyColumn, third_party/blink/
	// renderer/core/layout/inline/logical_line_builder.cc:582-585 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). louis14 never treats it as
	// on a line edge: PlaceRubyColumn sets on_start_edge / on_end_edge only
	// for a justified outer line (:556-580), which is not ported.
	//
	// relativeOffset is that of the inline boxes the column is in. The
	// annotation lines start with the offset at the base's first item
	// (emitSubLineTextFragments).
	annotationRelativeOffset := relativeOffset
	if column.BaseLine != nil {
		lineLeft, _, expansion := ApplyRubyAlign(column.InlineSize, false, false, column.BaseLine, textContent)
		annotationRelativeOffset = emitSubLineTextFragments(
			column.BaseLine, columnInlineOffset+lineLeft, baseBlockBaseline,
			baseBlockBaseline, baseBlockBaseline-maxAscent, lineHeight,
			textContent, expansion, wdm, fonts, centralBaseline, lineBox, true, atomicInlines,
			relativeOffset,
		)
	}

	for i, anno := range column.AnnotationLines {
		if anno == nil {
			continue
		}
		rubyLine := rbpc.lineOf(column, i)
		if rubyLine == nil {
			// The calculator was not given this column, so there is nowhere
			// to put its annotation. createLineBoxEx groups every column of
			// line.Results before it emits them, so this does not happen
			// for a column of the line; for one of a base or annotation
			// line, see the doc comment.
			continue
		}
		annotationBlockTop := annotationBlockStart(maxAscent, rubyLine.start, rubyLine.metrics.LineHeight(), lineHeight, rubyLine.side(), wdm)
		// The ruby line's metrics toward the block-start, which is
		// line-under in flipped lines.
		annotationAscent, _ := wdm.lineToBlock(rubyLine.metrics.Ascent, rubyLine.metrics.Descent)
		// Each annotation line is aligned in the column by its own style
		// (blink::LogicalLineBuilder::PlaceRubyAnnotation,
		// logical_line_builder.cc:643-649, :667-668 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), never on a line edge.
		lineLeft, _, expansion := ApplyRubyAlign(column.InlineSize, false, false, anno, textContent)
		annoInlineOffset := columnInlineOffset + lineLeft
		// The ruby line's baseline is annotationAscent below its block top
		// (the ruby line's metrics, RubyLine::UpdateMetrics,
		// ruby_utils.cc:1385-1404 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; ComputeEmHeight gives
		// text whole pixels on the alphabetic baseline, possibly a half
		// pixel on the central one). Atomic inlines sit on it as it is.
		// Text sits on it rounded, to match the integer ascent paint snaps
		// to (`int_ascent_` via `lroundf`, text_fragment_painter.cc:517-522
		// @ 574216cbb0c2b86a39c1d41ad85b2891a050b44c), which
		// emitSubLineTextFragments subtracts from blockBaseline to get
		// blockPos, so the painted baseline lands where the renderer paints
		// any other text fragment and where emphasis-mark Y is measured from.
		annoBaseline := annotationBlockTop + annotationAscent
		annoTextBaseline := annotationBlockTop + math.Round(annotationAscent)
		// Annotation inline boxes keep the font-box (baseline-anchored) model:
		// pass a zero band so emitSubLineTextFragments takes the font-box branch.
		emitSubLineTextFragments(
			anno, annoInlineOffset, annoTextBaseline,
			annoBaseline, 0, 0,
			textContent, expansion, wdm, fonts, centralBaseline, lineBox, false, atomicInlines,
			annotationRelativeOffset,
		)
	}
}

// openSubLineBox tracks an inline box (<rb>/<rbc>/<span>…) opened inside a
// ruby sub-line so its matching close tag can emit a box fragment spanning the
// content between them.
type openSubLineBox struct {
	node        *html.Node
	style       *css.Style
	startInline float64
	// outerRelativeOffset is the emitter's relativeOffset outside the box,
	// restored at its close tag.
	outerRelativeOffset LogicalOffset
}

// subLineEmitter carries the shared context for rendering one ruby sub-line's
// fragments. Held as a value struct (copying only the fields the per-item
// helpers need) so those helpers stay small without threading a dozen
// parameters — and without a closure capturing the enclosing scope.
type subLineEmitter struct {
	textContent   string
	blockBaseline float64
	// atomicBaseline is the baseline atomic inlines are placed from:
	// blockBaseline before it is rounded for text.
	atomicBaseline   float64
	boxBandTop       float64
	boxBandHeight    float64
	justifyExpansion float64
	wdm              WritingDirectionMode
	fonts            text.FontConfig
	centralBaseline  bool
	lineBox          *LogicalLineItems
	// isBaseLine marks a ruby base sub-line, whose text is part of the
	// line's in-flow content: Blink adds the base's items to the line box
	// and the annotations' to their own lines (LogicalLineBuilder::
	// PlaceRubyColumn, inline/logical_line_builder.cc:598-616 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	isBaseLine bool
	// atomicInlines is what placeAtomicInline needs from the line.
	atomicInlines subLineAtomicInlines
	// relativeOffset is the sum of the relative offsets of the inline boxes
	// open at the current item, the ones the sub-line starts in included:
	// createLineBoxEx's relativeOffset for a ruby line.
	relativeOffset LogicalOffset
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

// add adds a fragment to the line box. Base text carries its item so the
// line truncator sees it; annotation text does not (inline boxes pass nil).
func (e subLineEmitter) add(frag *PhysicalFragment, offset LogicalOffset, item *InlineItem, inlineSize float64) {
	if !e.isBaseLine {
		item = nil
	}
	e.lineBox.AddChild(LogicalLineItem{Fragment: frag, InlineItem: item, Offset: offset, RelativeOffset: e.relativeOffset, InlineSize: inlineSize})
}

// emitSubLineTextFragments walks a sub-LineInfo's Results and emits a
// PhysicalFragment for each text run and inline box. inlineOrigin is where the
// sub-line's first item starts (in line-local coords); blockBaseline is the
// block-axis position of the alphabetic baseline for text and atomicBaseline
// the one for atomic inlines (see subLineEmitter). textContent is the shared
// outer InlineItemsData.TextContent.
//
// justifyExpansion is the per-space-character inline expansion applied for
// ruby-align: space-between / space-around. boxBandTop/boxBandHeight describe
// the line band an inline box fills (zero band → font-box model).
//
// This is a slimmed-down version of the createLineBoxEx text path: no
// vertical-align stack, no first-letter / first-line styling, no decorating-box
// metadata. Inline box fragments carry geometry only — backgrounds/borders are
// not painted here yet (the remaining half of the former Phase 5 TODO).
// Atomic inlines are placed by placeAtomicInline.
//
// relativeOffset is the relative offset the sub-line starts with, that of
// the inline boxes it is in; each relatively positioned box of the sub-line
// adds its own for its text, its atomic inlines and itself, as on any line
// (blink::InlineLayoutStateStack::ApplyRelativePositioning, third_party/
// blink/renderer/core/layout/inline/inline_box_state.cc:940-985 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; createLineBoxEx's
// relativeOffset). The result is the offset at the sub-line's first text or
// atomic inline: Blink's accumulated_offsets[start_index] for a base line,
// which the column's annotation lines start with (:979-983). For a sub-line
// with no such item louis14 returns relativeOffset; Blink reads the line
// item that follows the column.
func emitSubLineTextFragments(
	subLine *LineInfo,
	inlineOrigin float64,
	blockBaseline float64,
	atomicBaseline float64,
	boxBandTop float64,
	boxBandHeight float64,
	textContent string,
	justifyExpansion float64,
	wdm WritingDirectionMode,
	fonts text.FontConfig,
	centralBaseline bool,
	lineBox *LogicalLineItems,
	isBaseLine bool,
	atomicInlines subLineAtomicInlines,
	relativeOffset LogicalOffset,
) (firstItemRelativeOffset LogicalOffset) {
	e := subLineEmitter{
		textContent:      textContent,
		blockBaseline:    blockBaseline,
		atomicBaseline:   atomicBaseline,
		boxBandTop:       boxBandTop,
		boxBandHeight:    boxBandHeight,
		justifyExpansion: justifyExpansion,
		wdm:              wdm,
		fonts:            fonts,
		centralBaseline:  centralBaseline,
		lineBox:          lineBox,
		isBaseLine:       isBaseLine,
		atomicInlines:    atomicInlines,
		relativeOffset:   relativeOffset,
	}
	inlinePos := inlineOrigin
	var boxStack []openSubLineBox
	firstItemRelativeOffset, hasFirstItem := relativeOffset, false
	for i := range subLine.Results {
		r := subLine.Results[i]
		if t := r.Item.Type; !hasFirstItem && (t == InlineItemText || t == InlineItemAtomicInline) {
			firstItemRelativeOffset, hasFirstItem = e.relativeOffset, true
		}
		switch r.Item.Type {
		case InlineItemText:
			inlinePos = e.emitTextItem(r, inlinePos)
		case InlineItemAtomicInline:
			inlinePos = e.placeAtomicInline(&subLine.Results[i], inlinePos)
		case InlineItemOpenTag:
			// The box starts past its inline-start margin and its content
			// past its border and padding too, which the tag's result is as
			// wide as (LineBreaker.handleOpenTag); the close tag spans to
			// its own margin.
			style := r.EffectiveStyle()
			boxStack = append(boxStack, openSubLineBox{
				node: r.Item.Node, style: style, startInline: inlinePos + r.Margins.InlineStart,
				outerRelativeOffset: e.relativeOffset,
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
		default:
			// Nested ruby columns / floats / OOFs inside ruby
			// columns aren't rendered here yet (plan-css-ruby Phase 11/13,
			// Blink ruby_utils.{h,cc} @ 4883d11fef), but their inline size is
			// already in the column width, so advance the cursor to keep later
			// fragments correctly placed. Inner glyphs are silently dropped
			// until those phases (was LOU-156 item 2).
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
		offset := LogicalOffset{InlineOffset: inlinePos, BlockOffset: blockPos}
		item := r.Item
		if !e.isBaseLine {
			item = nil // see add
		}
		e.lineBox.AddChild(LogicalLineItem{
			Fragment:       r.LayoutResult.Fragment,
			InlineItem:     item,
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
	content := e.textContent[r.TextStart:r.TextEnd]
	if len(content) == 0 {
		return inlinePos + r.InlineSize
	}
	// CSS Text 3 §5.2: strip soft hyphens (U+00AD) — invisible off-break.
	content = strings.ReplaceAll(content, "­", "")
	if r.HasHyphen {
		content += "-"
	}

	// The item's style on this line: its ::first-line style on the first
	// (applyFirstLineStyles).
	style := r.EffectiveStyle()
	fontSize, ascent, textHeight := textFragmentMetrics(style, e.fonts, e.wdm, e.centralBaseline)
	blockPos := e.blockBaseline - ascent

	parentNode := r.Item.Node
	if parentNode != nil && parentNode.Parent != nil {
		parentNode = parentNode.Parent
	}

	// ruby-align space-between/space-around: split at spaces, expand each.
	if e.justifyExpansion > 0 && strings.Contains(content, " ") {
		return e.emitJustifiedText(r, content, inlinePos, blockPos, fontSize, textHeight, parentNode)
	}

	e.add(&PhysicalFragment{
		Size: oldSizeToGeom(ToPhysicalSize(LogicalSize{
			InlineSize: r.InlineSize,
			BlockSize:  textHeight,
		}, e.wdm.WM)),
		Type:             FragmentText,
		TextContent:      content,
		TextShapeResult:  textShapeResult(content, style, r.Item.BidiLevel, e.fonts),
		BidiLevel:        r.Item.BidiLevel,
		Node:             parentNode,
		Style:            style,
		WritingDirection: e.wdm,
	}, LogicalOffset{InlineOffset: inlinePos, BlockOffset: blockPos}, r.Item, r.InlineSize)
	return inlinePos + r.InlineSize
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
	vertical := isVerticalMeasurement(style, e.wdm)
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
		before := measureTextContent(content[:k], fontSize, font, features, letterSpacing, wordSpacing, vertical)
		return min(before+letterSpacing, r.InlineSize)
	}
	// pos is the unexpanded offset of the next fragment, expanded the
	// expansion of the spaces emitted so far. emit adds content up to byte
	// end as one fragment.
	pos, expanded := 0.0, 0.0
	emit := func(fragmentText string, end int, expansion float64) {
		next := offsetAt(end)
		size := next - pos + expansion
		e.add(&PhysicalFragment{
			Size: oldSizeToGeom(ToPhysicalSize(LogicalSize{
				InlineSize: size,
				BlockSize:  textHeight,
			}, e.wdm.WM)),
			Type:             FragmentText,
			TextContent:      fragmentText,
			TextShapeResult:  textShapeResult(fragmentText, style, r.Item.BidiLevel, e.fonts),
			BidiLevel:        r.Item.BidiLevel,
			Node:             parentNode,
			Style:            style,
			WritingDirection: e.wdm,
		}, LogicalOffset{InlineOffset: inlinePos + pos + expanded, BlockOffset: blockPos}, r.Item, size)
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

// emitInlineBox pops the innermost open box and, if it paints or establishes a
// containing block, emits its box fragment — the rect
// ComputeInlineContainerGeometry resolves an OOF descendant against
// (LOU-311/LOU-312). Returns the updated stack. BoxData is omitted: these
// sub-line boxes carry geometry only, no painted background/border yet.
func (e subLineEmitter) emitInlineBox(boxStack []openSubLineBox, inlinePos float64) []openSubLineBox {
	if len(boxStack) == 0 {
		return boxStack
	}
	ob := boxStack[len(boxStack)-1]
	boxStack = boxStack[:len(boxStack)-1]
	if ob.node == nil || ob.style == nil {
		return boxStack
	}
	// Gate like the normal inline path (createLineBoxEx): only inlines that
	// paint or establish a containing block need a fragment.
	if !hasVisibleInlinePaint(ob.style) && !inlineEstablishesContainingBlock(ob.style) {
		return boxStack
	}
	// Vertical model from createLineBoxEx (spanContentBlock): fill the line band
	// when the font is shorter than the line, else a font box on the baseline.
	_, boxAscent, boxTextHeight := textFragmentMetrics(ob.style, e.fonts, e.wdm, e.centralBaseline)
	boxTop, boxBlockSize := e.blockBaseline-boxAscent, boxTextHeight
	if e.boxBandHeight > 0 && boxTextHeight < e.boxBandHeight {
		boxTop, boxBlockSize = e.boxBandTop, e.boxBandHeight
	}
	e.add(&PhysicalFragment{
		Size: oldSizeToGeom(ToPhysicalSize(LogicalSize{
			InlineSize: inlinePos - ob.startInline,
			BlockSize:  boxBlockSize,
		}, e.wdm.WM)),
		Type:             FragmentBox,
		Node:             ob.node,
		Style:            ob.style,
		WritingDirection: e.wdm,
	}, LogicalOffset{InlineOffset: ob.startInline, BlockOffset: boxTop}, nil, inlinePos-ob.startInline)
	return boxStack
}

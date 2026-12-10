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
//   - annotationBlockTop is the block-axis position of the top of the
//     over-side annotation strip (= 0 in line-local coords for the
//     default `ruby-position: over` case where the line grew its
//     ascent to make room above).
//   - annotationAscent is how far the line's ruby line reaches from its
//     baseline to annotationBlockTop
//     (RubyBlockPositionCalculator.rubyLineBlockStart): every column's
//     annotation is on that one baseline.
//
// `textContent` is the outer InlineItemsData.TextContent — the
// sub-LineBreaker (CreateSubLineInfo) shares the same backing buffer,
// so item TextStart/TextEnd offsets index directly into it.
//
// `rubyAlign` is the computed ruby-align value from the enclosing <ruby>
// element, used to distribute the shorter sub-line within the column slot.
// Mirrors Blink's ApplyRubyAlign at
// core/layout/inline/ruby_utils.cc @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
//
// Phase 2 supports the single-level case (`ruby-position: over` only).
// Mirrors Blink's inline_layout_algorithm.cc:396-418 column placement
// flow at @ 4883d11fef — combined with UpdateRubyColumnInlinePositions
// (called by createLineBoxEx) and RubyBlockPositionCalculator
// (already integrated into the line-metrics adjustment).
func emitRubyColumnFragments(
	column *InlineItemResultRubyColumn,
	columnInlineOffset float64,
	baseBlockBaseline float64,
	annotationBlockTop float64,
	annotationAscent float64,
	lineHeight float64,
	maxAscent float64,
	textContent string,
	rubyAlign css.RubyAlign,
	wdm WritingDirectionMode,
	fonts text.FontConfig,
	centralBaseline bool,
	lineBox *LogicalLineItems,
	atomicInlines subLineAtomicInlines,
) {
	// Base sub-line: apply ruby-align distribution when the base is the
	// narrower side of the column (annotation is wider).
	//
	// CSS Ruby 1 §7: ruby-align distributes the shorter of the two sub-lines
	// within the column's InlineSize. Mirrors Blink's ApplyRubyAlign path
	// in ruby_utils.cc @ 4883d11fef.
	if column.BaseLine != nil {
		baseOffset, baseExpansion := rubyAlignSubLineOffset(
			column.BaseLine.Width, column.InlineSize,
			countSubLineSpaces(column.BaseLine, textContent),
			rubyAlign,
		)
		emitSubLineTextFragments(
			column.BaseLine, columnInlineOffset+baseOffset, baseBlockBaseline,
			baseBlockBaseline, baseBlockBaseline-maxAscent, lineHeight,
			textContent, baseExpansion, wdm, fonts, centralBaseline, lineBox, true, atomicInlines,
		)
	}

	// Annotation sub-lines: apply ruby-align distribution when the annotation
	// is the narrower side (base is wider), otherwise fall back to center (the
	// historical Phase 2 default).
	//
	// Per CSS Ruby 1 §7, the annotation gets the same alignment treatment as
	// the base — both the shorter side and the longer side participate.
	// Phase 2 default: when annotation is narrower, apply ruby-align;
	// when annotation is wider or equal, it already fills the column so no
	// offset is added. This mirrors Blink's behavior for the common case.
	for _, anno := range column.AnnotationLines {
		if anno == nil {
			continue
		}
		// Annotation distribution: apply ruby-align when annotation is narrower;
		// use a fixed center fallback when annotation == column (i.e. it IS the
		// wider side), as Blink does for the non-text annotation case.
		var annoInlineOffset float64
		if anno.Width < column.InlineSize {
			offset, _ := rubyAlignSubLineOffset(
				anno.Width, column.InlineSize, 0, rubyAlign,
			)
			annoInlineOffset = columnInlineOffset + offset
		} else {
			annoInlineOffset = columnInlineOffset
		}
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
			textContent, 0, wdm, fonts, centralBaseline, lineBox, false, atomicInlines,
		)
	}
}

// rubyAlignSubLineOffset computes the inline start offset and per-space
// justification expansion for a sub-line of width `lineWidth` within a
// column slot of size `slotWidth`, according to the given ruby-align value.
//
// Returns (startOffset, spaceExpansion) where:
//   - startOffset is added to columnInlineOffset before the first fragment.
//   - spaceExpansion is the per-space-character expansion for space-between/
//     space-around (0 if no expansion is needed).
//
// CSS Ruby 1 §7 — https://drafts.csswg.org/css-ruby-1/#ruby-align-property.
// Mirrors Blink's ruby-align justification in ApplyRubyAlign at
// core/layout/inline/ruby_utils.cc @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
func rubyAlignSubLineOffset(lineWidth, slotWidth float64, spaceCount int, align css.RubyAlign) (startOffset, spaceExpansion float64) {
	slack := slotWidth - lineWidth
	if slack <= 0 {
		return 0, 0
	}
	switch align {
	case css.RubyAlignStart:
		return 0, 0
	case css.RubyAlignCenter:
		return slack / 2, 0
	case css.RubyAlignSpaceBetween:
		if spaceCount > 0 {
			// Distribute all slack across space characters (text-align-last:
			// justify semantics); no edge padding.
			return 0, slack / float64(spaceCount)
		}
		// No spaces — fall back to centering (same as Blink for space-between
		// when there are no expansion points).
		return slack / 2, 0
	default: // space-around
		if spaceCount > 0 {
			// Space-around: half-space at each edge + full-space between.
			// n gaps (spaces) + 2 half-edges = n+1 units total.
			// Each space gets 1 unit, each edge gets 0.5 unit.
			unit := slack / float64(spaceCount+1)
			return unit / 2, unit
		}
		// No spaces — center the content.
		return slack / 2, 0
	}
}

// countSubLineSpaces counts ASCII space characters in text items of a
// sub-LineInfo. Used to compute ruby-align space-between/space-around
// expansion points. Mirrors the opportunity-counting in
// countJustifyOpportunities (inline_layout.go) but for sub-lines.
func countSubLineSpaces(line *LineInfo, textContent string) int {
	if line == nil {
		return 0
	}
	n := 0
	for _, r := range line.Results {
		if r.Item == nil || r.Item.Type != InlineItemText {
			continue
		}
		if r.TextEnd <= r.TextStart || r.TextEnd > len(textContent) {
			continue
		}
		n += strings.Count(textContent[r.TextStart:r.TextEnd], " ")
	}
	return n
}

// openSubLineBox tracks an inline box (<rb>/<rbc>/<span>…) opened inside a
// ruby sub-line so its matching close tag can emit a box fragment spanning the
// content between them.
type openSubLineBox struct {
	node        *html.Node
	style       *css.Style
	startInline float64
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

// add adds a fragment to the line box. Base text carries its item so the
// line truncator sees it; annotation text does not (inline boxes pass nil).
func (e subLineEmitter) add(frag *PhysicalFragment, offset LogicalOffset, item *InlineItem, inlineSize float64) {
	if !e.isBaseLine {
		item = nil
	}
	e.lineBox.AddChild(LogicalLineItem{Fragment: frag, InlineItem: item, Offset: offset, InlineSize: inlineSize})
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
) {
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
	}
	inlinePos := inlineOrigin
	var boxStack []openSubLineBox
	for i := range subLine.Results {
		r := subLine.Results[i]
		switch r.Item.Type {
		case InlineItemText:
			inlinePos = e.emitTextItem(r, inlinePos)
		case InlineItemAtomicInline:
			inlinePos = e.placeAtomicInline(&subLine.Results[i], inlinePos)
		case InlineItemOpenTag:
			// Record the inline start; the close tag spans to the cursor.
			boxStack = append(boxStack, openSubLineBox{
				node: r.Item.Node, style: r.Item.Style, startInline: inlinePos,
			})
		case InlineItemCloseTag:
			boxStack = e.emitInlineBox(boxStack, inlinePos)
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
// length and relative offsets of enclosing inline boxes, the ::first-line
// paint group, and bidi reordering.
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
		var relativeOffset LogicalOffset
		if r.Item.Style != nil {
			relativeOffset = ComputeRelativeOffsetForInline(e.wdm, e.atomicInlines.relativeAvailableSize, r.Item.Style)
		}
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
	// CSS Writing Modes 3 §9.1.1: text-combine-upright: all in a vertical mode
	// occupies inline space (already in the column width) but emits no fragment
	// here — full tcy rendering is a later phase.
	if e.wdm.IsVertical() && r.Item.Style != nil && r.Item.Style.GetTextCombineUpright() {
		return inlinePos + r.InlineSize
	}
	content := e.textContent[r.TextStart:r.TextEnd]
	if len(content) == 0 {
		return inlinePos + r.InlineSize
	}
	// CSS Text 3 §5.2: strip soft hyphens (U+00AD) — invisible off-break.
	content = strings.ReplaceAll(content, "­", "")
	if r.HasHyphen {
		content += "-"
	}

	fontSize, ascent, textHeight := textFragmentMetrics(r.Item.Style, e.fonts, e.wdm, e.centralBaseline)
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
		BidiLevel:        r.Item.BidiLevel,
		Node:             parentNode,
		Style:            r.Item.Style,
		WritingDirection: e.wdm,
	}, LogicalOffset{InlineOffset: inlinePos, BlockOffset: blockPos}, r.Item, r.InlineSize)
	// TODO Phase 5: position:relative offset propagation for sub-line text
	// fragments (rare in ruby content).
	return inlinePos + r.InlineSize
}

// emitJustifiedText emits one text run split at spaces, expanding each space by
// justifyExpansion (ruby-align space-between/space-around). Mirrors the
// justify-expansion path in createLineBoxEx applied to ruby sub-lines.
func (e subLineEmitter) emitJustifiedText(r InlineItemResult, content string, inlinePos, blockPos, fontSize, textHeight float64, parentNode *html.Node) float64 {
	fontPath := resolveFontPath(r.Item.Style, e.fonts)
	letterSpacing := r.Item.Style.GetLetterSpacing()
	wordSpacing := r.Item.Style.GetWordSpacing()
	features := text.GetFontFeatures(r.Item.Style)
	spaceWidth := measureTextContent(" ", fontSize, fontPath, features, letterSpacing, 0, false)
	for i, piece := range strings.Split(content, " ") {
		if i > 0 {
			expandedSpace := spaceWidth + e.justifyExpansion + wordSpacing
			e.add(&PhysicalFragment{
				Size: oldSizeToGeom(ToPhysicalSize(LogicalSize{
					InlineSize: expandedSpace,
					BlockSize:  textHeight,
				}, e.wdm.WM)),
				Type:             FragmentText,
				TextContent:      " ",
				BidiLevel:        r.Item.BidiLevel,
				Node:             parentNode,
				Style:            r.Item.Style,
				WritingDirection: e.wdm,
			}, LogicalOffset{InlineOffset: inlinePos, BlockOffset: blockPos}, r.Item, expandedSpace)
			inlinePos += expandedSpace
		}
		if len(piece) == 0 {
			continue
		}
		pieceWidth := measureTextContent(piece, fontSize, fontPath, features, letterSpacing, 0, false)
		e.add(&PhysicalFragment{
			Size: oldSizeToGeom(ToPhysicalSize(LogicalSize{
				InlineSize: pieceWidth,
				BlockSize:  textHeight,
			}, e.wdm.WM)),
			Type:             FragmentText,
			TextContent:      piece,
			BidiLevel:        r.Item.BidiLevel,
			Node:             parentNode,
			Style:            r.Item.Style,
			WritingDirection: e.wdm,
		}, LogicalOffset{InlineOffset: inlinePos, BlockOffset: blockPos}, r.Item, pieceWidth)
		inlinePos += pieceWidth
	}
	return inlinePos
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

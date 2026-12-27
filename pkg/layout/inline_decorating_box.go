package layout

import (
	"math"
	"slices"

	"louis14/pkg/css"
	"louis14/pkg/html"
	"louis14/pkg/text"
)

// onLineDecorator tracks one inline element on a line that declares a
// text-decoration. originX/endX accumulate the row-span across all text
// fragments the inline contains; firstIdx/lastIdx point into the per-line
// text-fragment list and let the painter trim insets at the inline's
// logical edges only.
//
// Mirrors a single entry of Blink's InlinePaintContext::DecoratingBoxList
// (`core/paint/inline_paint_context.h:20-26` @ SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f).
type onLineDecorator struct {
	node      *html.Node
	style     *css.Style // the inline's style on this line
	originX   float64
	endX      float64
	firstSeen bool
	firstIdx  int
	lastIdx   int
	// continuedFromPriorLine is true when this decorator entered the line
	// via enteringSpanStack (the inline started on a prior line). The
	// painter must NOT treat any fragment on this line as the source-order
	// first fragment of the decorating box.
	continuedFromPriorLine bool
	// closedOnLine is true after a matching CloseTag pops this decorator.
	// False means the decorator's inline continues to a subsequent line —
	// in which case no fragment on this line can be IsLastFragment.
	closedOnLine bool
	// isClone caches `style.GetBoxDecorationBreak() == BoxDecorationBreakClone`
	// resolved once at push time. Under `clone`, every fragment is its own
	// logical edge for inset trimming — the louis14 analogue of Blink's
	// BoxDecorationData::SidesToInclude returning "all sides" on every
	// fragment when box-decoration-break: clone is resolved.
	isClone bool
	// baselineShift is how far vertical-align moves the inline box on this
	// line, toward the block-end, from the line's baseline
	// (lineBaselineShifts): where the decorating box sits. On a line that
	// text-fit scales it is to where the box's baseline is painted
	// (textFitBaseline).
	baselineShift float64
	// ownBoxFragment: as textFitBaseline's.
	ownBoxFragment bool
}

// newOnLineDecorator returns the decorating box of the inline box that item
// opens, whose style on the line is style and whose baseline is at baseline;
// nil when it declares no text-decoration.
func newOnLineDecorator(item *InlineItem, style *css.Style, baseline textFitBaseline) *onLineDecorator {
	if item.Style == nil || item.Node == nil || item.Style.GetTextDecorationLine().IsNone() {
		return nil
	}
	return &onLineDecorator{
		node:           item.Node,
		style:          style,
		isClone:        item.Style.GetBoxDecorationBreak() == css.BoxDecorationBreakClone,
		originX:        math.Inf(1),
		endX:           math.Inf(-1),
		baselineShift:  baseline.shift,
		ownBoxFragment: baseline.ownBoxFragment,
	}
}

// lineText is a text fragment of a line that is stamped with its decorating
// boxes.
type lineText struct {
	item          *InlineItem
	style         *css.Style // the fragment's style on this line
	baselineShift float64    // as onLineDecorator's, for the fragment
}

// rubyTexts returns the decorated text fragments of a ruby column of the line,
// and the decorating boxes in it. baseline is where the inline boxes around the
// column put its base. All of a base or annotation is on one baseline, as
// emitSubLineTextFragments places it: vertical-align in it moves nothing.
//
// The base's items are items of the line, so the boxes around the column
// decorate them too (LogicalLineBuilder::PlaceRubyColumn, core/layout/inline/
// logical_line_builder.cc:598-616 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// An annotation is a line of its own (PlaceRubyAnnotation, :642-684 @
// feb46ee808abee961e9321277b70b55697d3f8ad) that only boxes in it decorate.
func (column *InlineItemResultRubyColumn) rubyTexts(baseline textFitBaseline) (texts []lineText, decorators []*onLineDecorator) {
	if column == nil {
		return nil, nil
	}
	add := func(line *LineInfo, baseline textFitBaseline) {
		if line == nil {
			return
		}
		for i := range line.Results {
			r := &line.Results[i]
			switch r.Item.fragmentItemType() {
			case InlineItemOpenTag:
				if d := newOnLineDecorator(r.Item, r.EffectiveStyle(), baseline); d != nil {
					decorators = append(decorators, d)
				}
			case InlineItemText:
				if len(appliedDecorationsOf(r.Item)) > 0 {
					texts = append(texts, lineText{r.Item, r.EffectiveStyle(), baseline.shift})
				}
			case InlineItemOpenRubyColumn:
				t, d := r.RubyColumn.rubyTexts(baseline)
				texts, decorators = append(texts, t...), append(decorators, d...)
			}
		}
	}
	add(column.BaseLine, baseline)
	for _, annotation := range column.AnnotationLines {
		add(annotation, textFitBaseline{})
	}
	return texts, decorators
}

// hasDecoratedText reports whether a text fragment of the line, one in a ruby
// column included, applies a decoration.
func (line *LineInfo) hasDecoratedText() bool {
	if line == nil {
		return false
	}
	for i := range line.Results {
		r := &line.Results[i]
		if r.Item.hasTextFragment() && len(appliedDecorationsOf(r.Item)) > 0 {
			return true
		}
		if column := r.RubyColumn; column != nil &&
			(column.BaseLine.hasDecoratedText() || slices.ContainsFunc(column.AnnotationLines, (*LineInfo).hasDecoratedText)) {
			return true
		}
	}
	return false
}

// computeDecoratingBoxMetadataPerLine pre-computes per-text-fragment
// AppliedTextDecoration vectors with fragment-continuity metadata
// (LOU-149 Phase 4). The result maps each text InlineItem on the line to a
// per-fragment vector that overrides the cascade-time vector at paint time.
//
// Mirrors Blink's InlinePaintContext::PushDecoratingBoxAncestors flow at
// `core/paint/inline_paint_context.h:26` (SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f).
// Per the risk note in LOU-149 findings.md, the stack is built in walk order
// over `line.Results` — the same iteration the existing span-stack uses — so
// bidi reordering is honored as long as OpenTag/CloseTag remain matched, the
// same invariant the span stack already relies on.
//
// alignOffset is the inline-axis text-align offset already applied to
// trackPos; it is the X of the leading edge of the line's content area.
// enteringSpanStack carries inlines opened on prior lines and still open
// here — exactly the set the createLineBoxEx span pre-pass also seeds with.
//
// baselineShifts is where vertical-align puts the line's items
// (computeLineMetricsEx): each fragment is stamped with the offset from its
// own baseline to each decorating box's (OffsetFromDecoratingBox), the
// line's baseline for a block's decorations, whose decorating box is an
// anonymous inline box around the line's content (InlinePaintContext::
// SetLineBox, core/paint/inline_paint_context.cc:318-350 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// Each entry's SourceStyle becomes its decorating box's style on this line:
// the inline box's, and for a block's decorations lineStyle, whichever
// ancestor declares them (SetLineBox gives them all the line's style,
// inline_paint_context.cc:317-354 @ the same SHA, :313-348 @
// feb46ee808abee961e9321277b70b55697d3f8ad). Both are the ::first-line ones on
// a first line. A vertical writing mode has no decorating box, so there it is
// the text's own. UnderlinePosition follows SourceStyle, as in Blink
// (TextDecorationInfo::ResolveDecorationAt, core/paint/
// text_decoration_info.cc:221-236 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// The painters use the item's own vector for a fragment that is not in the
// result. There SourceStyle is the declaring element's style, which is the
// decorating box's: any other needs a stamp. The text of a ruby column gets the
// style and the offset, but no extent: a decorating box is not joined across a
// ruby and the text beside it yet (LOU-1152).
//
// Returns nil when no text fragment on the line carries a non-empty
// AppliedTextDecorations vector (the common case — no allocation).
func computeDecoratingBoxMetadataPerLine(
	line *LineInfo,
	alignOffset float64,
	enteringSpanStack []*InlineItem,
	isFirstLine bool,
	baselineShifts lineBaselineShifts,
	lineStyle *css.Style,
) map[*InlineItem][]css.AppliedTextDecoration {
	if !line.hasDecoratedText() {
		return nil
	}

	type lineFrag struct {
		lineText
		x    float64
		xEnd float64
		// left, right: the sized fragments physically beside this one that
		// touch it (end where it starts, start where it ends), -1 where none
		// does. Only at such a joint does the painter snap to a whole pixel.
		left, right int
	}

	// allDecorators owns every decorator created on this line (continuing
	// from prior + newly opened). The flat slice replaces a map: typical
	// decorator count per line is 0-3, where a linear scan beats a map
	// lookup. stack is the currently-open subset (LIFO).
	var allDecorators []*onLineDecorator
	var stack []*onLineDecorator
	var lineFrags []lineFrag
	var columnTexts []lineText // the decorated text of the line's ruby columns

	for i, item := range enteringSpanStack {
		if item == nil {
			continue
		}
		if d := newOnLineDecorator(item, item.Style, baselineShifts.paintedEnteringBox(i)); d != nil {
			d.continuedFromPriorLine = true
			allDecorators = append(allDecorators, d)
			stack = append(stack, d)
		}
	}

	lineContentMinX := math.Inf(1)
	lineContentMaxX := math.Inf(-1)
	firstLineTextIdx := -1
	lastLineTextIdx := -1

	trackX := alignOffset
	for i, r := range line.Results {
		switch r.Item.fragmentItemType() {
		case InlineItemOpenTag:
			if d := newOnLineDecorator(r.Item, r.EffectiveStyle(), baselineShifts.paintedResult(i)); d != nil {
				allDecorators = append(allDecorators, d)
				stack = append(stack, d)
			}
			trackX += r.InlineSize
		case InlineItemCloseTag:
			// Same invariant as the span-stack pre-pass at inline_layout.go:1399:
			// a CloseTag always pairs with top-of-stack. Pop only when the top
			// matches this node (so unmatched closes are silently ignored, as
			// in the span pass).
			if r.Item.Node != nil && len(stack) > 0 &&
				stack[len(stack)-1].node == r.Item.Node {
				stack[len(stack)-1].closedOnLine = true
				stack = stack[:len(stack)-1]
			}
			trackX += r.InlineSize
		case InlineItemText:
			xStart := trackX
			xEnd := trackX + r.textFitScale.apply(r.InlineSize)
			lineFrags = append(lineFrags, lineFrag{
				lineText: lineText{r.Item, r.EffectiveStyle(), baselineShifts.paintedResult(i).shift},
				x:        xStart,
				xEnd:     xEnd,
				left:     -1,
				right:    -1,
			})
			trackX = xEnd
		case InlineItemOpenRubyColumn:
			texts, decorators := r.RubyColumn.rubyTexts(baselineShifts.paintedResult(i))
			columnTexts, allDecorators = append(columnTexts, texts...), append(allDecorators, decorators...)
			trackX += r.InlineSize
		case InlineItemAtomicInline:
			// Atomic inlines (inline-block, replaced, etc.) are decoration
			// boundaries per spec: a decoration declared on an ancestor of
			// an atomic does NOT propagate into the atomic's own inline-
			// formatting-context. The cascade-side enforcement of that
			// reset is Phase-pending in louis14 (style.go:10499 "Phase 4
			// will wire boundary resets"). Here we merely don't descend;
			// the atomic's inline width still counts toward an outer
			// decorator's row-span — Blink treats the atomic as an opaque
			// inline-content unit for extent purposes.
			trackX += r.Margins.InlineStart + r.InlineSize + r.Margins.InlineEnd
		default:
			trackX += r.InlineSize
		}
	}

	// Pass 1: accumulate every on-line decorator's extent and first/last
	// fragment over the whole line before any fragment is stamped — a
	// fragment's flags and decorating-box width depend on fragments after it,
	// as Blink resolves a fragment's insets from the whole decorated run
	// around it (TextDecorationInfo::ComputeDecoratedRunMetrics,
	// core/paint/text_decoration_info.cc:298-332 @
	// 63d5917cdfd02239b178d242f23a04cdb751de11).
	//
	// A fragment's decorators come from its node's ancestor chain, not the
	// line.Results walk above: ReorderLineVisual can move RTL text before its
	// OpenTag or after its CloseTag, and the parent chain is order-independent.
	contribCache := map[*html.Node][]*onLineDecorator{}
	prevSized := -1
	for fragIdx, lf := range lineFrags {
		// A zero-width fragment (a collapsed space) continues a decorated
		// run but is never its edge: Blink finds a run's edges only among
		// fragments with inline size (HasSameDecorationAtIndexOnLine,
		// core/paint/text_decoration_info.cc:87-97 @
		// 63d5917cdfd02239b178d242f23a04cdb751de11).
		if lf.xEnd <= lf.x {
			continue
		}
		if prevSized >= 0 && lineFrags[prevSized].xEnd == lf.x {
			lineFrags[fragIdx].left = prevSized
			lineFrags[prevSized].right = fragIdx
		}
		prevSized = fragIdx
		lineContentMinX = math.Min(lineContentMinX, lf.x)
		lineContentMaxX = math.Max(lineContentMaxX, lf.xEnd)
		if firstLineTextIdx < 0 {
			firstLineTextIdx = fragIdx
		}
		lastLineTextIdx = fragIdx
		if len(appliedDecorationsOf(lf.item)) == 0 {
			continue
		}
		for _, d := range decoratorsOf(lf.item.Node, allDecorators, contribCache) {
			if lf.x < d.originX {
				d.originX = lf.x
			}
			if lf.xEnd > d.endX {
				d.endX = lf.xEnd
			}
			if !d.firstSeen {
				d.firstIdx = fragIdx
				d.firstSeen = true
			}
			d.lastIdx = fragIdx
		}
	}

	// joins reports whether fragment j (a touching neighbour, -1 for none)
	// paints the same decorating box: d, or for d == nil the block's
	// decorations, which every decorated fragment on the line carries.
	joins := func(j int, d *onLineDecorator) bool {
		if j < 0 || len(appliedDecorationsOf(lineFrags[j].item)) == 0 {
			return false
		}
		return d == nil || slices.Contains(decoratorsOf(lineFrags[j].item.Node, allDecorators, contribCache), d)
	}

	// Pass 2: stamp each fragment from the completed extents.
	out := map[*InlineItem][]css.AppliedTextDecoration{}
	for fragIdx, lf := range lineFrags {
		item := lf.item
		if len(appliedDecorationsOf(item)) == 0 {
			continue
		}
		inlineContribInnerFirst := decoratorsOf(item.Node, allDecorators, contribCache)

		// stampedAny tracks whether the fragment needs its own vector: an
		// entry needs the decorating-box path, sits off its decorating
		// box's baseline (OffsetFromDecoratingBox) or takes another style
		// than its declaring element's (the latter two alone leave
		// HasDecoratingBox false). When every entry collapses to a single
		// non-continued fragment on its box's baseline, the painter's
		// LOU-142 fallback (paint-time textWidth) is the better source of
		// truth — it avoids any sub-pixel drift between layout-time
		// r.InlineSize and paint-time measureTextStr that would otherwise
		// let the test and reference renders disagree even though both go
		// through the same painter.
		stamped, stampedAny := line.stampDecoratingBoxes(lf.lineText, lineStyle, inlineContribInnerFirst)

		// externalIsFragmented is true when an external (block / above-IFC)
		// contributor genuinely spans multiple text fragments on this line.
		// For a single-fragment line that is ALSO the only line of the
		// decorating box (isFirstLine && line.IsLastLine), the external
		// contributor's extent IS the only fragment's extent, so we leave
		// it on the LOU-142 path.
		//
		// CSS Text Decor 4 §3.6 (text-decoration-inset): for a multi-LINE
		// block-level decoration, the inset applies at the OUTER inline-
		// start of the first line and the OUTER inline-end of the last
		// line, NOT at interior line breaks. Without per-line stamping,
		// the painter applies inset on both ends of every line (wrong).
		// Stamp the external contributors when this line is part of a
		// multi-line decorating box.
		externalIsFragmented := firstLineTextIdx != lastLineTextIdx
		isMultiLineExternal := !isFirstLine || !line.IsLastLine
		shouldStampExternal := firstLineTextIdx >= 0 && (externalIsFragmented || isMultiLineExternal)

		// fragX is this text fragment's line-local start; subtracting from
		// the decorator's origin gives an offset that the painter can apply
		// to box.X (in absolute paint coords) without knowing the line-box's
		// absolute placement.
		fragX := lf.x

		// stamp writes decorating box d's per-fragment metadata onto td (d
		// nil for the block's decorations): the box's extent [originX, endX)
		// on the line measured from this fragment, whether this is the box's
		// first and last fragment, and whether its touching neighbours join
		// it. Under box-decoration-break: clone every fragment is its own
		// first and last.
		joinedLeft, joinedRight := joins(lf.left, nil), joins(lf.right, nil)
		stamp := func(td *css.AppliedTextDecoration, originX, endX float64, isFirst, isLast bool, d *onLineDecorator) {
			td.HasDecoratingBox = true
			td.DecoratingBoxOffsetX = originX - fragX
			td.DecoratingBoxWidth = endX - originX
			td.IsFirstFragment = isFirst || td.IsClone
			td.IsLastFragment = isLast || td.IsClone
			td.JoinedAtLeft, td.JoinedAtRight = joinedLeft, joinedRight
			if d != nil {
				td.JoinedAtLeft, td.JoinedAtRight = joins(lf.left, d), joins(lf.right, d)
			}
		}

		k := len(inlineContribInnerFirst)
		nEntries := len(stamped)

		// External (block / above-IFC) contributor entries [0..N-K-1].
		if shouldStampExternal {
			for i := range nEntries - k {
				// The box's first fragment is the first line's first sized
				// fragment, its last the last line's last; interior
				// fragments (a middle line, or mid-line) are neither, so the
				// painter neither trims nor extends there.
				stamp(&stamped[i], lineContentMinX, lineContentMaxX,
					isFirstLine && fragIdx == firstLineTextIdx, line.IsLastLine && fragIdx == lastLineTextIdx, nil)
				stampedAny = true
			}
		}
		// On-line inline-contributor entries. stamped[N-1] ↔ innermost,
		// stamped[N-K] ↔ outermost on-line contributor.
		for i := range k {
			d := inlineContribInnerFirst[i]
			// Stamp when the inline needs fragment-continuity treatment:
			// it spans >1 fragment, continues from a prior line, continues
			// to a subsequent line, OR resolves to `box-decoration-break:
			// clone` (where every fragment is its own logical edge — must
			// always stamp, even for a single fragment on a single line,
			// since clone semantics differ from the LOU-142 fallback path).
			fragmented := d.firstIdx != d.lastIdx || d.continuedFromPriorLine || !d.closedOnLine || d.isClone
			if !d.firstSeen || !fragmented { // !firstSeen: only zero-width fragments, no extent
				continue
			}
			stamp(&stamped[nEntries-1-i], d.originX, d.endX,
				!d.continuedFromPriorLine && fragIdx == d.firstIdx, d.closedOnLine && fragIdx == d.lastIdx, d)
			stampedAny = true
		}

		if !stampedAny {
			continue
		}
		out[item] = stamped
	}
	for _, t := range columnTexts {
		if stamped, changed := line.stampDecoratingBoxes(t, lineStyle, decoratorsOf(t.item.Node, allDecorators, contribCache)); changed {
			out[t.item] = stamped
		}
	}

	return out
}

// stampDecoratingBoxes returns the decorations t applies, each with its
// decorating box's style and scale and, from t's baseline, its baseline. The
// innermost are those of decorators, innermost first; the others are the
// block's, whose box is the line. changed is whether any differs from the
// item's own.
func (line *LineInfo) stampDecoratingBoxes(t lineText, lineStyle *css.Style, decorators []*onLineDecorator) (stamped []css.AppliedTextDecoration, changed bool) {
	stamped = slices.Clone(appliedDecorationsOf(t.item))
	// Blink does not use the decorating box in a vertical writing mode
	// (TextDecorationInfo::ResolveDecorationAt,
	// core/paint/text_decoration_info.cc:201-208 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	isVertical := css.IsVerticalWritingMode(t.item.Style)
	for i := range stamped {
		td := &stamped[i]
		var d *onLineDecorator // nil for the line
		boxStyle, boxShift := lineStyle, 0.0
		if fromInnermost := len(stamped) - 1 - i; fromInnermost < len(decorators) {
			d = decorators[fromInnermost]
			boxStyle, boxShift = d.style, d.baselineShift
		}
		if isVertical {
			boxStyle = t.style
		} else {
			td.OffsetFromDecoratingBox = boxShift - t.baselineShift
			td.DecoratingBoxScale = line.decoratingBoxScale(d)
		}
		changed = changed || td.OffsetFromDecoratingBox != 0 || td.DecoratingBoxScale != 0
		if boxStyle != nil && boxStyle != td.SourceStyle {
			td.SourceStyle, td.UnderlinePosition = boxStyle, boxStyle.GetTextUnderlinePosition()
			changed = true
		}
	}
	return stamped, changed
}

// PrimaryFontPath returns the path of the primary font of a decorating
// box's style, the font a painter reads the box's decoration metrics from
// (Blink's DecoratingBox::GetUsedFont, core/paint/decorating_box.h:57 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, through UsedFont::PrimaryFont).
func PrimaryFontPath(style *css.Style, fonts text.FontConfig) string {
	return resolvePrimaryFontPath(style, fonts)
}

// appliedDecorationsOf returns the decorations item's style applies, nil
// when it has no style. Both passes skip the fragments it returns none for.
func appliedDecorationsOf(item *InlineItem) []css.AppliedTextDecoration {
	if item.Style == nil {
		return nil
	}
	return item.Style.GetAppliedTextDecorations()
}

// decoratorsOf returns the on-line decorators enclosing node, innermost
// first, caching the chain per node: bidi-split fragments of one text node
// share it.
func decoratorsOf(node *html.Node, all []*onLineDecorator, cache map[*html.Node][]*onLineDecorator) []*onLineDecorator {
	if len(all) == 0 {
		return nil
	}
	if chain, ok := cache[node]; ok {
		return chain
	}
	var chain []*onLineDecorator
	for n := node; n != nil; n = flatTreeParentNode(n) {
		for _, d := range all {
			if d.node == n {
				chain = append(chain, d)
				break
			}
		}
	}
	cache[node] = chain
	return chain
}

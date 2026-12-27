package render

// selection_paint.go implements ::selection highlight painting (LOU-344).
// Conceptually mirrors Blink's HighlightPainter / SelectionPaintState
// (third_party/blink/renderer/core/paint/highlight_painter.h @ blob
// 96737c206898cbd27aed2cbeb07c455a3fa3d2dd), simplified to a single
// highlight type (no multi-layer PaintCase dispatch — see LOU-344's
// "Theory of root cause" for why that scope cut is deliberate).
//
// Architecture note: pkg/render previously had NO access to the DOM
// Selection or to stylesheets (it only consumed the pre-built Box tree —
// see Renderer.SetSelectionContext's doc comment). Rather than threading
// selection state through pkg/layout's fragment-emission machinery
// (inline_layout.go's emitTextFragment, deep inside per-line text
// shaping), this resolves the selected sub-range of each text fragment
// AT PAINT TIME using only data already on Box/PaintLayer: box.Node (the
// fragment's originating ELEMENT — see fragmentToBox/emitTextFragment,
// which set frag.Node to the parent element, not the DOM text node) and
// box.Text (the fragment's own rendered string). selectionTextConsumed
// recovers the node-local offset a fragment covers by tracking, per DOM
// text node, how many code units have already been consumed by earlier
// fragments painted in this Render call — DOM text nodes are walked by
// drawText in paint order, which is document order for the common case
// (no bidi reordering across fragment boundaries within one node).

import (
	"cmp"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"louis14/pkg/css"
	"louis14/pkg/html"
	"louis14/pkg/layout"
	"louis14/pkg/text"
	"louis14/pkg/wtf"
)

// crossAxisOriginExtent reads a box's cross-axis (origin, extent) pair:
// (X, Width) under a vertical writing mode, (Y, Height) otherwise. A plain
// function rather than a closure over `vertical` so the per-segment paint path
// allocates nothing.
func crossAxisOriginExtent(b *layout.Box, vertical bool) (float64, float64) {
	if vertical {
		return b.X, b.Width
	}
	return b.Y, b.Height
}

// layoutViewOf returns the LayoutView of the document box is a box of.
func layoutViewOf(box *layout.Box) *layout.LayoutView {
	for ; box != nil; box = box.Parent {
		if root := box.LayoutNode.DocumentElement(); root != nil {
			return root.LayoutView()
		}
	}
	return nil
}

// textOffsetMap returns the map from the offsets of a text, laid out in the
// document of view, to those of what its fragments hold: the text as its
// text-transform leaves it, without its soft hyphens (U+00AD), which show
// nothing themselves. It is nil where the two are the same length. The map of
// the transform is LayoutText::GetVariableLengthTransformResult's
// (core/layout/layout_text.cc:955-958 @
// feb46ee808abee961e9321277b70b55697d3f8ad); Blink's fragments keep their
// soft hyphens, and need no more than it.
func textOffsetMap(view *layout.LayoutView, t *html.Node) *wtf.TextOffsetMap {
	transform := transformOffsetMap(view, t)
	if !strings.ContainsRune(t.Text, text.SoftHyphen) {
		return transform
	}
	var offsetMap wtf.TextOffsetMap
	entries := transform.Entries()
	length, removed := utf8.RuneLen(text.SoftHyphen), 0
	appendEntry := func(e wtf.TextOffsetMapEntry) { offsetMap.Append(e.Source, e.Target-removed) }
	for i, c := range t.Text {
		if c != text.SoftHyphen {
			continue
		}
		for ; len(entries) > 0 && entries[0].Source <= i; entries = entries[1:] {
			appendEntry(entries[0])
		}
		// The piece that ends past the soft hyphen ends where it starts.
		offsetMap.Append(i+length, transform.MapOffset(i)-removed)
		removed += length
	}
	for _, e := range entries {
		appendEntry(e)
	}
	return &offsetMap
}

// transformOffsetMap returns the map from the offsets of a text to those of
// the text its transform made, nil if the two are the same length.
func transformOffsetMap(view *layout.LayoutView, t *html.Node) *wtf.TextOffsetMap {
	if result := view.GetVariableLengthTransformResult(t); result != nil {
		return &result.OffsetMap
	}
	return nil
}

// transformedTextOffset returns the offset, in what the fragments of a text
// hold, of a byte offset in the text itself:
// TextOffsetMap::MapOffset, kept within what the piece of text the offset is in became, as the offset
// mapping unit of such a piece keeps it (OffsetMappingUnit::
// ConvertDOMOffsetToTextContent, core/layout/inline/offset_mapping.cc:
// 154-171 @ feb46ee808abee961e9321277b70b55697d3f8ad, the same lines @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A nil map is that of a text
// whose transform keeps every offset.
func transformedTextOffset(offsetMap *wtf.TextOffsetMap, offset int) int {
	mapped := offsetMap.MapOffset(offset)
	entries := offsetMap.Entries()
	if i := sort.Search(len(entries), func(i int) bool { return entries[i].Source > offset }); i < len(entries) {
		return min(mapped, entries[i].Target)
	}
	return mapped
}

// characterStart returns offset, an offset in text, moved back to the start
// of the character it is in. An offset mapped from the inside of a piece
// of text whose length a transform changed can fall in the middle of a
// character (wtf.TextOffsetMap).
func characterStart(text string, offset int) int {
	for offset > 0 && offset < len(text) && !utf8.RuneStart(text[offset]) {
		offset--
	}
	return offset
}

// selectionOverlapForFragment is selectionOverlapForTransformedText for the
// fragment that holds fragmentText from fragStart of node's transformed
// text, with the ends of the range at the starts of characters.
func selectionOverlapForFragment(rng *html.Range, node *html.Node, offsetMap *wtf.TextOffsetMap, fragmentText string, fragStart int) (start, end int, ok bool) {
	start, end, ok = selectionOverlapForTransformedText(rng, node, offsetMap, fragStart, fragStart+len(fragmentText))
	if !ok {
		return 0, 0, false
	}
	start, end = characterStart(fragmentText, start), characterStart(fragmentText, end)
	return start, end, start < end
}

// selectionOverlapForTextNode is selectionOverlapForTransformedText for
// offsets of node's text as it is in the DOM.
func selectionOverlapForTextNode(rng *html.Range, node *html.Node, fragStart, fragEnd int) (start, end int, ok bool) {
	return selectionOverlapForTransformedText(rng, node, nil, fragStart, fragEnd)
}

// selectionOverlapForTransformedText returns the [start,end) sub-range of a
// text fragment — expressed in FRAGMENT-LOCAL offsets (i.e. already shifted
// so 0 means the start of THIS fragment's own text, not the node's) — that
// falls inside rng, given the fragment covers offsets [fragStart, fragEnd)
// of node's transformed text, to which offsetMap (textOffsetMap) maps the
// offsets of node's text. ok is false when rng is nil or doesn't touch this
// node at all, or the computed range is empty.
//
// Mirrors the DOM Range "partially contained node" containment check
// (https://dom.spec.whatwg.org/#concept-range-partially-contained), with
// node-local offsets just used directly since both StartContainer and
// EndContainer here are always the same text node (the simplified single-
// Range model this engine supports — see html.Range's doc comment).
func selectionOverlapForTransformedText(rng *html.Range, node *html.Node, offsetMap *wtf.TextOffsetMap, fragStart, fragEnd int) (start, end int, ok bool) {
	if rng == nil || node == nil {
		return 0, 0, false
	}

	// nodeSelStart/nodeSelEnd: the selected range expressed in node-local
	// offsets, clamped to [0, len(node.Text)]. A boundary container that
	// is an ancestor ELEMENT (e.g. selectNodeContents(div) where div has
	// one text-node child) selects the text node fully when the text
	// node's index-among-siblings falls within [StartOffset, EndOffset) —
	// the common case in every LOU-344 target test is "select all of the
	// element's children" via selectNodeContents, so the text node is
	// either fully in or fully out for an element-container boundary.
	nodeSelStart, hasStart, startExcluded := nodeLocalBoundary(rng.StartContainer, rng.StartOffset, node, true)
	nodeSelEnd, hasEnd, endExcluded := nodeLocalBoundary(rng.EndContainer, rng.EndOffset, node, false)
	if startExcluded || endExcluded {
		// One side IS related to node's ancestry chain but explicitly
		// excludes it (e.g. a collapsed (div,0)-(div,0) range, where the
		// end boundary's child-index check places node's subtree entirely
		// AFTER the boundary) — this is a hard "not selected" verdict for
		// node, not "this boundary doesn't constrain node" (which would
		// fall through to the permissive 0/len(node.Text) default below).
		return 0, 0, false
	}
	if !hasStart && !hasEnd {
		return 0, 0, false
	}
	if !hasStart {
		nodeSelStart = 0
	}
	if !hasEnd {
		nodeSelEnd = len(node.Text)
	}
	nodeSelStart = max(nodeSelStart, 0)
	nodeSelEnd = min(nodeSelEnd, len(node.Text))
	if nodeSelStart >= nodeSelEnd {
		return 0, 0, false
	}
	// The fragments hold the transformed text.
	nodeSelStart = transformedTextOffset(offsetMap, nodeSelStart)
	nodeSelEnd = transformedTextOffset(offsetMap, nodeSelEnd)

	// Intersect [nodeSelStart, nodeSelEnd) with this fragment's own
	// [fragStart, fragEnd) node-local span, then shift to fragment-local.
	overlapStart := max(nodeSelStart, fragStart)
	overlapEnd := min(nodeSelEnd, fragEnd)
	if overlapStart >= overlapEnd {
		return 0, 0, false
	}
	return overlapStart - fragStart, overlapEnd - fragStart, true
}

// nodeLocalBoundary resolves a single DOM Range boundary point (container,
// offset) against a specific text node, returning the node-local character
// offset that boundary implies for that node. The two bools distinguish
// three outcomes the caller (selectionOverlapForTextNode) must NOT
// conflate:
//   - ok=true:                the boundary constrains node to the returned offset.
//   - ok=false, excluded=false: the boundary is UNRELATED to node (its
//     container isn't node or an ancestor of node) — doesn't constrain
//     node's selected range at all; the caller may default-fill this side.
//   - ok=false, excluded=true:  the boundary IS related to node's ancestry
//     but explicitly places node's subtree entirely outside the selected
//     range (e.g. a collapsed (div,0)-(div,0) range, where node's subtree
//     starts at-or-after the end boundary) — node is NOT selected, full
//     stop; default-filling this side as if unconstrained would wrongly
//     select all of node.
//
// isStart selects which extreme to assume when container is an ancestor
// ELEMENT of node (at any depth, not just the direct parent — e.g.
// selectNodeContents(div) where node is several levels deep inside a
// nested <span>, active-selection-018.html) rather than node itself: per
// DOM Range semantics, a child-index offset into an element container
// selects whole child subtrees [offset_start, offset_end). Walks UP from
// node to find the ancestor-or-self whose direct parent is container, then
// applies the same child-index containment check against THAT ancestor's
// position among container's children — node is included (fully, from 0 /
// to its full length) exactly when that ancestor subtree is.
func nodeLocalBoundary(container *html.Node, offset int, node *html.Node, isStart bool) (off int, ok bool, excluded bool) {
	if container == nil {
		return 0, false, false
	}
	if container == node {
		// offset is a UTF-16 code-unit offset (html.Range's doc comment);
		// node.Text is a Go UTF-8 string, so it must be converted before
		// use as a byte index — see html.UTF16OffsetToByteOffset's doc
		// comment.
		return html.UTF16OffsetToByteOffset(node.Text, offset), true, false
	}
	// Walk up from node looking for the ancestor-or-self whose parent is
	// container — that ancestor is the whole subtree the child-index
	// offset selects or excludes. The walk is on the DOM, not the flat
	// tree: a Range boundary is a DOM position, and Blink's
	// ToPositionInFlatTree is not ported, so a range and a node in
	// different trees are unrelated here.
	ancestor := node
	for ancestor != nil && ancestor.Parent != container {
		ancestor = ancestor.Parent
	}
	if ancestor == nil {
		return 0, false, false // container is not an ancestor of node at all
	}
	idx := -1
	for i, c := range container.Children {
		if c == ancestor {
			idx = i
			break
		}
	}
	if idx < 0 {
		return 0, false, false
	}
	if isStart {
		if offset <= idx {
			return 0, true, false // node's containing subtree starts at-or-after the start boundary: fully included from 0
		}
		return 0, false, true // start boundary is past this subtree: node excluded
	}
	if offset > idx {
		return len(node.Text), true, false // node's containing subtree ends at-or-before the end boundary: fully included to the end
	}
	return 0, false, true // end boundary is at-or-before this subtree: node excluded
}

// highlightSpan is a [start,end) fragment-local byte range that should be
// painted with highlight colors — the target-text analog of the single
// (selStart, selEnd) pair selectionOverlapForTextNode returns, generalized
// to a slice since ::target-text (unlike ::selection) can have multiple
// simultaneous, possibly-overlapping match ranges (LOU-349).
type highlightSpan struct {
	start, end int
}

// targetTextOverlapsForTextNode computes the fragment-local highlight spans
// for node given ALL of the document's current ::target-text match ranges,
// merging overlapping/adjacent spans into one continuous span (
// target-text-009.html's "match me" + "me and me" overlap at "me" and must
// paint as a single uninterrupted band, not two abutting rects with a
// double-painted seam). Reuses selectionOverlapForTextNode per range
// (LOU-349's ticket: prefer the smallest change over generalizing
// nodeLocalBoundary itself — see text_fragment.go's
// FindTextFragmentMatches doc comment for why cross-text-node matches are
// already decomposed into one same-node Range per spanned node before
// reaching here, so every range passed in is guaranteed StartContainer ==
// EndContainer == some single text node and nodeLocalBoundary's existing
// same-node fast path applies directly).
func targetTextOverlapsForTextNode(ranges []*html.Range, node *html.Node, offsetMap *wtf.TextOffsetMap, fragmentText string, fragStart int) []highlightSpan {
	if len(ranges) == 0 {
		return nil
	}
	var spans []highlightSpan
	for _, rng := range ranges {
		start, end, ok := selectionOverlapForFragment(rng, node, offsetMap, fragmentText, fragStart)
		if !ok {
			continue
		}
		spans = append(spans, highlightSpan{start: start, end: end})
	}
	return mergeHighlightSpans(spans)
}

// mergeHighlightSpans sorts spans by start offset and merges any that
// overlap or touch (span A's end >= span B's start) into one continuous
// span. Standard "merge intervals" pass — kept as its own function (rather
// than inlined in targetTextOverlapsForTextNode) since the merge logic is
// independent of how the input spans were derived.
func mergeHighlightSpans(spans []highlightSpan) []highlightSpan {
	if len(spans) == 0 {
		return nil
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i].start < spans[j].start })
	merged := []highlightSpan{spans[0]}
	for _, s := range spans[1:] {
		last := &merged[len(merged)-1]
		if s.start <= last.end {
			last.end = max(last.end, s.end)
			continue
		}
		merged = append(merged, s)
	}
	return merged
}

// resolveSelectionPseudoStyle returns the computed ::selection style for
// originating (the originating element of a text fragment), or nil if no
// selection context is configured or originating is nil. Memoized per
// Render call in r.selectionStyleCache since multiple fragments commonly
// share one originating element (line-wrapped runs of the same <p>).
func (r *Renderer) resolveSelectionPseudoStyle(originating *html.Node) *css.Style {
	if r.selectionStyleCache == nil {
		r.selectionStyleCache = make(map[*html.Node]*css.Style)
	}
	return r.resolveHighlightPseudoStyle(originating, "selection", r.selectionStyleCache)
}

// resolveTargetTextPseudoStyle returns the computed ::target-text style for
// originating, or nil if originating is nil. Mirrors
// resolveSelectionPseudoStyle exactly (LOU-349) — memoized in its own
// r.targetTextStyleCache (kept separate from selectionStyleCache since one
// originating element can carry both an author ::selection AND
// ::target-text rule simultaneously, two independent style values that
// must not collide on a shared cache key).
func (r *Renderer) resolveTargetTextPseudoStyle(originating *html.Node) *css.Style {
	if r.targetTextStyleCache == nil {
		r.targetTextStyleCache = make(map[*html.Node]*css.Style)
	}
	return r.resolveHighlightPseudoStyle(originating, "target-text", r.targetTextStyleCache)
}

// resolveCustomHighlightPseudoStyle returns the computed ::highlight(name)
// style for originating, or nil if originating is nil (LOU-354). Mirrors
// resolveSelectionPseudoStyle/resolveTargetTextPseudoStyle, but memoized in
// a per-NAME cache (r.customHighlightStyleCaches[name]) rather than one
// shared map — see that field's doc comment in render.go for why one
// originating element can need independent styles for multiple
// simultaneously-registered highlight names (highlight-painting-
// currentcolor-001.html's ::highlight(a) and ::highlight(b)).
func (r *Renderer) resolveCustomHighlightPseudoStyle(originating *html.Node, name string) *css.Style {
	if r.customHighlightStyleCaches == nil {
		r.customHighlightStyleCaches = make(map[string]map[*html.Node]*css.Style)
	}
	cache, ok := r.customHighlightStyleCaches[name]
	if !ok {
		cache = make(map[*html.Node]*css.Style)
		r.customHighlightStyleCaches[name] = cache
	}
	return r.resolveHighlightPseudoStyle(originating, "highlight("+name+")", cache)
}

// resolveHighlightPseudoStyle is the shared implementation behind
// resolveSelectionPseudoStyle/resolveTargetTextPseudoStyle/
// resolveCustomHighlightPseudoStyle, parameterized
// by pseudo-element name and which per-Render-call cache to memoize into —
// factored out when LOU-349 added the ::target-text variant with an
// otherwise byte-identical body (CLAUDE.md §4: 2+ near-identical paths are
// dedupe-in-scope).
//
// LOU-352: resolution follows CSS Pseudo-4's highlight cascade — the chain
// walk in resolveHighlightChainStyle, mirroring Blink's per-element
// StyleHighlightData tree. When NO rule for this highlight matches
// originating or any of its ancestors, the chain style is nil (Blink:
// HighlightStyleUtils::HighlightPseudoStyle returns nullptr and paint falls
// back to DefaultHighlightColor — highlight_style_utils.cc:295-298 @
// Chromium main 72259ecfb56eacf259e21783dd2b31608ac951a3); louis14 instead
// bakes those UA defaults into a per-node resolved style here, via the
// plain ComputePseudoElementStyle fallback (its applySelectionCascade/
// applyTargetTextCascade stamp the UA pair when authorSet is empty), which
// is also why this is deliberately NOT gated on
// len(r.selectionStylesheets) == 0: a page with no stylesheets at all must
// still resolve the UA default highlight colors when this highlight is
// active.
func (r *Renderer) resolveHighlightPseudoStyle(originating *html.Node, pseudoElement string, cache map[*html.Node]*css.Style) *css.Style {
	if originating == nil {
		return nil
	}
	if cached, ok := cache[originating]; ok {
		return cached
	}
	style := r.resolveHighlightChainStyle(originating, pseudoElement)
	if style == nil {
		style = css.ComputePseudoElementStyle(originating, pseudoElement, r.selectionStylesheets, r.selectionViewportW, r.selectionViewportH, r.originatingParentStyles(originating)...)
	}
	cache[originating] = style
	return style
}

// resolveHighlightChainStyle resolves one node's position in the highlight
// inheritance chain for pseudoElement (CSS Pseudo-4 §highlight-cascade),
// memoized per pseudo-element name in r.highlightChainStyleCaches. Mirrors
// Blink's Element::RecalcHighlightStyles (core/dom/element.cc:7091-7195 @
// 72259ecf) walking the inherited ComputedStyle::HighlightData tree
// (computed_style_extra_fields.json5:540-548, `inherited: true`):
//
//   - a node NO rule for this highlight matches simply shares its parent
//     element's chain style (possibly nil) — Blink's inherited HighlightData
//     with no per-element recalc;
//   - a node with matching rules computes its own style with the parent's
//     chain style as the inheritance base for ALL properties
//     (ComputeHighlightPseudoElementStyle — Blink's
//     StyleForHighlightPseudoElement with highlight_parent =
//     parent_highlights->TargetText() etc., element.cc:7150-7157).
//
// The rule-match gate (css.HasPseudoElementRules) is the analog of the
// ComputedStyle::HasPseudoElementStyle(pseudo) bit
// ElementRuleCollector::DidMatchRule sets (element_rule_collector.cc:1376),
// which gates Blink's per-highlight recalc the same way.
//
// nil means no rule for this highlight matches originating OR any ancestor
// — the caller (resolveHighlightPseudoStyle) then bakes the UA-default
// fallback per node.
func (r *Renderer) resolveHighlightChainStyle(originating *html.Node, pseudoElement string) *css.Style {
	if originating == nil || originating.Type != html.ElementNode {
		return nil
	}
	if r.highlightChainStyleCaches == nil {
		r.highlightChainStyleCaches = make(map[string]map[*html.Node]*css.Style)
	}
	chainCache, ok := r.highlightChainStyleCaches[pseudoElement]
	if !ok {
		chainCache = make(map[*html.Node]*css.Style)
		r.highlightChainStyleCaches[pseudoElement] = chainCache
	}
	if cached, ok := chainCache[originating]; ok {
		return cached
	}
	// The highlight parent is the flat tree parent, as for any inherited
	// style: Element::RecalcHighlightStyles takes the parent style's
	// StyleHighlightData (core/dom/element.cc:7091-7111 @ a9f50e52), and
	// that style is the one of LayoutTreeBuilderTraversal::ParentElement
	// (Element::ParentComputedStyle, core/dom/element.cc:5091-5103 @
	// a9f50e52).
	highlightParent := r.resolveHighlightChainStyle(html.LayoutTreeBuilderTraversalParentElement(originating), pseudoElement)
	style := highlightParent
	if css.HasPseudoElementRules(originating, pseudoElement, r.selectionStylesheets, r.selectionViewportW, r.selectionViewportH) {
		style = css.ComputeHighlightPseudoElementStyle(originating, pseudoElement, r.selectionStylesheets, r.selectionViewportW, r.selectionViewportH, highlightParent, r.originatingParentStyles(originating)...)
	}
	chainCache[originating] = style
	return style
}

// originatingParentStyles looks up the originating element's own computed
// style for use as ComputePseudoElementStyle's parentStyles. Style isn't
// tracked on *html.Node directly (it lives on layout.Box/css cascade
// results, not the DOM tree) — it comes from r.nodeBoxIndex (populated once
// per Render call, see render.go). Passing it makes custom properties (--x)
// on the originating element visible to var() references in the highlight
// pseudo's rule (CSS Custom Properties §3 — pseudo-elements inherit custom
// properties from their originating element). Without this, `main::selection
// { background-color: var(--x, red) }` with `main { --x: green }` silently
// fell back to the var() fallback value instead of resolving --x
// (highlight-styling-002.html). A missing originating box (nil return) is
// still a valid input — ComputePseudoElementStyle's parent-inheritance
// block is a no-op then, same as for any node not in the index.
func (r *Renderer) originatingParentStyles(originating *html.Node) []*css.Style {
	if box, ok := r.nodeBoxIndex[originating]; ok && box.Style != nil {
		return []*css.Style{box.Style}
	}
	return nil
}

// findOriginatingTextNode finds the text-node child of box's node in the
// flat tree (a text fragment's node is its text's flat tree parent) whose
// content, when fragments are consumed in document order, covers the
// given fragment text — returning the text node, the offset map of its
// text-transform (textOffsetMap) and the [fragStart, fragEnd) range this
// fragment's box.Text occupies in the node's transformed text. Uses
// r.selectionTextConsumed to track how much of each text node's content
// has already been claimed by earlier fragments painted this Render call.
//
// Offsets are BYTE offsets into what the fragments of the node hold (Go
// string indexing; node.Text where textOffsetMap is nil), NOT
// the UTF-16 code-unit offsets html.Range's StartOffset/EndOffset use
// (see html.UTF16OffsetToByteOffset's doc comment for where that
// conversion happens before a Range offset reaches this byte space).
func (r *Renderer) findOriginatingTextNode(box *layout.Box, fragmentText string) (*html.Node, *wtf.TextOffsetMap, int, int) {
	parent := box.Node
	if parent == nil {
		return nil, nil, 0, 0
	}
	if r.selectionTextConsumed == nil {
		r.selectionTextConsumed = make(map[*html.Node]int)
		r.selectionCreditedText = make(map[*html.Node]*html.Node)
	}
	fragLen := len(fragmentText)
	view := layoutViewOf(box)
	for _, child := range html.FlatTreeTraversalChildrenOf(parent) {
		if child.Type != html.TextNode {
			continue
		}
		consumed := r.selectionTextConsumed[child]
		offsetMap := textOffsetMap(view, child)
		remaining := transformedTextOffset(offsetMap, len(child.Text)) - consumed
		if remaining <= 0 {
			continue
		}
		if fragLen <= remaining {
			fragStart := consumed
			fragEnd := consumed + fragLen
			r.selectionTextConsumed[child] = fragEnd
			r.selectionCreditedText[parent] = child
			return child, offsetMap, fragStart, fragEnd
		}
	}
	// No exact-fit text-node child found (the fragment spans a
	// generated/pseudo text node not present in the DOM, e.g. ::before
	// content, or a non-text-only child mix this lookup doesn't model).
	// Selection painting is skipped for this fragment — drawText's caller
	// falls back to the single-color path, which is
	// correct-but-unhighlighted rather than wrong.
	return nil, nil, 0, 0
}

// hyphenSelectionSegments is computeSelectionSegments for a hyphen, generated
// text with no DOM offsets of its own: all of it is selected where the
// character before it is, the soft hyphen it stands for or, hyphenated
// automatically, the last letter (LayoutSelection::ComputeSelectionStatus,
// core/editing/layout_selection.cc:663-697 @
// feb46ee808abee961e9321277b70b55697d3f8ad). That character ends what the
// fragments before the hyphen in visual order, which are painted before it,
// hold of the text (FragmentItem::StartOffsetInContainer,
// core/layout/inline/fragment_item.cc:619-638 @
// feb46ee808abee961e9321277b70b55697d3f8ad): a hyphen that comes first on
// the first line, right to left, has none. ::highlight() and ::target-text
// ranges are of the DOM, and are not painted on it.
func (r *Renderer) hyphenSelectionSegments(box *layout.Box) (segs []selectionSegment, selectionOnly bool) {
	whole := []selectionSegment{{start: 0, end: len(box.Text)}}
	if r.selectionRange == nil {
		return whole, false
	}
	node := box.HyphenOf
	// A text split for ::first-letter is in text nodes of layout's own, which
	// the DOM's ranges do not name: the hyphen follows the text before it.
	if box.Node != nil && !slices.Contains(html.FlatTreeTraversalChildrenOf(box.Node), node) {
		node = r.selectionCreditedText[box.Node]
		if node == nil {
			return whole, false
		}
	}
	offsetMap := textOffsetMap(layoutViewOf(box), node)
	// Where the fragments so far end, and, in the text itself, past the soft
	// hyphens there.
	at := r.selectionTextConsumed[node]
	end := offsetMap.InverseMapOffset(at)
	// A line-left hyphen at offset 0 has no fragment before it, though soft
	// hyphens may lead the text and put end past them.
	if end == 0 || at == 0 && box.HyphenIsLineLeft {
		return whole, false
	}
	// The character that ends at end is selected where its last byte is.
	if _, _, ok := selectionOverlapForTextNode(r.selectionRange, node, end-1, end); !ok {
		return whole, false
	}
	segs = r.highlightSegmentsFromLayers(box.Node, box.Text, []highlightLayer{{
		id:    highlightLayerName{kind: "selection"},
		spans: []highlightSpan{{start: 0, end: len(box.Text)}},
	}})
	segs[len(segs)-1].selectsSoftLineBreak = r.selectsSoftLineBreak(box, node, offsetMap, at)
	return segs, true
}

// selectionSegment describes one paint segment of a split text run: a
// [start,end) byte range of the fragment's text (Box.Text), which is in
// logical order as the DOM ranges over it are, and how the highlight layers
// active over it paint it. It is Blink's HighlightPart
// (core/paint/highlight_overlay.h:179 @
// feb46ee808abee961e9321277b70b55697d3f8ad and
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), whose range is in the same
// order; an unselected segment is a part of type kOriginating. Where the
// range lies along the line is highlightPainter's to say.
type selectionSegment struct {
	start, end int

	// highlightPartStyle is zero where no highlight layer is active.
	highlightPartStyle

	// selectsSoftLineBreak: this segment holds the fragment's logical end
	// and the selection continues past the soft line break after it, so
	// its ::selection rect is widened by the font's space width
	// (LayoutSelectionStatus.line_break == kSelected; see
	// selectsSoftLineBreak).
	selectsSoftLineBreak bool
}

// highlighted reports whether a highlight layer is active over the segment.
func (seg selectionSegment) highlighted() bool { return len(seg.layers) > 0 }

// selected reports whether the selection is over the segment.
func (seg selectionSegment) selected() bool {
	return slices.ContainsFunc(seg.layers, func(pl highlightPartLayer) bool { return pl.id.kind == "selection" })
}

// highlightPartLayer is one highlight layer active over a part: its
// HighlightBackground and HighlightTextShadow (core/paint/
// highlight_overlay.h, same SHA), with the colors already resolved against
// the layers below it in this part.
type highlightPartLayer struct {
	id highlightLayerName
	// index is the layer's place in the fragment's overlay stack, bottom
	// layer first (HighlightBackground::layer_index), set by
	// highlightSegmentsFromLayers.
	index       int
	background  *css.Color       // nil = none
	textShadows []css.TextShadow // the layer's own text-shadow
}

// highlightPartStyle is how the highlight layers active over a part paint
// it.
type highlightPartStyle struct {
	// foreground: HighlightPart::style's current color, the topmost
	// layer color; nil = the fragment's own layer.CurrentColor.
	foreground *css.Color

	// decorations: the active highlight layers' own text decorations,
	// bottom layer first, each in its layer's resolved
	// text-decoration-color (HighlightPart::decorations without the
	// originating entry). One with HasColor unset takes the fragment's
	// originating color: no layer up to its own sets a color.
	decorations []css.AppliedTextDecoration

	// layers: the active highlight layers, bottom layer first, with what
	// each paints beneath the text (HighlightPart::backgrounds and
	// ::text_shadows).
	layers []highlightPartLayer
}

// highlightColors is the colors one highlight pseudo-element's style sets.
type highlightColors struct {
	background *css.Color // nil = none
	foreground *css.Color // nil = the layer below's
	// backgroundIsCurrentColor: background-color is the currentColor
	// keyword, resolved against the layer's current color in
	// highlightLayerStackColors.
	backgroundIsCurrentColor bool
}

// resolveHighlightColors reads the color and background-color a highlight
// pseudo-element's resolved style sets.
func resolveHighlightColors(pseudoStyle *css.Style) highlightColors {
	if pseudoStyle == nil {
		return highlightColors{}
	}
	var hc highlightColors
	// A literal `background-color: currentColor` is NOT resolved here: it
	// resolves against this layer's current color, which may itself come
	// from the layer below, so highlightLayerStackColors resolves it once
	// the layer's foreground is known (backgroundIsCurrentColor).
	if bg, ok := pseudoStyle.Get("background-color"); ok && strings.EqualFold(bg, "currentColor") {
		hc.backgroundIsCurrentColor = true
	} else if ok {
		if c, ok := pseudoStyle.ResolvedColor(bg); ok {
			hc.background = &c
		}
	}
	if cv, ok := pseudoStyle.Get("color"); ok {
		if c, ok := css.ParseColor(cv); ok {
			hc.foreground = &c
		}
	}
	return hc
}

// highlightLayerName identifies one layer of the CSS Pseudo-4
// §highlight-overlay-stack, bottom-to-top: a named ::highlight(name)
// (LOU-354) below ::target-text below ::selection. Distinct from a plain
// string so highlightLayerStack's construction can't be confused with a
// custom-highlight NAME that happens to be spelled "target-text" or
// "selection" (::highlight(name)'s name is an author-chosen identifier,
// theoretically any string).
type highlightLayerName struct {
	kind string // "custom", "target-text", or "selection"
	name string // the custom-highlight registry name; "" for target-text/selection
}

// highlightLayer pairs one active layer's resolved highlightColors with the
// span it's active over (fragment-local, per targetTextOverlapsForTextNode/
// selectionOverlapForTextNode).
type highlightLayer struct {
	id    highlightLayerName
	spans []highlightSpan
}

// computeSelectionSegments splits a text fragment into paint segments based
// on the CSS Pseudo-4 §highlight-overlay-stack: the originating element at
// the bottom, then registered ::highlight(name) custom highlights (LOU-354,
// in r.customHighlightOrder), then ::target-text (LOU-349), then ::selection
// (LOU-344) on top. Returns a single unhighlighted segment spanning the
// whole text when no layer is configured or none overlaps this fragment;
// the common fast-path callers should check via
// len(segs) == 1 && !segs[0].highlighted() to skip the splitting machinery
// entirely.
//
// selectionOnly reports that the selection is over the fragment and its
// text node carries no ::highlight() or ::target-text range anywhere, even
// outside the fragment: the marker half of HighlightPainter::
// ComputePaintCase's kFastSelection (core/paint/highlight_painter.cc:
// 660-706 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, whose target_ and
// custom_ are the node's markers, not the fragment's).
func (r *Renderer) computeSelectionSegments(box *layout.Box) (segs []selectionSegment, selectionOnly bool) {
	whole := []selectionSegment{{start: 0, end: len(box.Text)}}
	if box.Node == nil || box.Text == "" {
		return whole, false
	}
	if r.selectionRange == nil && len(r.targetTextRanges) == 0 && len(r.customHighlights) == 0 {
		return whole, false
	}
	if box.HyphenOf != nil {
		return r.hyphenSelectionSegments(box)
	}
	text := box.Text
	textNode, offsetMap, fragStart, fragEnd := r.findOriginatingTextNode(box, text)
	if textNode == nil {
		return whole, false
	}

	var layers []highlightLayer
	for _, name := range r.customHighlightOrder {
		spans := targetTextOverlapsForTextNode(r.customHighlights[name], textNode, offsetMap, text, fragStart)
		if len(spans) == 0 {
			continue
		}
		layers = append(layers, highlightLayer{id: highlightLayerName{kind: "custom", name: name}, spans: spans})
	}
	if spans := targetTextOverlapsForTextNode(r.targetTextRanges, textNode, offsetMap, text, fragStart); len(spans) > 0 {
		layers = append(layers, highlightLayer{id: highlightLayerName{kind: "target-text"}, spans: spans})
	}
	breakSelected := false
	if r.selectionRange != nil {
		if selStart, selEnd, ok := selectionOverlapForFragment(r.selectionRange, textNode, offsetMap, text, fragStart); ok {
			selectionOnly = len(layers) == 0 && !r.textNodeHasHighlightMarkers(textNode)
			layers = append(layers, highlightLayer{id: highlightLayerName{kind: "selection"}, spans: []highlightSpan{{start: selStart, end: selEnd}}})
			// The selection reaches the fragment's logical end.
			breakSelected = selEnd == len(text) && r.selectsSoftLineBreak(box, textNode, offsetMap, fragEnd)
		}
	}
	if len(layers) == 0 {
		return whole, false
	}

	segs = r.highlightSegmentsFromLayers(box.Node, text, layers)
	// The segment holding the fragment's logical end.
	segs[len(segs)-1].selectsSoftLineBreak = breakSelected
	return segs, selectionOnly
}

// adjustMidCluster says where an offset inside a grapheme cluster goes
// (blink::AdjustMidCluster, platform/fonts/shaping/shape_result.h:76 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :75 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type adjustMidCluster int

const (
	// adjustMidClusterToEnd: to the cluster's logical end (kToEnd).
	adjustMidClusterToEnd adjustMidCluster = iota
	// adjustMidClusterToStart: to the cluster's logical start (kToStart).
	adjustMidClusterToStart
)

// adjustOffsetMidCluster returns offset, a byte offset in the text whose
// grapheme clusters end at clusterEnds, moved to an edge of the cluster it
// is inside of; an offset at a cluster edge is returned as it is.
// ShapeResultRun::XPositionForOffset does this to the offset it is asked the
// position of, a cluster's advance being divided evenly among its graphemes
// (platform/fonts/shaping/shape_result.cc:262-413 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :227 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func adjustOffsetMidCluster(clusterEnds []int, offset int, adjust adjustMidCluster) int {
	i, atEdge := slices.BinarySearch(clusterEnds, offset)
	switch {
	case atEdge || offset <= 0 || i == len(clusterEnds):
		return offset
	case adjust == adjustMidClusterToEnd:
		return clusterEnds[i]
	case i == 0:
		return 0
	default:
		return clusterEnds[i-1]
	}
}

// highlightEdgeInfo is where one edge of a highlight part lies along the
// line (HighlightPainter::HighlightEdgeInfo, core/paint/
// highlight_painter.h:222 @ feb46ee808abee961e9321277b70b55697d3f8ad, :220 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type highlightEdgeInfo struct {
	// offset is in the fragment's text, at a cluster edge.
	offset int
	// x is the edge's distance from the fragment's line-left edge:
	// ShapeResult::CaretPositionForOffset (platform/fonts/shaping/
	// shape_result.cc:855-861 @ feb46ee808abee961e9321277b70b55697d3f8ad,
	// :734 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), at the scale text-fit
	// paints the text at (FragmentItem::CaretInlinePositionForOffset).
	x float64
	// unscaledX is x without that scale, which HighlightPainter's own edges do
	// not have (HighlightEdgeInfo::x, core/paint/highlight_painter.cc:516-548 @
	// feb46ee808abee961e9321277b70b55697d3f8ad). Only decorations are there
	// (unscaledDecorations).
	unscaledX float64
}

// highlightPainter says where the ranges of one text fragment's highlight
// parts lie, as Blink's HighlightPainter and the FragmentItem it paints do
// (core/paint/highlight_painter.cc, core/layout/inline/fragment_item.cc @
// feb46ee808abee961e9321277b70b55697d3f8ad and
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Every rect and every text
// origin of the highlight path is made of its edges, so the order of the
// fragment's characters along the line is read here and nowhere else.
type highlightPainter struct {
	r      *Renderer
	layer  *PaintLayer // the whole fragment's
	fontID int32
	info   textFragmentPaintInfo // the whole fragment's
	// crossOrigin and crossExtent are the ::selection rect's side across the
	// line (selectionRectCrossAxis). The other highlights' is the fragment's
	// own (backgroundRect).
	crossOrigin, crossExtent float64
	// edgesInfo holds both cluster edges of every part edge, by offset
	// (HighlightPainter::edges_info_, core/paint/highlight_painter.cc:516-548
	// @ feb46ee808abee961e9321277b70b55697d3f8ad, :505-534 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, which holds the kToEnd edge
	// alone: the background rects, which need the other, ask the shape
	// result).
	edgesInfo []highlightEdgeInfo
}

// newHighlightPainter makes the painter of layer's fragment, cut into segs.
//
// An edge is a caret in the fragment's one ShapeResult, the last edge being
// the fragment's own inline size. Each part of a fragment painted as strings
// is shaped apart from its neighbours, so an edge is where the parts before it
// end: the sum of their advances from the line-left edge. In a run of tabs
// only the leftmost can have another width than the tab stops are apart
// (Box.TabStopInterval), so its edges are counted from the line-right one.
func (r *Renderer) newHighlightPainter(layer *PaintLayer, fontID int32, segs []selectionSegment) *highlightPainter {
	box, fit := layer.Box, layer.Box.TextFitScale
	p := &highlightPainter{r: r, layer: layer, fontID: fontID, info: r.textFragmentPaintInfo(layer)}
	p.crossOrigin, p.crossExtent = selectionRectCrossAxis(box, layer.IsVerticalText)

	// The first part starts at 0, and every other one where the one before
	// it ends.
	clusterEnds := text.GraphemeClusterEnds(box.Text)
	offsets := make([]int, 1, 2*len(segs)+1)
	for _, seg := range segs {
		offsets = append(offsets,
			adjustOffsetMidCluster(clusterEnds, seg.end, adjustMidClusterToStart),
			adjustOffsetMidCluster(clusterEnds, seg.end, adjustMidClusterToEnd))
	}
	slices.Sort(offsets)
	offsets = slices.Compact(offsets)
	var positions []float64 // of the offsets, in the fragment's ShapeResult
	if p.info.shapeResult != nil {
		positions = box.TextShapeResult.CaretPositionsForOffsets(offsets, clusterEnds)
	}

	// The edges are made from line-left to line-right: in the text's order,
	// or last first in a right-to-left fragment.
	if layer.isRightToLeft() {
		slices.Reverse(offsets)
		slices.Reverse(positions)
	}
	p.edgesInfo = make([]highlightEdgeInfo, len(offsets))
	for i, offset := range offsets {
		edge := &p.edgesInfo[i]
		edge.offset = offset
		if i == 0 {
			continue
		}
		before := p.edgesInfo[i-1]
		switch {
		case i == len(offsets)-1:
			edge.x = layer.decorationInlineSize()
		case isFlowControl(box):
			tabsAfter := len(box.Text) - p.lineLeftLength(*edge)
			edge.x = layer.decorationInlineSize() - float64(tabsAfter)*box.TabStopInterval
		case positions != nil:
			edge.x = fit.ScalePosition(positions[i])
		default:
			edge.x = before.x + fit.ScalePosition(r.measureTextPart(p.partBetween(before, *edge), fontID))
		}
		edge.unscaledX = edge.x / fit.PaintScale()
		if positions != nil {
			edge.unscaledX = positions[i] * fit.Factor() / fit.PaintScale()
		}
	}
	if layer.isRightToLeft() {
		slices.Reverse(p.edgesInfo) // by offset, as edge searches them
	}
	return p
}

// paintScale is the scale text-fit paints the fragment's text at, in its font
// of the scaled size.
func (p *highlightPainter) paintScale() float64 {
	return p.layer.Box.TextFitScale.PaintScale()
}

// edge returns the edge at offset, which is an edge of one of the
// fragment's parts; an offset inside a cluster, whose two edges are then
// the edges on either side of it, goes to the one adjust names
// (LocalRectInWritingModeSpace's lower_bound in edges_info_,
// core/paint/highlight_painter.cc:1087-1098 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :1071-1082 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (p *highlightPainter) edge(offset int, adjust adjustMidCluster) highlightEdgeInfo {
	i, atEdge := slices.BinarySearchFunc(p.edgesInfo, offset, func(edge highlightEdgeInfo, offset int) int {
		return cmp.Compare(edge.offset, offset)
	})
	if !atEdge && adjust == adjustMidClusterToStart {
		i--
	}
	return p.edgesInfo[i]
}

// atLineLeft and atLineRight report whether an edge is the fragment's own
// line-left or line-right edge, not a cut inside it.
func (p *highlightPainter) atLineLeft(edge highlightEdgeInfo) bool {
	return p.lineLeftLength(edge) == 0
}
func (p *highlightPainter) atLineRight(edge highlightEdgeInfo) bool {
	return p.lineLeftLength(edge) == len(p.layer.Box.Text)
}

// lineLeftLength is how many bytes of the fragment's text are on the line-left
// side of edge: those after it in a right-to-left fragment.
func (p *highlightPainter) lineLeftLength(edge highlightEdgeInfo) int {
	if p.layer.isRightToLeft() {
		return len(p.layer.Box.Text) - edge.offset
	}
	return edge.offset
}

// partBetween is the layer of the fragment's text between two of its edges,
// given in either order.
func (p *highlightPainter) partBetween(a, b highlightEdgeInfo) PaintLayer {
	return p.layer.textPart(min(a.offset, b.offset), max(a.offset, b.offset))
}

// lineLeftAndRightForOffsets returns the line-left and the line-right edge
// of the fragment's text from startOffset to endOffset, as a highlight's
// background covers it: a start inside a cluster goes to the cluster's
// start and an end to its end, and the two change places in a right-to-left
// fragment (FragmentItem::LineLeftAndRightForOffsets, core/layout/inline/
// fragment_item.cc:1169-1236 @ feb46ee808abee961e9321277b70b55697d3f8ad,
// :1132-1199 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (p *highlightPainter) lineLeftAndRightForOffsets(startOffset, endOffset int) (lineLeft, lineRight highlightEdgeInfo) {
	return p.inLineOrder(p.edge(startOffset, adjustMidClusterToStart), p.edge(endOffset, adjustMidClusterToEnd))
}

// partEdges returns the line-left and the line-right edge of the part from
// one offset to another, as its decorations, its clip and its text have
// them: both go to their cluster's end, so a cluster is in the part its
// start is in, which is the part whose text paints it
// (HighlightPainter::LocalRectInWritingModeSpace's kOverlay case,
// core/paint/highlight_painter.cc:1079-1118 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :1063-1102 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (p *highlightPainter) partEdges(from, to int) (lineLeft, lineRight highlightEdgeInfo) {
	return p.inLineOrder(p.edge(from, adjustMidClusterToEnd), p.edge(to, adjustMidClusterToEnd))
}

// inLineOrder returns two edges, line-left one first.
func (p *highlightPainter) inLineOrder(a, b highlightEdgeInfo) (lineLeft, lineRight highlightEdgeInfo) {
	// By their place in the text, not their position: two edges with a
	// cluster of no advance between them are at one position.
	if p.lineLeftLength(a) > p.lineLeftLength(b) {
		return b, a
	}
	return a, b
}

// textNodeHasHighlightMarkers reports whether a ::highlight() or
// ::target-text range reaches node's text at all.
func (r *Renderer) textNodeHasHighlightMarkers(node *html.Node) bool {
	reaches := func(ranges []*html.Range) bool {
		return slices.ContainsFunc(ranges, func(rng *html.Range) bool {
			_, _, ok := selectionOverlapForTextNode(rng, node, 0, len(node.Text))
			return ok
		})
	}
	if reaches(r.targetTextRanges) {
		return true
	}
	for _, ranges := range r.customHighlights {
		if reaches(ranges) {
			return true
		}
	}
	return false
}

// selectsSoftLineBreak reports whether the selection covers the soft line
// break after textBox, whose selected text reaches its logical end (byte
// offset fragEnd in the transformed text of textNode, to which offsetMap
// maps the offsets of its text): Blink's
// LayoutSelectionStatus.line_break == kSelected, the
// `is_continuous && cursor.IsBeforeSoftLineBreak()` of
// LayoutSelection::ComputeSelectionStatus
// (core/editing/layout_selection.cc:695-760 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), with the
// ShouldTruncateOverflowingText exclusion of
// ExpandedSelectionRectForSoftLineBreakIfNeeded
// (core/layout/inline/inline_cursor.cc:38-54, same SHA).
//
// is_continuous is `start_in_block <= fragment end < end_in_block` in the
// block's text-content offsets, where the paint range ends in the last
// selected laid-out text (LayoutSelection::Commit). The selected text
// reaching the fragment's end gives the first half. louis14 has no
// text-content offset mapping (no Blink analog for this stand-in; LOU-974),
// so the second half is approximated from DOM order: on the block's last
// line, whose last leaf ends the block's text content (collapsed trailing
// white space is removed from it), the next rendered text after the line
// must be selected; on an earlier line the selection must end after
// (textNode, fragEnd).
//
// A text in a user-agent shadow tree, as an input button's label, is selected
// here when the selection ends after its host. Blink has no such case: it
// moves both ends of the selection to the flat tree, where that text is
// (CalcSelectionInFlatTree, layout_selection.cc:138-157, same SHA), and takes
// every text in between for a leaf, selectable or not
// (CalcSelectionRangeAndSetSelectionState, :898-918). The range here is on the
// DOM, which does not reach into the host (nodeLocalBoundary).
func (r *Renderer) selectsSoftLineBreak(textBox *layout.Box, textNode *html.Node, offsetMap *wtf.TextOffsetMap, fragEnd int) bool {
	line := containingLineBox(textBox)
	if line == nil || !isBeforeSoftLineBreak(textBox, line) || blockFlowShouldTruncateOverflowingText(line) {
		return false
	}
	rng := r.selectionRange
	if isLastLineInBlock(line) {
		block := line.Parent
		if block == nil || (block.Style != nil && block.Style.IsAtomicInlineDisplay()) {
			// IsLastLineInInlineBlock (inline_cursor.cc:351-365): Blink
			// never selects the break after an inline-block's last line.
			return false
		}
		for next := r.nextRenderedTextAfter(textNode); next != nil; next = r.nextRenderedTextAfter(next) {
			if !next.IsInUserAgentShadowRoot() {
				_, _, ok := selectionOverlapForTextNode(rng, next, 0, len(next.Text))
				return ok
			}
			_, beforeEnd, endExcluded := nodeLocalBoundary(rng.EndContainer, rng.EndOffset, next.OwnerShadowHost(), false)
			if beforeEnd || endExcluded {
				return beforeEnd
			}
			// The end is in other text: the text after the host decides.
		}
		return false
	}
	end, ok, excluded := nodeLocalBoundary(rng.EndContainer, rng.EndOffset, textNode, false)
	if ok && rng.EndContainer == textNode {
		return transformedTextOffset(offsetMap, end) > fragEnd
	}
	// The end boundary lies after textNode's subtree, or (an unrelated
	// container) is treated as such, as selectionOverlapForTextNode does.
	return !excluded
}

// nextRenderedTextAfter returns the first text node after n's subtree in
// flat tree order (LayoutSelection works on the flat tree: CalcSelectionInFlatTree,
// core/editing/layout_selection.cc:138-157 and :888-889 @ a9f50e52)
// that is laid out (its flat tree parent has a box) and is not all CSS
// document white space (space, tab, LF, FF, CR; not NBSP); nil if there is
// none. Starting from the line's last leaf, this finds whether any later
// selection leaf exists. Text is the only leaf considered: Blink's paint
// range can also end in a replaced element or <br> (CanBeSelectionLeaf),
// and walks through display:contents elements, a slot among them, which
// have no box here (LOU-974).
func (r *Renderer) nextRenderedTextAfter(n *html.Node) *html.Node {
	for parent := html.FlatTreeTraversalParent(n); parent != nil; n, parent = parent, html.FlatTreeTraversalParent(parent) {
		siblings := html.FlatTreeTraversalChildrenOf(parent)
		// A pseudo-element's node is not among them: every child of its
		// originating element is then searched, as before the flat tree.
		for _, sib := range siblings[slices.Index(siblings, n)+1:] {
			if t := r.firstRenderedText(sib); t != nil {
				return t
			}
		}
	}
	return nil
}

// firstRenderedText returns the first rendered text node in n's subtree in
// flat tree order, as nextRenderedTextAfter defines rendered.
func (r *Renderer) firstRenderedText(n *html.Node) *html.Node {
	if n.Type == html.TextNode {
		if _, laidOut := r.nodeBoxIndex[html.FlatTreeTraversalParent(n)]; laidOut && strings.Trim(n.Text, " \t\n\f\r") != "" {
			return n
		}
		return nil
	}
	if _, laidOut := r.nodeBoxIndex[n]; !laidOut && n.Type == html.ElementNode {
		return nil
	}
	for _, c := range html.FlatTreeTraversalChildrenOf(n) {
		if t := r.firstRenderedText(c); t != nil {
			return t
		}
	}
	return nil
}

// containingLineBox returns the line box textBox sits on: its nearest
// IsLineBox ancestor, through any inline boxes (InlineCursor::
// MoveToContainingLine).
func containingLineBox(textBox *layout.Box) *layout.Box {
	for b := textBox.Parent; b != nil; b = b.Parent {
		if b.IsLineBox {
			return b
		}
	}
	return nil
}

// textParentBox returns the box whose offset is the parent_offset of textBox's
// paint: the nearest inline box around it that has a box fragment on its line,
// or the line box. An inline box without one, a culled one, passes on its
// parent's (BoxFragmentPainter::PaintBoxItem, core/paint/
// box_fragment_painter.cc:2263-2287 @ feb46ee808abee961e9321277b70b55697d3f8ad).
// louis14 has no fragment of a box that only has a margin or padding, which
// Blink does not cull (inlineBoxPaintsOrContains). It returns nil for text that
// is on no line.
func textParentBox(textBox *layout.Box) *layout.Box {
	line := containingLineBox(textBox)
	if line == nil {
		return nil
	}
	// An inline box's fragment is before the items it holds.
	before := line.Children[:max(slices.Index(line.Children, textBox), 0)]
	for _, item := range slices.Backward(before) {
		if isInlineBoxFragment(item) && isInclusiveAncestor(item.Node, textBox.Node) {
			return item
		}
	}
	return line
}

// isBeforeSoftLineBreak mirrors InlineCursor::IsBeforeSoftLineBreak
// (core/layout/inline/inline_cursor.cc:367-392 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), less its last-line-of-an-
// inline-block exclusion (IsLastLineInInlineBlock, :351-365), which
// selectsSoftLineBreak checks: the text fragment must be its line's last
// logical leaf (MoveToLastLogicalLeaf,
// :1107-1120 — the last child at every level of an LTR line, the first of
// an RTL one, not descending into atomic inlines) with a resolved direction
// equal to the line's base direction, its block's direction.
//
// Blink ends a forced-break line with a line-break item, so its text is
// not the last leaf; the selected break item instead gets a space-width
// rect of its own (CurrentLocalSelectionRectForText, :527-535), painting
// the same band. Selection does not use the fragment louis14 has for the
// break (Box.FragmentItems), so widening the text stands in for it.
func isBeforeSoftLineBreak(textBox, line *layout.Box) bool {
	leaf := layout.LastLogicalLeaf(line.Children, line.IsRTLLine(), false)
	return leaf == textBox && runsInBaseDirection(textBox, line)
}

// runsInBaseDirection reports whether textBox's resolved direction is the
// base direction of line, its line box.
func runsInBaseDirection(textBox, line *layout.Box) bool {
	return line.IsRTLLine() == (layout.DirectionFromLevel(textBox.BidiLevel) == layout.DirectionRTL)
}

// isLastLineInBlock reports whether no line box follows line among its
// block's children (InlineCursor::IsLastLineInInlineBlock's sibling walk,
// which skips floats, out-of-flow boxes and list markers).
func isLastLineInBlock(line *layout.Box) bool {
	if line.Parent == nil {
		return true
	}
	siblings := line.Parent.Children
	for i := len(siblings) - 1; i >= 0 && siblings[i] != line; i-- {
		if siblings[i].IsLineBox {
			return false
		}
	}
	return true
}

// blockFlowShouldTruncateOverflowingText is LayoutBlockFlow::
// ShouldTruncateOverflowingText for line's block: the nearest ancestor with
// a LayoutInputNode (an anonymous block has none and defers to its parent,
// as LayoutInputNode.ShouldTruncateOverflowingText does).
func blockFlowShouldTruncateOverflowingText(line *layout.Box) bool {
	for b := line.Parent; b != nil; b = b.Parent {
		if b.LayoutNode != nil {
			return b.LayoutNode.ShouldTruncateOverflowingText()
		}
	}
	return false
}

// highlightSegmentsFromLayers splits text at every layer's span boundary
// and, for each resulting sub-segment, resolves the bottom-to-top active
// layer stack's colors (highlightLayerStackColors) — the general form of
// LOU-349's old 2-layer "selection sees through to target-text" carve-out,
// extended to however many layers (custom highlights + target-text +
// selection) are simultaneously active over that sub-segment.
func (r *Renderer) highlightSegmentsFromLayers(originating *html.Node, text string, layers []highlightLayer) []selectionSegment {
	boundarySet := map[int]bool{0: true, len(text): true}
	for _, layer := range layers {
		for _, span := range layer.spans {
			boundarySet[span.start] = true
			boundarySet[span.end] = true
		}
	}
	boundaries := make([]int, 0, len(boundarySet))
	for b := range boundarySet {
		boundaries = append(boundaries, b)
	}
	sort.Ints(boundaries)

	var segs []selectionSegment
	for i := 0; i+1 < len(boundaries); i++ {
		start, end := boundaries[i], boundaries[i+1]
		mid := start // any point strictly inside [start,end) identifies which spans cover it; start works since spans are half-open
		var active []highlightLayerName
		var activeIndex []int
		for li, layer := range layers {
			for _, span := range layer.spans {
				if mid >= span.start && mid < span.end {
					active = append(active, layer.id)
					activeIndex = append(activeIndex, li)
					break
				}
			}
		}
		if len(active) == 0 {
			segs = append(segs, selectionSegment{start: start, end: end})
			continue
		}
		part := r.highlightLayerStackColors(originating, active)
		for k := range part.layers {
			part.layers[k].index = activeIndex[k]
		}
		segs = append(segs, selectionSegment{start: start, end: end, highlightPartStyle: part})
	}
	return segs
}

// highlightLayerStackColors resolves how a part is painted given its
// bottom-to-top active layer stack (CSS Pseudo-4 §highlight-overlay-stack),
// as HighlightOverlay::ComputeParts does for one part
// (core/paint/highlight_overlay.cc:690-715 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): each layer's colors resolve
// against the layer below (HighlightStyleUtils::
// ResolveColorsFromPreviousLayer, core/highlight/highlight_style_utils.cc:
// 544-577), the part takes the topmost resolved color, and every layer
// keeps its own background, shadows and decoration.
//
// The base of the stack, the originating element, is a nil foreground, NOT
// the originating element's own resolved color: nil is drawText's "use
// this fragment's layer.CurrentColor" signal, which varies per fragment
// (active-selection-025.html's ::first-letter fragment and the rest of the
// text have two colors from the same originating <div>).
func (r *Renderer) highlightLayerStackColors(originating *html.Node, stack []highlightLayerName) highlightPartStyle {
	var part highlightPartStyle
	for _, id := range stack {
		style := r.resolveLayerPseudoStyle(originating, id)
		hc := resolveHighlightColors(style)
		if hc.foreground != nil && !isCurrentColorKeyword(style) {
			part.foreground = hc.foreground
		}
		layer := highlightPartLayer{id: id, background: hc.background}
		if hc.backgroundIsCurrentColor {
			// HighlightBackgroundColor → ResolveColor(current_layer_color):
			// currentColor is this layer's resolved current color, or the
			// originating element's color when no layer has one
			// (core/highlight/highlight_style_utils.cc:255-271, 341-381).
			layer.background = r.layerCurrentColor(originating, part.foreground)
		}
		if style != nil {
			// A highlight pseudo's applied decorations are its own alone
			// (StyleAdjuster::AdjustComputedStyle clears the base
			// decoration data for highlights, core/css/resolver/
			// style_adjuster.cc:1277-1284). Its color is the
			// layer's text-decoration-color, a currentcolor one being the
			// layer's color (HighlightStyleUtils::MaybeResolveColor,
			// core/highlight/highlight_style_utils.cc:300-313;
			// HighlightDecoration::highlight_override_color,
			// core/paint/highlight_overlay.cc:704-708), which with no
			// color set up to this layer is the fragment's originating
			// color, filled in by highlightPartDecorations.
			if td, ok := style.OwnTextDecorationContribution(); ok {
				if _, ok := style.GetTextDecorationColor(); !ok {
					if td.HasColor = part.foreground != nil; td.HasColor {
						td.Color = *part.foreground
					}
				}
				part.decorations = append(part.decorations, td)
			}
			// The layer's own text-shadow, a currentcolor shadow taking
			// the layer's current color
			// (HighlightTextShadow::current_color,
			// highlight_overlay.cc:712-714;
			// highlight-painting-currentcolor-004.html).
			if _, ok := style.Get("text-shadow"); ok {
				layer.textShadows = style.GetTextShadowWithCurrentColor(*r.layerCurrentColor(originating, part.foreground))
			}
		}
		part.layers = append(part.layers, layer)
	}
	return part
}

// layerCurrentColor returns a highlight layer's concrete current color: fg
// (the layer's resolved foreground, already falling through to the layers
// below) when set, else the originating element's own color. Unlike the
// deferred nil foreground (see highlightLayerStackColors' doc comment),
// colors baked into a layer — a currentColor text-shadow or
// background-color — cannot defer, and Blink's highlight-overlay-stack
// always has a concrete color at layer 0, the originating element
// (HighlightStyleUtils::ResolveColor falls back to
// originating_style.VisitedDependentColor(color),
// core/highlight/highlight_style_utils.cc:255-271 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) — not an arbitrary black
// default (CodeRabbit, LOU-354 PR #150).
func (r *Renderer) layerCurrentColor(originating *html.Node, fg *css.Color) *css.Color {
	if fg != nil {
		return fg
	}
	c := css.Color{R: 0, G: 0, B: 0, A: 1.0}
	if box, ok := r.nodeBoxIndex[originating]; ok && box.Style != nil {
		c = box.Style.VisitedDependentColor("color")
	}
	return &c
}

// resolveLayerPseudoStyle resolves one highlightLayerName's
// ComputePseudoElementStyle, dispatching to the right per-kind cache
// (resolveSelectionPseudoStyle / resolveTargetTextPseudoStyle /
// resolveCustomHighlightPseudoStyle).
func (r *Renderer) resolveLayerPseudoStyle(originating *html.Node, id highlightLayerName) *css.Style {
	switch id.kind {
	case "selection":
		return r.resolveSelectionPseudoStyle(originating)
	case "target-text":
		return r.resolveTargetTextPseudoStyle(originating)
	case "custom":
		return r.resolveCustomHighlightPseudoStyle(originating, id.name)
	}
	return nil
}

// isCurrentColorKeyword reports whether style's "color" property is
// literally the unresolved "currentColor" keyword (case-insensitive, per
// CSS Color 4 §4.4 keyword matching) — ComputePseudoElementStyle (unlike
// ComputeStyle's main cascade) does not resolve `color: currentColor` to a
// concrete value for pseudo-element styles, so this string check is the
// only way to detect the keyword was used (css.ParseColor("currentColor")
// simply fails to parse, indistinguishable from any other invalid value,
// which is why this checks the raw string rather than relying on a failed
// parse as the signal).
func isCurrentColorKeyword(style *css.Style) bool {
	cv, ok := style.Get("color")
	return ok && strings.EqualFold(cv, "currentColor")
}

// selectionRectCrossAxis returns the ::selection background rect's
// cross-axis (origin, extent) for a text fragment box: the fragment's
// rect united with its containing line box's in the block direction, min of
// the tops and max of the bottoms (InlineCursor::
// CurrentLocalSelectionRectForText → ExpandSelectionRectToLineHeight,
// core/layout/inline/inline_cursor.cc:520-546 and :57-79 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; painted by
// SelectionPaintState::ComputeSelectionRectIfNeeded,
// core/paint/highlight_painter.cc:317-324, same SHA). The cross axis is
// Y/Height for horizontal text and X/Width for vertical text.
func selectionRectCrossAxis(textBox *layout.Box, vertical bool) (origin, extent float64) {
	origin, extent = crossAxisOriginExtent(textBox, vertical)
	line := textBox.Parent
	if line == nil || !line.IsLineBox {
		return origin, extent
	}
	lineOrigin, lineExtent := crossAxisOriginExtent(line, vertical)
	start := min(origin, lineOrigin)
	return start, max(origin+extent, lineOrigin+lineExtent) - start
}

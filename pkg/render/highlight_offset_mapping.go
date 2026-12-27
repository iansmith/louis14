package render

import (
	"cmp"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"louis14/pkg/html"
	"louis14/pkg/layout"
	"louis14/pkg/wtf"
)

// highlightOffsetMapping leads from the offsets of a DOM text node, which the
// highlight ranges are in, to its text fragments. It stands in for Blink's
// OffsetMapping (core/layout/inline/offset_mapping.h:27-44 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), through which
// MarkerRangeMappingContext::GetTextContentOffsets
// (core/paint/marker_range_mapping_context.cc:74-91, same SHA) takes a
// marker's range to the text content that FragmentItem::TextOffset
// (core/layout/inline/fragment_item.h:448, same SHA) is in.
//
// louis14's layout keeps no such mapping, so this one is made from what the
// fragments show: their texts, one after the other in logical order, are the
// shown text that offsetMap leads to. White space that no fragment shows, a
// preserved line break or a collapsed space, maps to nothing there, as a unit
// of type kCollapsed does.
type highlightOffsetMapping struct {
	node      *html.Node
	offsetMap *wtf.TextOffsetMap
	// The fragments of each text node that node was laid out as, in logical
	// order.
	fragments map[*html.Node][]shownFragment
}

// shownFragment is a text fragment's box and where its text starts in the
// shown text of its DOM text node.
type shownFragment struct {
	box   *layout.Box
	start int
}

// fragmentStart returns where the text of box, a fragment of the node, starts
// in the shown text. A copy that text-overflow cut starts inside the fragment
// it is a copy of.
func (m *highlightOffsetMapping) fragmentStart(box *layout.Box) int {
	fragments := m.fragments[box.TextNode]
	i := sort.Search(len(fragments), func(i int) bool { return box.TextOffset.Start < fragments[i].box.TextOffset.End })
	if i == len(fragments) {
		return 0
	}
	return fragments[i].start + fragments[i].box.ShownTextOffset(box.TextOffset.Start)
}

// endsInUnshownSpace reports whether the character of the node's text that
// ends at offset is white space that no fragment shows.
func (m *highlightOffsetMapping) endsInUnshownSpace(offset int) bool {
	return offset > 0 && strings.IndexByte(documentWhiteSpace, m.node.Text[offset-1]) >= 0 &&
		transformedTextOffset(m.offsetMap, offset-1) == transformedTextOffset(m.offsetMap, offset)
}

// highlightTexts has the text nodes of a box tree by their parents, in the
// order of their first fragments, the fragments of each, and the mappings made
// of them so far.
type highlightTexts struct {
	children  map[*html.Node][]*html.Node
	fragments map[*html.Node][]*layout.Box
	// Where in each text node, as laid out, the last line break that it was
	// preserved with ends.
	lineBreakEnds map[*html.Node]int
	mappings      map[*html.Node]*highlightOffsetMapping
}

// newHighlightTexts returns the highlightTexts of the box tree under root.
func newHighlightTexts(root *layout.Box) *highlightTexts {
	h := &highlightTexts{
		children:      map[*html.Node][]*html.Node{},
		fragments:     map[*html.Node][]*layout.Box{},
		lineBreakEnds: map[*html.Node]int{},
		mappings:      map[*html.Node]*highlightOffsetMapping{},
	}
	var walk func(*layout.Box)
	walk = func(b *layout.Box) {
		if t := b.TextNode; t != nil && b.Text != "" {
			if h.fragments[t] == nil {
				h.children[t.Parent] = append(h.children[t.Parent], t)
			}
			h.fragments[t] = append(h.fragments[t], b)
		}
		for _, item := range b.FragmentItems() {
			if t := item.TextNode; t != nil && item.IsLineBreak {
				h.lineBreakEnds[t] = max(h.lineBreakEnds[t], item.TextOffset.End)
			}
			walk(item)
		}
	}
	walk(root)
	return h
}

// isInDOM reports whether t is a node of the DOM, not one that layout made.
func isInDOM(t *html.Node) bool {
	return t.IndexInParent() >= 0
}

// highlightOffsetMappingOf returns the mapping of the DOM text node that t, a
// text node laid out in box's tree, is or is a part of; nil if t is generated
// content, which the DOM's ranges do not reach.
func (r *Renderer) highlightOffsetMappingOf(box *layout.Box, t *html.Node) *highlightOffsetMapping {
	root := box
	for root.Parent != nil {
		root = root.Parent
	}
	h := r.highlightTexts[root]
	if h == nil {
		h = newHighlightTexts(root)
		if r.highlightTexts == nil {
			r.highlightTexts = map[*layout.Box]*highlightTexts{}
		}
		r.highlightTexts[root] = h
	}
	mapping, made := h.mappings[t]
	if made {
		return mapping
	}
	node, parts := t, []*html.Node{t}
	if !isInDOM(t) {
		node, parts = h.firstLetterParts(t.Parent)
	}
	if slices.Contains(parts, t) {
		mapping = h.newMapping(layoutViewOf(box), node, parts)
		for _, part := range parts {
			h.mappings[part] = mapping
		}
	}
	h.mappings[t] = mapping
	return mapping
}

// firstLetterParts returns the DOM text node, a child of parent, that layout
// split for a ::first-letter, and those of the text nodes it made of it that
// have fragments, in order: the space before the letter, the letter and the
// rest. Their parent is parent, whose children they are not.
//
// Layout does not say which of them is the letter: it is the shortest that the
// DOM's text starts with, but for white space, and that leaves the text of
// another or only white space.
func (h *highlightTexts) firstLetterParts(parent *html.Node) (node *html.Node, parts []*html.Node) {
	if parent == nil {
		return nil, nil
	}
	var made []*html.Node
	for _, t := range h.children[parent] {
		if !isInDOM(t) {
			made = append(made, t)
		}
	}
	withText := func(text string, not *html.Node) *html.Node {
		for _, t := range made {
			if t != not && t.Text == text {
				return t
			}
		}
		return nil
	}
	for _, child := range parent.Children {
		if child.Type != html.TextNode || h.fragments[child] != nil {
			continue
		}
		var before, letter, after *html.Node
		for _, t := range made {
			source := child.Text
			if t.RawText != "" {
				source = child.RawText
			}
			text := strings.TrimLeft(source, documentWhiteSpace)
			rest, found := strings.CutPrefix(text, t.Text)
			if !found || letter != nil && len(letter.Text) <= len(t.Text) {
				continue
			}
			restNode := withText(rest, t)
			if restNode == nil && strings.Trim(rest, documentWhiteSpace) != "" {
				continue
			}
			before, letter, after = withText(source[:len(source)-len(text)], t), t, restNode
		}
		if letter != nil {
			return child, slices.DeleteFunc([]*html.Node{before, letter, after}, func(t *html.Node) bool { return t == nil })
		}
	}
	return nil, nil
}

// newMapping returns the mapping of node, a DOM text node laid out in the
// document of view as the text nodes parts, itself or what a ::first-letter
// made of it.
func (h *highlightTexts) newMapping(view *layout.LayoutView, node *html.Node, parts []*html.Node) *highlightOffsetMapping {
	m := &highlightOffsetMapping{node: node, fragments: map[*html.Node][]shownFragment{}}
	var shown strings.Builder
	// How much of the text as laid out no fragment shows before the offset
	// that is the key in the shown text.
	unshown := map[int]int{}
	for _, part := range parts {
		boxes := slices.SortedStableFunc(slices.Values(h.fragments[part]), func(a, b *layout.Box) int {
			return cmp.Or(cmp.Compare(a.TextOffset.Start, b.TextOffset.Start), cmp.Compare(b.TextOffset.End, a.TextOffset.End))
		})
		end := 0
		for _, box := range boxes {
			if box.TextOffset.Start < end {
				// A copy of a fragment, cut by text-overflow.
				continue
			}
			unshown[shown.Len()] += box.TextOffset.Start - end
			end = box.TextOffset.End
			m.fragments[part] = append(m.fragments[part], shownFragment{box: box, start: shown.Len()})
			shown.WriteString(box.Text)
		}
		unshown[shown.Len()] += max(0, h.lineBreakEnds[part]-end)
	}
	m.offsetMap = mapToShownText(node.Text, partsOffsetMap(view, node, parts), shown.String(), unshown)
	return m
}

// partsOffsetMap is textOffsetMap for the text of node, laid out as the text
// nodes parts, each of which has a map of its own.
func partsOffsetMap(view *layout.LayoutView, node *html.Node, parts []*html.Node) *wtf.TextOffsetMap {
	if parts[0] == node {
		return textOffsetMap(view, node)
	}
	var offsetMap wtf.TextOffsetMap
	source, target := 0, 0
	for _, part := range parts {
		// A part whose white space the parser kept is not found where the DOM's
		// text has it collapsed (LOU-974).
		at := strings.Index(node.Text[source:], part.Text)
		if at < 0 {
			break
		}
		source, target = source+at, target+at
		partMap := textOffsetMap(view, part)
		for _, e := range partMap.Entries() {
			offsetMap.Append(source+e.Source, target+e.Target)
		}
		source, target = source+len(part.Text), target+partMap.MapOffset(len(part.Text))
	}
	return &offsetMap
}

// documentWhiteSpace is the characters white-space can collapse.
const documentWhiteSpace = " \t\n\f\r"

// bidiControls is the bidirectional formatting characters that layout takes out
// of the text (layout.StripBidiControls).
const bidiControls = "\u202a\u202b\u202c\u202d\u202e\u2066\u2067\u2068\u2069"

// withoutCharacters returns offsetMap, a map from the offsets of s, with each
// of the characters chars in s mapped to nothing.
func withoutCharacters(s string, offsetMap *wtf.TextOffsetMap, chars string) *wtf.TextOffsetMap {
	if !strings.ContainsAny(s, chars) {
		return offsetMap
	}
	var without wtf.TextOffsetMap
	entries, removed := offsetMap.Entries(), 0
	for at, c := range s {
		if !strings.ContainsRune(chars, c) {
			continue
		}
		entries = appendEntries(&without, entries, at, -removed)
		// The piece that ends past the character ends where it starts.
		end := at + utf8.RuneLen(c)
		without.Append(end, offsetMap.MapOffset(at)-removed)
		removed += end - at
	}
	appendEntries(&without, entries, len(s), -removed)
	return &without
}

// appendEntries appends to offsetMap the entries up to source, their targets
// moved by shift, and returns the others.
func appendEntries(offsetMap *wtf.TextOffsetMap, entries []wtf.TextOffsetMapEntry, source, shift int) []wtf.TextOffsetMapEntry {
	for ; len(entries) > 0 && entries[0].Source <= source; entries = entries[1:] {
		offsetMap.Append(entries[0].Source, entries[0].Target+shift)
	}
	return entries
}

// mapToShownText returns the map from the offsets of domText to those of
// shown, what its fragments show. It is given transformed, the textOffsetMap of
// domText, which knows neither of white space nor of bidi controls, and
// unshown, how much of the text as laid out is missing at an offset of shown.
//
// What is neither is all shown. A run of white space, with bidi controls in it
// or not, is shown whole, or without the line breaks it was preserved with, or
// it was collapsed: then its first characters are those shown, as the first of
// collapsed spaces is the one Blink keeps. The DOM's text can also have less
// white space than was laid out, where the parser collapsed it (LOU-974). The
// ranges on it are likely meant for the text as it was written, so from there
// on the offsets are taken for those of the shown text, but for the text's end.
func mapToShownText(domText string, transformed *wtf.TextOffsetMap, shown string, unshown map[int]int) *wtf.TextOffsetMap {
	const spaceAndControls = documentWhiteSpace + bidiControls
	transformed = withoutCharacters(domText, transformed, bidiControls)
	// laidOutSize is the size as laid out of the byte of domText at an offset.
	laidOutSize := func(at int) int {
		return transformedTextOffset(transformed, at+1) - transformedTextOffset(transformed, at)
	}
	var offsetMap wtf.TextOffsetMap
	// shift is what to add to an offset of the transformed text.
	entries, shift := transformed.Entries(), 0
	for end := 0; ; {
		word := strings.IndexAny(domText[end:], spaceAndControls)
		if word < 0 {
			break
		}
		start := end + word
		entries = appendEntries(&offsetMap, entries, start, shift)
		end = len(domText) - len(strings.TrimLeft(domText[start:], spaceAndControls))
		laidOut := transformed.MapOffset(end) - transformed.MapOffset(start)
		// text-transform: full-width makes U+3000 of preserved spaces, not of
		// the other characters.
		fullWidth := false
		for at := start; at < end && !fullWidth && !transformed.IsEmpty(); at++ {
			fullWidth = laidOutSize(at) == len("\u3000")
		}
		shownSpace := documentWhiteSpace
		if fullWidth {
			shownSpace += "\u3000"
		}
		shownStart := transformed.MapOffset(start) + shift
		after := shown[min(shownStart, len(shown)):]
		length := len(after) - len(strings.TrimLeft(after, shownSpace))
		// The text's own U+3000 is not of the run, which ends before it. Where
		// more was laid out than domText has, laidOut can be inside a character.
		endsBeforeFullWidth := fullWidth && strings.HasPrefix(domText[end:], "\u3000")
		missing := 0
		for at := 0; at <= length; at++ {
			missing += unshown[shownStart+at]
			if endsBeforeFullWidth && at+missing >= laidOut && characterStart(after, at) == at {
				length = at
				break
			}
		}
		switch {
		case laidOut == length && missing == 0:
			entries = appendEntries(&offsetMap, entries, end, shift)
		case laidOut == length+missing:
			// before is how much of what is not shown at at is still to come.
			at, before := shownStart, unshown[shownStart]
			runShift := shownStart - start
			for source := start + 1; source <= end; source++ {
				size := laidOutSize(source - 1)
				if size <= before {
					before -= size
				} else {
					at += size
					before = unshown[at]
				}
				if at-source != runShift {
					runShift = at - source
					offsetMap.Append(source, at)
				}
			}
		case length > laidOut:
			appendEntries(&offsetMap, entries, len(domText)-1, shift)
			offsetMap.Append(len(domText), len(shown))
			return &offsetMap
		default:
			offsetMap.Append(end, shownStart+length)
		}
		shift += length - laidOut
		for len(entries) > 0 && entries[0].Source <= end {
			entries = entries[1:]
		}
	}
	appendEntries(&offsetMap, entries, len(domText), shift)
	return &offsetMap
}

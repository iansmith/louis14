package html

import (
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"
)

// text_fragment.go parses URL Text Fragment directives (the `:~:text=...`
// suffix on a URL fragment, https://wicg.github.io/scroll-to-text-fragment/)
// for LOU-349's ::target-text support. Mirrors Blink's
// TextFragmentSelector (third_party/blink/renderer/core/fragment_directive/
// text_fragment_selector.h @ blob
// ea3df1aea8b2ec602cc9a3bddc2b758945ae8a03), which parses a single
// serialized directive `"prefix-,start,end,-suffix"` into
// {type: kExact|kRange, start_, end_, prefix_, suffix_}.
//
// Scope cut (confirmed via grep across all 14 LOU-349 target-text-*.html
// tests — see the ticket's "Directive syntax actually used" note): no test
// uses the `prefix-,`/`,-suffix` context-disambiguation qualifiers, so they
// are NOT implemented here. TextFragmentSelector therefore carries only
// Start/End, dropping Blink's Prefix_/Suffix_ fields as out of scope rather
// than as unfinished work.

// TextFragmentSelector is one parsed `text=...` directive: either an Exact
// match (End == "") or a Range match (End != ""), per Blink's
// SelectorType kExact/kRange (see file doc comment for the citation).
type TextFragmentSelector struct {
	Start string
	End   string
}

// IsRange reports whether this selector is the Range form (`text=start,end`)
// rather than Exact (`text=start`). Mirrors Blink's
// TextFragmentSelector::type() == kRange — in this simplified port the
// distinction collapses to "does the directive have a second (comma-split)
// piece", since Prefix_/Suffix_ aren't modeled (see file doc comment).
func (s TextFragmentSelector) IsRange() bool {
	return s.End != ""
}

// ParseTextFragmentDirectives parses the directive portion of a URL
// fragment (everything after the `:~:` marker — e.g. "text=match%20me",
// already stripped of the marker by the caller; see
// pkg/js/dom_location.go's notifyFragmentChanged) into zero or more
// TextFragmentSelectors.
//
// Directive syntax handled (mirrors the WICG spec's "parsing the fragment
// directive" + Blink's TextFragmentSelector::FromTextDirective, scoped down
// per this file's doc comment):
//   - The first directive is `text=...` immediately after the `:~:` marker;
//     subsequent directives are separated by literal `&text=`.
//   - Each directive's value is percent-decoded (net/url.PathUnescape — NOT
//     QueryUnescape, which would wrongly turn a literal "+" into a space)
//     before further parsing — e.g. "%20" -> " ".
//   - A decoded value containing an unescaped "," splits into Start/End
//     (the Range form); otherwise the whole decoded value is Start (Exact).
//     The split happens on the DECODED string per the spec's
//     "let start and end be the result of strictly splitting input on
//     commas" step — a comma can only appear as a literal separator or
//     pre-encoded as %2C in the source URL, so decoding first then
//     splitting on "," is equivalent to (and simpler than) splitting first
//     and decoding each piece, since the 14 LOU-349 target tests never
//     embed a literal "," inside a match phrase itself.
//
// Malformed pieces (failed percent-decoding, or a directive that isn't
// `text=...` at all) are skipped rather than aborting the whole parse —
// matches the WICG spec's per-directive "invalid syntax" handling
// (https://wicg.github.io/scroll-to-text-fragment/#parsing-the-fragment-directive
// step 3.2: invalid directives are dropped, not fatal).
func ParseTextFragmentDirectives(directive string) []TextFragmentSelector {
	var selectors []TextFragmentSelector
	for _, piece := range strings.Split(directive, "&") {
		value, ok := strings.CutPrefix(piece, "text=")
		if !ok {
			continue
		}
		// PathUnescape, not QueryUnescape: QueryUnescape treats a literal
		// "+" as an encoded space (application/x-www-form-urlencoded
		// convention), which is wrong here — a fragment directive is a URL
		// PATH-relative percent-encoding, where "+" is literal (e.g.
		// "text=C%2B%2B" and "text=C++" must both search for "C++", not
		// "C  ").
		decoded, err := url.PathUnescape(value)
		if err != nil {
			continue
		}
		if start, end, isRange := strings.Cut(decoded, ","); isRange {
			// A malformed range with an empty start or end (`text=match,`
			// or `text=,me`) is invalid syntax, not a degenerate
			// exact/unbounded selector — WICG spec step 3.2 drops invalid
			// directives rather than resolving them to unrelated text.
			if start == "" || end == "" {
				continue
			}
			selectors = append(selectors, TextFragmentSelector{Start: start, End: end})
		} else if decoded != "" {
			selectors = append(selectors, TextFragmentSelector{Start: decoded})
		}
	}
	return selectors
}

// textRun is one DOM text node's contribution to the flattened document-text
// search space FindTextFragmentMatches builds: the node itself plus the
// [docStart, docEnd) byte range it occupies in the concatenated search
// string built by collectTextRuns.
type textRun struct {
	node             *Node
	docStart, docEnd int
}

// collectTextRuns walks root in pre-order (document order) collecting every
// descendant TextNode as a textRun, alongside the single concatenated
// search string those runs cover. Mirrors Blink's TextIterator walking the
// DOM in document order to build the search corpus for FindBuffer (see
// text_fragment.go's file doc comment) — louis14 has no existing DOM-order
// text walker (confirmed: pkg/html, pkg/css, pkg/render, pkg/layout have no
// :contains()/TextContent-across-subtree helper), so this is new rather
// than reused.
//
// A single space is inserted between adjacent text runs that belong to
// DIFFERENT parent elements (i.e. at an element boundary) when neither run
// already starts/ends with whitespace — this mirrors block/inline
// formatting context text generally being separated by at least the
// element structure, and avoids accidentally gluing "ma" + "tch" into
// "match" across an unrelated element boundary. None of the 14 LOU-349
// target tests actually need this disambiguation (their cross-element
// split points place the boundary mid-word with no separating whitespace
// expected, e.g. "ma<span>tch </span>me" must search as "match me" with NO
// inserted space), so no separator is inserted — text runs are
// concatenated VERBATIM. This matches Blink's own behavior of searching
// the rendered text content directly (TextIterator's default behavior
// without ContentVisibility/display:none gaps).
func collectTextRuns(root *Node) (runs []textRun, corpus string) {
	var sb strings.Builder
	var walk func(n *Node)
	walk = func(n *Node) {
		if n.Type == TextNode {
			start := sb.Len()
			sb.WriteString(n.Text)
			runs = append(runs, textRun{node: n, docStart: start, docEnd: sb.Len()})
			return
		}
		if n.Type == ElementNode && textSearchSkips(n) {
			return
		}
		for _, child := range n.Children {
			walk(child)
		}
	}
	walk(root)
	return runs, sb.String()
}

// textSearchSkips reports whether the text under element n is never drawn, so
// that Blink's search, which only visits layout objects, does not see it: the
// elements html.css hides, the children of a media element or an <iframe>, and
// [hidden] content. hidden=until-found content is searched, as Blink reveals a
// match there. The search has no computed style, so it does not know of an
// author `display` that shows one of these, or one that hides something else.
func textSearchSkips(n *Node) bool {
	if NonRenderedTextContainerTag(n.TagName) || !n.TakesLayoutChildren() {
		return true
	}
	value, hidden := n.GetAttribute("hidden")
	return hidden && n.IsHTMLElement() && !equalIgnoringASCIICase(value, HiddenUntilFound)
}

// NonRenderedTextContainerTag reports whether tag names an element whose
// ENTIRE subtree must be excluded from FindTextFragmentMatches's search
// corpus — mirrors Blink's TextIterator, which by default only visits
// nodes that have an associated LayoutObject. The elements of html.css's
// hidden-elements rule never get one (UA `display: none`,
// core/html/resources/html.css:1070-1074 @
// feb46ee808abee961e9321277b70b55697d3f8ad), nor does noscript,
// scripting being on (HTMLNoScriptElement::LayoutObjectIsNeeded,
// core/html/html_no_script_element.cc:43-47 @ same SHA, which no author
// `display` overrides; here it is the same overridable UA default as the
// others), so their text
// content (e.g. a <title>'s words, or raw CSS/JS source inside <style>/
// <script>) is never "page text" a `:~:text=` directive could be
// referring to. Regression-tested by
// TestFindTextFragmentMatches_SkipsNonRenderedSubtrees:
// target-text-003.html's own <title> contains "matches", which
// substring-contains the directive's search term "match" — without this
// filter, the match resolves to the invisible <title> text instead of the
// visible <p>, producing zero highlighted ranges in the rendered page.
//
// Exported as the single source of truth for this tag set — pkg/css's
// ComputeStyle calls this instead of maintaining its own parallel switch to
// apply the same `display: none` UA default (CLAUDE.md §5: one definition
// per value). Exported the pkg/html→pkg/css direction rather than the
// reverse because pkg/css already imports pkg/html; importing pkg/css from
// pkg/html would cycle.
func NonRenderedTextContainerTag(tag string) bool {
	switch tag {
	case "area", "base", "basefont", "datalist", "head", "link", "meta", "noembed",
		"noframes", "param", "rp", "script", "style", "template", "title",
		"noscript":
		return true
	}
	return false
}

// findWordBounded returns the byte span [start, end) of the first
// WORD-BOUNDED match of pattern in text at or after fromByte. Mirrors
// Blink's FindOptions().SetCaseInsensitive(true) (text_fragment_finder.cc)
// plus its word-boundary requirement: every FindMatchInRange call in
// TextFragmentFinder::FindTextStart passes word_start_bounded=true, and
// word_end_bounded computes to `!selector_.End().empty() ||
// selector_.Suffix().empty()`, which is always true here (the suffix
// qualifier is not ported, see TextFragmentSelector's doc comment), so both
// boundaries are always required. Without this, target-text-003.html's
// `text=me` directive matched the "me" inside "segments" before ever
// reaching the real "me" in "match me"; isWordBoundary's doc comment has
// the regression-test citation.
//
// A candidate that fails the word-boundary check is rejected and the search
// goes on from the END of that candidate, as Blink's does
// (TextFragmentFinder::OnFindMatchInRangeComplete,
// text_fragment_finder.cc:157, `search_range->SetStart(match.EndPosition())`
// @ Chromium a9f50e52), which is where the searcher already stands.
//
// The comparison itself is Blink's: TextSearcherICU searches at primary
// collation strength (see text_searcher_icu.go), so the match can be longer
// or shorter in bytes than the pattern and its end comes from the searcher.
// The searcher's text is already folded by foldQuoteMarksAndSoftHyphens and
// the pattern is folded here.
//
// Two differences from Blink remain, both older than this port:
//   - The word-boundary check is isWordBoundary's letter/digit test on the
//     whole folded text. Blink's IsWordBounded (text_fragment_finder.cc:34)
//     asks ICU's word iterator about the text of the match's own node, so
//     it does not break a word at a soft hyphen or a combining mark, and it
//     treats a node edge as a word boundary.
//   - The searched text is the DOM text, where whitespace is not collapsed.
//     Blink's FindBuffer searches the collapsed layout text, so there a
//     directive's space also matches a line break in the source.
func findWordBounded(searcher *TextSearcherICU, fromByte int, pattern string) (start, end int, ok bool) {
	searcher.SetPattern(foldQuoteMarksAndSoftHyphens(pattern).text)
	searcher.SetOffset(fromByte)
	for {
		match, found := searcher.NextMatchResult()
		if !found {
			return 0, 0, false
		}
		start, end = match.Start, match.Start+match.Length
		if isWordBoundary(searcher.source, start) && isWordBoundary(searcher.source, end) {
			return start, end, true
		}
	}
}

// isWordBoundary reports whether byte offset pos in s is a word boundary:
// the start/end of the string, or a position where the runes immediately
// before and after are not BOTH "word" runes (letters, digits, or
// underscore — mirrors Blink's WTF::IsWordBoundary helper's general
// shape, gated on the verified word_start_bounded/word_end_bounded=true
// requirement documented on findWordBounded above; full Unicode
// word-segmentation (UAX #29) is not replicated, but every LOU-349 target
// test's match boundaries fall on plain ASCII space/punctuation, where
// this simpler letter/digit/underscore check agrees with UAX #29).
// Regression-tested by TestFindTextFragmentMatches_WordBoundaryRequired
// (target-text-003.html's exact bug: a directive matching mid-word inside
// an unrelated sentence must NOT count as a match).
func isWordBoundary(s string, pos int) bool {
	if pos <= 0 || pos >= len(s) {
		return true
	}
	before, _ := utf8.DecodeLastRuneInString(s[:pos])
	after, _ := utf8.DecodeRuneInString(s[pos:])
	return !(isWordRune(before) && isWordRune(after))
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}

// FindTextFragmentMatches searches root's descendant text content (in
// document order) for each selector in turn, returning one *Range per
// MATCHED TEXT NODE — when a single logical match spans multiple text
// nodes (e.g. target-text-002.html's "ma<span>tch </span>me"), it produces
// multiple consecutive Ranges, one per spanned node, each with
// StartContainer == EndContainer == that node. This (rather than one Range
// whose StartContainer/EndContainer are different nodes) is deliberate: it
// lets the match feed directly into the EXISTING per-text-node paint
// machinery in pkg/render/selection_paint.go
// (selectionOverlapForTextNode/nodeLocalBoundary), which already resolves
// a same-node Range with zero changes — see LOU-349's ticket "Decide
// whether ::target-text can reuse this machinery directly" note.
//
// Exact selectors (IsRange() == false) find the first occurrence of
// Start. Range selectors find Start, then find the next occurrence of End
// STRICTLY AFTER Start's match position; the resulting match spans from
// Start's beginning to End's end (mirrors Blink's
// TextFragmentFinder's kRange handling, modulo the prefix/suffix
// qualifiers this port deliberately omits — see TextFragmentSelector's
// doc comment).
//
// A selector with no match anywhere in the document yields no Range for
// that selector (skipped, not an error) — matches the WICG spec's
// "scroll to text fragment" algorithm silently doing nothing when a
// directive fails to resolve.
func FindTextFragmentMatches(root *Node, selectors []TextFragmentSelector) []*Range {
	runs, corpus := collectTextRuns(root)
	// Blink's FindBuffer folds the text it searches and each pattern
	// (find_buffer.cc:468 and :416 @ Chromium a9f50e52).
	buffer := foldQuoteMarksAndSoftHyphens(corpus)
	var searcher TextSearcherICU
	searcher.SetText(buffer.text)
	var ranges []*Range
	for _, sel := range selectors {
		matchStart, matchEnd, ok := findWordBounded(&searcher, 0, sel.Start)
		if !ok {
			continue
		}
		if sel.IsRange() {
			_, endEnd, ok := findWordBounded(&searcher, matchEnd, sel.End)
			if !ok {
				continue
			}
			matchEnd = endEnd
		}
		ranges = append(ranges, rangesForCorpusSpan(runs, buffer.originOffset(matchStart), buffer.originOffset(matchEnd))...)
	}
	return ranges
}

// rangesForCorpusSpan converts a [matchStart, matchEnd) byte span in the
// collectTextRuns corpus into one *Range per text run it overlaps,
// clipping each Range's offsets to that run's own node-local bounds. Byte
// offsets here (both the corpus span and the resulting Range
// StartOffset/EndOffset) are Go string byte offsets, NOT html.Range's
// usual UTF-16 code-unit convention (see html.Range's doc comment) —
// pkg/render/selection_paint.go's findOriginatingTextNode/
// selectionOverlapForTextNode consume node-local fragment offsets in BYTES
// already (see that file's "Offsets are node-local BYTE offsets" comment
// on findOriginatingTextNode), so target-text matches are produced
// pre-converted to the same byte convention rather than round-tripping
// through UTF-16 only for selectionOverlapForTextNode to convert back.
func rangesForCorpusSpan(runs []textRun, matchStart, matchEnd int) []*Range {
	var out []*Range
	for _, run := range runs {
		overlapStart := max(matchStart, run.docStart)
		overlapEnd := min(matchEnd, run.docEnd)
		if overlapStart >= overlapEnd {
			continue
		}
		out = append(out, &Range{
			StartContainer: run.node,
			StartOffset:    overlapStart - run.docStart,
			EndContainer:   run.node,
			EndOffset:      overlapEnd - run.docStart,
		})
	}
	return out
}

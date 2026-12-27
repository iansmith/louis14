package html

import (
	"reflect"
	"testing"
)

// TestParseTextFragmentDirectives covers exactly the 3 directive shapes used
// by LOU-349's 14 target-text-*.html tests (confirmed via grep — see
// text_fragment.go's file doc comment for the full scope note: no
// prefix-/-suffix qualifiers anywhere in the target set).
func TestParseTextFragmentDirectives(t *testing.T) {
	cases := []struct {
		name      string
		directive string
		want      []TextFragmentSelector
	}{
		{
			name:      "single exact phrase, URL-encoded",
			directive: "text=match%20me",
			want: []TextFragmentSelector{
				{Start: "match me"},
			},
		},
		{
			name:      "two independent exact directives",
			directive: "text=match&text=me",
			want: []TextFragmentSelector{
				{Start: "match"},
				{Start: "me"},
			},
		},
		{
			name:      "range directive plus a second exact directive",
			directive: "text=match,me&text=me%20and%20me",
			want: []TextFragmentSelector{
				{Start: "match", End: "me"},
				{Start: "me and me"},
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ParseTextFragmentDirectives(tc.directive)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("ParseTextFragmentDirectives(%q) = %+v, want %+v", tc.directive, got, tc.want)
			}
		})
	}
}

// TestTextFragmentSelectorIsRange asserts the Range-vs-Exact type
// distinction (mirrors Blink's TextFragmentSelector::SelectorType kExact
// vs kRange — see text_fragment.go's Blink citation) is purely "does this
// selector have an End": kRange when populated, kExact when empty.
func TestTextFragmentSelectorIsRange(t *testing.T) {
	exact := TextFragmentSelector{Start: "match"}
	if exact.IsRange() {
		t.Error("exact selector (no End) reported IsRange() = true")
	}
	rng := TextFragmentSelector{Start: "match", End: "me"}
	if !rng.IsRange() {
		t.Error("range selector (End set) reported IsRange() = false")
	}
}

// buildPara builds a <p> element with the given text-node children's
// content, wiring Parent pointers — mirrors the html.Parse output shape
// FindTextFragmentMatches walks.
func buildPara(texts ...string) *Node {
	p := &Node{Type: ElementNode, TagName: "p"}
	for _, txt := range texts {
		tn := &Node{Type: TextNode, Text: txt, Parent: p}
		p.Children = append(p.Children, tn)
	}
	return p
}

// TestFindTextFragmentMatches_SingleExact covers target-text-001.html's
// shape: one exact selector matching a single whole text node.
func TestFindTextFragmentMatches_SingleExact(t *testing.T) {
	p := buildPara("match me")
	matches := FindTextFragmentMatches(p, []TextFragmentSelector{{Start: "match me"}})
	if len(matches) != 1 {
		t.Fatalf("got %d matches, want 1", len(matches))
	}
	rng := matches[0]
	if rng.StartContainer != p.Children[0] || rng.StartOffset != 0 {
		t.Errorf("start = (%v, %d), want (text node, 0)", rng.StartContainer, rng.StartOffset)
	}
	if rng.EndContainer != p.Children[0] || rng.EndOffset != len("match me") {
		t.Errorf("end = (%v, %d), want (text node, %d)", rng.EndContainer, rng.EndOffset, len("match me"))
	}
}

// TestFindTextFragmentMatches_CaseInsensitive covers Blink's
// FindOptions().SetCaseInsensitive(true) (verified against live Blink
// source in text_fragment_finder.cc — see text_fragment.go's Blink
// citation): a directive in one case must match document text in another.
func TestFindTextFragmentMatches_CaseInsensitive(t *testing.T) {
	p := buildPara("Match Me")
	matches := FindTextFragmentMatches(p, []TextFragmentSelector{{Start: "match me"}})
	if len(matches) != 1 {
		t.Fatalf("got %d matches, want 1 (case-insensitive match)", len(matches))
	}
}

// TestFindTextFragmentMatches_AcrossElementBoundary covers
// target-text-002.html's shape: "ma<span>tch </span>me" — the match phrase
// "match me" spans 3 text nodes across an element boundary. Each spanned
// text node must produce its own Range (StartContainer == EndContainer ==
// that node) so the existing per-text-node paint machinery
// (selectionOverlapForTextNode) can drive the highlight across all three
// without modification.
func TestFindTextFragmentMatches_AcrossElementBoundary(t *testing.T) {
	p := &Node{Type: ElementNode, TagName: "p"}
	a := &Node{Type: TextNode, Text: "ma", Parent: p}
	span := &Node{Type: ElementNode, TagName: "span", Parent: p}
	mid := &Node{Type: TextNode, Text: "tch ", Parent: span}
	c := &Node{Type: TextNode, Text: "me", Parent: p}
	p.Children = []*Node{a, span, c}
	span.Children = []*Node{mid}

	matches := FindTextFragmentMatches(p, []TextFragmentSelector{{Start: "match me"}})
	if len(matches) != 3 {
		t.Fatalf("got %d ranges, want 3 (one per spanned text node), matches=%+v", len(matches), matches)
	}
	wantNodes := []*Node{a, mid, c}
	for i, rng := range matches {
		if rng.StartContainer != wantNodes[i] || rng.EndContainer != wantNodes[i] {
			t.Errorf("range %d: StartContainer=%v EndContainer=%v, want both = %v", i, rng.StartContainer, rng.EndContainer, wantNodes[i])
		}
	}
	// First node ("ma") fully covered: [0,2). Middle node ("tch ") fully
	// covered: [0,4). Last node ("me") fully covered: [0,2).
	if matches[0].StartOffset != 0 || matches[0].EndOffset != 2 {
		t.Errorf("first range = [%d,%d), want [0,2)", matches[0].StartOffset, matches[0].EndOffset)
	}
	if matches[1].StartOffset != 0 || matches[1].EndOffset != 4 {
		t.Errorf("middle range = [%d,%d), want [0,4)", matches[1].StartOffset, matches[1].EndOffset)
	}
	if matches[2].StartOffset != 0 || matches[2].EndOffset != 2 {
		t.Errorf("last range = [%d,%d), want [0,2)", matches[2].StartOffset, matches[2].EndOffset)
	}
}

// TestFindTextFragmentMatches_MultipleDirectives covers target-text-003's
// shape: two independent `&text=` directives each producing their own,
// non-contiguous match.
func TestFindTextFragmentMatches_MultipleDirectives(t *testing.T) {
	p := buildPara("match me and me")
	matches := FindTextFragmentMatches(p, []TextFragmentSelector{{Start: "match"}, {Start: "me"}})
	if len(matches) != 2 {
		t.Fatalf("got %d matches, want 2", len(matches))
	}
	if matches[0].StartOffset != 0 || matches[0].EndOffset != len("match") {
		t.Errorf("first match = [%d,%d), want [0,%d) (\"match\")", matches[0].StartOffset, matches[0].EndOffset, len("match"))
	}
	wantStart := len("match ")
	wantEnd := wantStart + len("me")
	if matches[1].StartOffset != wantStart || matches[1].EndOffset != wantEnd {
		t.Errorf("second match = [%d,%d), want [%d,%d) (first \"me\" after \"match\")", matches[1].StartOffset, matches[1].EndOffset, wantStart, wantEnd)
	}
}

// TestFindTextFragmentMatches_Range covers target-text-010.html's shape: a
// Range selector "match,me" against "match me and me" must span from the
// start of "match" to the end of the NEXT "me" occurrence strictly after
// "match"'s own match position — i.e. "match me" (the first "me", not the
// second). Combined with the second exact directive "me and me" (not
// exercised by this test directly — see TestFindTextFragmentMatches_
// MultipleDirectives for the multi-directive shape), the two together cover
// the whole "match me and me" phrase per target-text-010's reference file.
func TestFindTextFragmentMatches_Range(t *testing.T) {
	p := buildPara("match me and me")
	matches := FindTextFragmentMatches(p, []TextFragmentSelector{{Start: "match", End: "me"}})
	if len(matches) != 1 {
		t.Fatalf("got %d matches, want 1", len(matches))
	}
	want := "match me"
	if matches[0].StartOffset != 0 || matches[0].EndOffset != len(want) {
		t.Errorf("range match = [%d,%d), want [0,%d) (%q)", matches[0].StartOffset, matches[0].EndOffset, len(want), want)
	}
}

// TestFindTextFragmentMatches_NoMatch asserts a selector with no match in
// the document text yields no Range (rather than panicking or returning a
// bogus zero-length range) — mirrors target-text directives that simply
// fail to resolve (the Text Fragment spec treats this as silently
// unhighlighted, not an error).
func TestFindTextFragmentMatches_NoMatch(t *testing.T) {
	p := buildPara("nothing here")
	matches := FindTextFragmentMatches(p, []TextFragmentSelector{{Start: "absent"}})
	if len(matches) != 0 {
		t.Errorf("got %d matches, want 0", len(matches))
	}
}

// TestFindTextFragmentMatches_SkipsNonRenderedSubtrees is a regression test
// for target-text-003.html: the document's <title> there is "CSS
// Pseudo-Elements Test: ::target-text color rendering - two matches",
// which contains "match" as a substring of "matches" — collectTextRuns
// must NOT walk into <title> (or <style>/<script>/<head>/<meta>/<link>/
// <base>) when building the search corpus, or a selector like
// `text=match` finds the WRONG occurrence inside non-rendered head content
// instead of the actual visible <p> text. Mirrors Blink's TextIterator,
// which by default only visits nodes with an associated LayoutObject —
// elements with UA `display:none` (head/style/script/title/meta/link/base,
// per NonRenderedTextContainerTag, the single source of truth also used by
// pkg/css/cascade.go's ComputeStyle) never get one, so TextIterator skips
// their subtrees entirely.
func TestFindTextFragmentMatches_SkipsNonRenderedSubtrees(t *testing.T) {
	root := &Node{Type: ElementNode, TagName: "document"}
	head := &Node{Type: ElementNode, TagName: "head", Parent: root}
	title := &Node{Type: ElementNode, TagName: "title", Parent: head}
	title.Children = []*Node{{Type: TextNode, Text: "two matches", Parent: title}}
	head.Children = []*Node{title}
	body := &Node{Type: ElementNode, TagName: "body", Parent: root}
	p := buildPara("match me")
	p.Parent = body
	body.Children = []*Node{p}
	root.Children = []*Node{head, body}

	matches := FindTextFragmentMatches(root, []TextFragmentSelector{{Start: "match"}})
	if len(matches) != 1 {
		t.Fatalf("got %d matches, want 1", len(matches))
	}
	if matches[0].StartContainer != p.Children[0] {
		t.Errorf("match resolved to node %v, want the <p> text node (not <title>'s)", matches[0].StartContainer)
	}
	if matches[0].StartOffset != 0 || matches[0].EndOffset != len("match") {
		t.Errorf("match offsets = [%d,%d), want [0,%d) into the <p> text", matches[0].StartOffset, matches[0].EndOffset, len("match"))
	}
}

// The text of an element html.css hides is no page text, so a text fragment
// does not match there.
func TestFindTextFragmentMatches_SkipsHiddenElements(t *testing.T) {
	for _, tag := range []string{"datalist", "noembed", "noframes", "rp", "template"} {
		root := &Node{Type: ElementNode, TagName: "body"}
		hidden, p := buildPara("match "), buildPara("match me")
		hidden.TagName = tag
		hidden.Parent, p.Parent = root, root
		root.Children = []*Node{hidden, p}

		matches := FindTextFragmentMatches(root, []TextFragmentSelector{{Start: "match"}})
		if len(matches) != 1 || matches[0].StartContainer != p.Children[0] {
			t.Errorf("<%s>: matches = %v, want one in the <p>", tag, matches)
		}
	}
}

// TestFindTextFragmentMatches_WordBoundaryRequired is a regression test for
// target-text-003.html's exact bug: the document's own visible text "PASS
// if there are two segments..." contains "me" as a SUBSTRING of "segments"
// (seg-ME-nts) — a directive `text=me` must skip that mid-word occurrence
// and match the real, word-bounded "me" later in the document. Verified
// against live Blink source (text_fragment_finder.cc, see
// findWordBounded's doc comment): every FindMatchInRange call passes
// word_start_bounded=true, and word_end_bounded is unconditionally true
// for every LOU-349 target test (none use the suffix qualifier).
func TestFindTextFragmentMatches_WordBoundaryRequired(t *testing.T) {
	p1 := buildPara("there are two segments below")
	p2 := buildPara("match me")
	root := &Node{Type: ElementNode, TagName: "body"}
	p1.Parent, p2.Parent = root, root
	root.Children = []*Node{p1, p2}

	matches := FindTextFragmentMatches(root, []TextFragmentSelector{{Start: "me"}})
	if len(matches) != 1 {
		t.Fatalf("got %d matches, want 1", len(matches))
	}
	if matches[0].StartContainer != p2.Children[0] {
		t.Errorf("match resolved to %v, want p2's text node (the real word-bounded \"me\")", matches[0].StartContainer)
	}
	wantStart := len("match ")
	if matches[0].StartOffset != wantStart || matches[0].EndOffset != wantStart+len("me") {
		t.Errorf("match offsets = [%d,%d), want [%d,%d)", matches[0].StartOffset, matches[0].EndOffset, wantStart, wantStart+len("me"))
	}
}

// TestFindTextFragmentMatches_WordBoundaryAllowsPunctuationAdjacency
// confirms the word-boundary check doesn't over-reject: a match immediately
// followed/preceded by punctuation (not a word character) is still a valid
// word-bounded match — only LETTER/DIGIT/UNDERSCORE on both sides of a
// boundary disqualifies it.
func TestFindTextFragmentMatches_WordBoundaryAllowsPunctuationAdjacency(t *testing.T) {
	p := buildPara("Hello, match me!")
	matches := FindTextFragmentMatches(p, []TextFragmentSelector{{Start: "match me"}})
	if len(matches) != 1 {
		t.Fatalf("got %d matches, want 1", len(matches))
	}
	want := "match me"
	idx := len("Hello, ")
	if matches[0].StartOffset != idx || matches[0].EndOffset != idx+len(want) {
		t.Errorf("match offsets = [%d,%d), want [%d,%d)", matches[0].StartOffset, matches[0].EndOffset, idx, idx+len(want))
	}
}

// TestFindTextFragmentMatches_SpaceMatchesNoBreakSpace is LOU-1090's
// regression test (css-pseudo/target-text-007.html: directive
// `text=PASS%20`, page text `PASS&nbsp;`). Blink searches at ICU primary
// collation strength (TextSearcherIcu::SetCaseSensitivity,
// core/editing/iterators/text_searcher_icu.cc:253 @ Chromium a9f50e52),
// where U+0020 and U+00A0 are equal.
func TestFindTextFragmentMatches_SpaceMatchesNoBreakSpace(t *testing.T) {
	page := "PASS\u00a0"
	matches := FindTextFragmentMatches(buildPara(page), []TextFragmentSelector{{Start: "PASS "}})
	if len(matches) != 1 {
		t.Fatalf("got %d matches, want 1", len(matches))
	}
	if matches[0].StartOffset != 0 || matches[0].EndOffset != len(page) {
		t.Errorf("match offsets = [%d,%d), want [0,%d)", matches[0].StartOffset, matches[0].EndOffset, len(page))
	}
}

// TestFindTextFragmentMatches_PrimaryStrengthIgnoresAccents: at primary
// strength letters that differ only by accent are equal, as in Chrome's
// find-in-page. The match covers the page's bytes, not the pattern's.
func TestFindTextFragmentMatches_PrimaryStrengthIgnoresAccents(t *testing.T) {
	p := buildPara("my r\u00e9sum\u00e9 here")
	matches := FindTextFragmentMatches(p, []TextFragmentSelector{{Start: "resume"}})
	if len(matches) != 1 {
		t.Fatalf("got %d matches, want 1", len(matches))
	}
	wantStart := len("my ")
	wantEnd := wantStart + len("r\u00e9sum\u00e9")
	if matches[0].StartOffset != wantStart || matches[0].EndOffset != wantEnd {
		t.Errorf("match offsets = [%d,%d), want [%d,%d)", matches[0].StartOffset, matches[0].EndOffset, wantStart, wantEnd)
	}
}

// TestFindTextFragmentMatches_FoldsQuoteMarksAndSoftHyphens: Blink folds
// curly and Hebrew quote marks to their ASCII forms, and a soft hyphen to an
// ignorable character, in both the pattern (find_buffer.cc:416) and the page
// text (find_buffer.cc:468, both @ Chromium a9f50e52) before searching;
// FoldQuoteMarkOrSoftHyphen (platform/text/unicode_utilities.cc:44) lists
// them. The match is reported in the page's own byte offsets.
func TestFindTextFragmentMatches_FoldsQuoteMarksAndSoftHyphens(t *testing.T) {
	cases := []struct {
		name, page, pattern, matched string
	}{
		{"curly double in page", "say \u201chi\u201d now", `"hi"`, "\u201chi\u201d"},
		{"curly double in pattern", `say "hi" now`, "\u201chi\u201d", `"hi"`},
		{"curly single in page", "say it\u2019s now", "it's", "it\u2019s"},
		{"curly single in pattern", "say it's now", "it\u2019s", "it's"},
		{"left single in page", "say \u2018hi' now", "'hi'", "\u2018hi'"},
		{"Hebrew gershayim in page", "say \u05f4hi\u05f4 now", `"hi"`, "\u05f4hi\u05f4"},
		{"Hebrew geresh in pattern", "say 'hi' now", "\u05f3hi\u05f3", "'hi'"},
		{"soft hyphen in page", "say co\u00adoperate now", "cooperate", "co\u00adoperate"},
		{"soft hyphen in pattern", "say cooperate now", "co\u00adoperate", "cooperate"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			matches := FindTextFragmentMatches(buildPara(tc.page), []TextFragmentSelector{{Start: tc.pattern}})
			if len(matches) != 1 {
				t.Fatalf("got %d matches, want 1", len(matches))
			}
			wantStart := len("say ")
			wantEnd := wantStart + len(tc.matched)
			if matches[0].StartOffset != wantStart || matches[0].EndOffset != wantEnd {
				t.Errorf("match offsets = [%d,%d), want [%d,%d)", matches[0].StartOffset, matches[0].EndOffset, wantStart, wantEnd)
			}
		})
	}
}

// TestFindTextFragmentMatches_RangeEndUsesMatchedLength: the end of a
// range match is the end of what the page text matched, which can be longer
// than the pattern (a no-break space is two bytes).
func TestFindTextFragmentMatches_RangeEndUsesMatchedLength(t *testing.T) {
	p := buildPara("one two\u00a0three four")
	matches := FindTextFragmentMatches(p, []TextFragmentSelector{{Start: "one", End: "two three"}})
	if len(matches) != 1 {
		t.Fatalf("got %d matches, want 1", len(matches))
	}
	want := len("one two\u00a0three")
	if matches[0].StartOffset != 0 || matches[0].EndOffset != want {
		t.Errorf("match offsets = [%d,%d), want [0,%d)", matches[0].StartOffset, matches[0].EndOffset, want)
	}
}

// TestFindTextFragmentMatches_RejectedCandidateResumesAtItsEnd: when a
// candidate is not word-bounded Blink searches on from the candidate's end
// (TextFragmentFinder::OnFindMatchInRangeComplete, text_fragment_finder.cc:157
// @ Chromium a9f50e52), so an occurrence that overlaps the rejected one is
// not found. "a a" first matches at "ba a", which starts inside a word;
// what is left after it, " a", holds no match.
func TestFindTextFragmentMatches_RejectedCandidateResumesAtItsEnd(t *testing.T) {
	matches := FindTextFragmentMatches(buildPara("ba a a"), []TextFragmentSelector{{Start: "a a"}})
	if len(matches) != 0 {
		t.Errorf("got %d matches ([%d,%d)), want none", len(matches), matches[0].StartOffset, matches[0].EndOffset)
	}
}

// Blink searches only what has a layout object: not the children of a media
// element or an <iframe>, and nothing under [hidden]. It does find
// hidden=until-found content.
func TestFindTextFragmentMatches_SkipsTextNeverDrawn(t *testing.T) {
	for _, tc := range []struct {
		markup string
		want   string // the text node the one match is in
	}{
		{`<audio><p>match first</p></audio>`, "match me"},
		{`<video><p>match first</p></video>`, "match me"},
		{`<iframe>match first</iframe>`, "match me"},
		{`<div hidden><p>match first</p></div>`, "match me"},
		{`<p hidden="">match first</p>`, "match me"},
		{`<p hidden="until-found">match first</p>`, "match first"},
		{`<p hidden="UNTIL-Found">match first</p>`, "match first"},
		{`<math><video><mi>match first</mi></video></math>`, "match first"},
	} {
		doc, err := Parse(tc.markup + `<p>match me</p>`)
		if err != nil {
			t.Fatal(err)
		}
		matches := FindTextFragmentMatches(doc.Root, []TextFragmentSelector{{Start: "match"}})
		if len(matches) != 1 || matches[0].StartContainer.Text != tc.want {
			t.Errorf("%s: matches = %v, want one in %q", tc.markup, matches, tc.want)
		}
	}
}

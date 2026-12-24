package css

import (
	"strings"
	"testing"

	"louis14/pkg/html"
)

// sheetWithMedia is a document whose second sheet turns #t green, owned by
// a <style> or a <link rel=stylesheet> element with the given attributes.
func sheetWithMedia(link bool, attributes string) string {
	const base = `<style>#t { color: red }</style>`
	if link {
		return base + `<link id="s" rel="stylesheet" ` + attributes + ` href="data:text/css,%23t%7Bcolor%3Agreen%7D"><p id="t">x</p>`
	}
	return base + `<style id="s" ` + attributes + `>#t { color: green }</style><p id="t">x</p>`
}

// nodeByID is the element with the given id under n, or nil.
func nodeByID(n *html.Node, id string) *html.Node {
	if v, _ := n.GetAttribute("id"); v == id {
		return n
	}
	for _, c := range n.Children {
		if found := nodeByID(c, id); found != nil {
			return found
		}
	}
	return nil
}

// TestStyleSheetMediaAttribute pins which sheets are active by their
// owner's media attribute: a <style> or <link rel=stylesheet> sheet applies
// only when the attribute's media query list matches, as
// StyleEngine::RuleSetForSheet asks CSSStyleSheet::MatchesMediaQueries
// (third_party/blink/renderer/core/css/style_engine.cc:1016-1022,
// core/css/css_style_sheet.cc:345-352 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The list is the attribute
// parsed by MediaQuerySet::Create (StyleElement::CreateSheetOrModule,
// core/css/style_element.cc:247-272; LinkStyle::NotifyFinished,
// core/html/link_style.cc:103-105). 800x600 screen.
func TestStyleSheetMediaAttribute(t *testing.T) {
	cases := []struct {
		name       string
		attributes string
		want       bool
	}{
		{"no attribute", ``, true},
		{"empty", `media=""`, true},
		{"whitespace", `media="  "`, true},
		{"all", `media="all"`, true},
		{"screen", `media="screen"`, true},
		{"screen, upper case", `media="SCREEN"`, true},
		{"screen, padded", `media="  screen  "`, true},
		{"print", `media="print"`, false},
		{"unknown type", `media="unknown"`, false},
		{"not print", `media="not print"`, true},
		{"not screen", `media="not screen"`, false},
		{"list, second matches", `media="print, screen"`, true},
		{"list, none matches", `media="print, speech"`, false},
		{"min-width matches", `media="(min-width: 100px)"`, true},
		{"max-width does not match", `media="(max-width: 100px)"`, false},
		{"type and feature", `media="screen and (min-width: 800px)"`, true},
		{"type and feature, no match", `media="screen and (min-width: 801px)"`, false},
		{"only screen", `media="only screen"`, true},
		// An invalid query is `not all`.
		{"invalid", `media="(bogus"`, false},
		{"invalid, then valid", `media="screen and, screen"`, true},
		// A feature Blink does not know is unknown, which is not a match.
		{"unknown feature", `media="(bogus: 1)"`, false},
		{"single quotes", `media='print'`, false},
		{"unquoted", `media=print`, false},
	}
	for _, c := range cases {
		for _, link := range []bool{false, true} {
			owner := "style"
			if link {
				owner = "link"
			}
			t.Run(owner+"/"+c.name, func(t *testing.T) {
				styles := cascadeHTML(t, sheetWithMedia(link, c.attributes), nil)
				if got := colorOf(t, styles, "t") == "green"; got != c.want {
					t.Errorf("<%s %s> sheet applies = %v, want %v", owner, c.attributes, got, c.want)
				}
			})
		}
	}
}

// The media attribute is evaluated against the viewport the document is
// styled for, like an @media rule's query list.
func TestStyleSheetMediaAttributeViewport(t *testing.T) {
	for _, link := range []bool{false, true} {
		doc, err := html.Parse(sheetWithMedia(link, `media="(max-width: 100px)"`))
		if err != nil {
			t.Fatalf("html.Parse: %v", err)
		}
		for _, c := range []struct {
			width float64
			want  string
		}{{800, "red"}, {100, "green"}, {50, "green"}, {101, "red"}} {
			styles := ApplyStylesToDocument(doc, c.width, 600)
			if got := colorOf(t, styles, "t"); got != c.want {
				t.Errorf("link=%v, viewport %vpx wide: color %q, want %q", link, c.width, got, c.want)
			}
		}
	}
}

// A sheet whose media does not match stays the element's sheet: it is in
// document.styleSheets, and a media attribute change keeps the same sheet
// and only re-evaluates it ("A media change is not a reason to re-process
// the stylesheet", LinkStyle::Process, core/html/link_style.cc:330-337 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestStyleSheetMediaAttributeChange(t *testing.T) {
	for _, link := range []bool{false, true} {
		doc, err := html.Parse(sheetWithMedia(link, `media="print"`))
		if err != nil {
			t.Fatalf("html.Parse: %v", err)
		}
		if got := colorOf(t, ApplyStylesToDocument(doc, 800, 600), "t"); got != "red" {
			t.Fatalf("link=%v, media=print: color %q, want red", link, got)
		}
		before := DocumentStyleSheetContents(doc)
		if len(before) != 2 {
			t.Fatalf("link=%v: %d sheets in the document, want 2 (a sheet that does not match is still a sheet)", link, len(before))
		}

		owner := nodeByID(doc.Root, "s")
		for _, c := range []struct {
			media string
			want  string
		}{{"all", "green"}, {"print", "red"}, {"screen", "green"}, {"(max-width: 10px)", "red"}} {
			owner.Attributes["media"] = c.media
			doc.UpdateActiveStyleSheets()
			if got := colorOf(t, ApplyStylesToDocument(doc, 800, 600), "t"); got != c.want {
				t.Errorf("link=%v, media changed to %q: color %q, want %q", link, c.media, got, c.want)
			}
			after := DocumentStyleSheetContents(doc)
			if len(after) != 2 || after[1] != before[1] {
				t.Errorf("link=%v, media changed to %q: the element's sheet was replaced", link, c.media)
			}
		}

		delete(owner.Attributes, "media")
		doc.UpdateActiveStyleSheets()
		if got := colorOf(t, ApplyStylesToDocument(doc, 800, 600), "t"); got != "green" {
			t.Errorf("link=%v, media removed: color %q, want green", link, got)
		}
	}
}

// A sheet that does not match contributes nothing to the cascade: its
// @keyframes and @layer order are not the document's either.
func TestStyleSheetMediaGatesWholeSheet(t *testing.T) {
	// The print sheet would put layer b under layer a; without it, b is
	// declared last and wins.
	const layers = `<style media="print">@layer b, a;</style>
		<style>@layer a { #t { color: red } } @layer b { #t { color: green } }</style><p id="t">x</p>`
	if got := colorOf(t, cascadeHTML(t, layers, nil), "t"); got != "green" {
		t.Errorf("@layer order from a print sheet applied: color %q, want green", got)
	}

	const keyframes = `<style media="print">@keyframes k { from { color: red } to { color: red } }</style>
		<style>#t { color: green; animation: k 10s }</style><p id="t">x</p>`
	if got := colorOf(t, cascadeHTML(t, keyframes, nil), "t"); got != "green" {
		t.Errorf("@keyframes from a print sheet applied: color %q, want green", got)
	}
}

// TestStyleSheetContentsMatchesMediaQueries covers
// CSSStyleSheet::SetMediaQueries / MatchesMediaQueries
// (core/css/css_style_sheet.cc:345-352 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) on louis14's per-owner sheet.
func TestStyleSheetContentsMatchesMediaQueries(t *testing.T) {
	evaluator := NewMediaQueryEvaluator(NewMediaValues(800, 600))
	sheet := NewStyleSheetContents("a{}", nil)
	if !sheet.MatchesMediaQueries(evaluator) {
		t.Errorf("a sheet with no media query list must match")
	}
	for _, c := range []struct {
		media string
		want  bool
	}{
		{"", true},
		{"print", false},
		{"screen", true},
		{"(width: 800px)", true},
		{"(width: 801px)", false},
		{"", true},
	} {
		sheet.SetMediaQueries(c.media)
		if got := sheet.MatchesMediaQueries(evaluator); got != c.want {
			t.Errorf("media %q matches = %v, want %v", c.media, got, c.want)
		}
	}

	narrow := NewMediaQueryEvaluator(NewMediaValues(100, 600))
	sheet.SetMediaQueries("(max-width: 100px)")
	if sheet.MatchesMediaQueries(evaluator) || !sheet.MatchesMediaQueries(narrow) {
		t.Errorf("(max-width: 100px) must match a 100px viewport and not an 800px one")
	}
}

// ParseDocumentStylesheets is every sheet of the document;
// ActiveDocumentStylesheets is those whose media matches.
func TestActiveDocumentStylesheets(t *testing.T) {
	doc, err := html.Parse(`<style>a{}</style><style media="print">b{}</style><style media="(max-width: 100px)">c{}</style>`)
	if err != nil {
		t.Fatalf("html.Parse: %v", err)
	}
	if got := len(ParseDocumentStylesheets(doc)); got != 3 {
		t.Errorf("%d document sheets, want 3", got)
	}
	if got := len(ActiveDocumentStylesheets(doc, 800, 600)); got != 1 {
		t.Errorf("%d active sheets at 800px, want 1", got)
	}
	if got := len(ActiveDocumentStylesheets(doc, 100, 600)); got != 2 {
		t.Errorf("%d active sheets at 100px, want 2", got)
	}
}

// A sheet's media attribute is evaluated against the frame's size, root
// scrollbars included, at every consumer of the active list:
// MediaValues::CalculateViewportWidth reads
// LocalFrameView::ViewportSizeForMediaQueries, the layout size
// (third_party/blink/renderer/core/css/media_values.cc:109-114,
// core/frame/local_frame_view.cc:962-976 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which
// LocalFrameView::PropagateFrameRects keeps at the frame's Size()
// (local_frame_view.cc:3995-3998). So the width a root scrollbar takes from
// an 800px frame does not stop (min-width: 800px) matching, and whether a
// sheet is active does not depend on what that sheet does to the root's
// overflow.
func TestStyleSheetMediaSeesFrameSize(t *testing.T) {
	styles := cascadeHTML(t, `<style>html { overflow: scroll }</style>
		<style media="(min-width: 800px)">#t { color: green }</style><p id="t">x</p>`, nil)
	if got := colorOf(t, styles, "t"); got != "green" {
		t.Errorf("root scrollbar, media=(min-width: 800px) in an 800px frame: color %q, want green", got)
	}

	// The first sheet matches the frame and turns the root scrollbar on;
	// the second would match only the frame less the scrollbar.
	styles = cascadeHTML(t, `<html id="root"><style media="(min-width: 800px)">html { overflow: scroll } #t { color: green }</style>
		<style media="(max-width: 799px)">#t { background-color: red }</style><p id="t">x</p>`, nil)
	if got := colorOf(t, styles, "t"); got != "green" {
		t.Errorf("sheet that turns the root scrollbar on: color %q, want green", got)
	}
	if got := backgroundOf(t, styles, "t"); got != "" {
		t.Errorf("media=(max-width: 799px) in an 800px frame applied: background-color %q, want none", got)
	}
	if got := styleByID(t, styles, "root").GetOverflowY(); got != OverflowScroll {
		t.Errorf("root overflow-y %v, want scroll", got)
	}
}

// activeFontFaceFamilies is the families of the faces doc registers in a
// viewport of the given size.
func activeFontFaceFamilies(doc *html.Document, viewportWidth, viewportHeight float64) string {
	var families []string
	for _, face := range DocumentFontFaces(doc, viewportWidth, viewportHeight) {
		families = append(families, face.Family)
	}
	return strings.Join(families, " ")
}

// activeCounterStyleNames is the names of the counter styles doc defines in
// a viewport of the given size.
func activeCounterStyleNames(doc *html.Document, viewportWidth, viewportHeight float64) string {
	var names []string
	for _, rule := range DocumentCounterStyles(doc, viewportWidth, viewportHeight) {
		names = append(names, rule.Name)
	}
	return strings.Join(names, " ")
}

// A sheet that is not active defines no counter style
// (ScopedStyleResolver::AppendActiveStyleSheets,
// core/css/resolver/scoped_style_resolver.cc:114-141 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, adds the counter style rules
// only of a sheet that has a rule set).
func TestDocumentCounterStylesReadsActiveSheets(t *testing.T) {
	doc, err := html.Parse(`<style>@counter-style a { system: cyclic; symbols: "A" }</style>
		<style media="print">@counter-style b { system: cyclic; symbols: "B" }</style>
		<style media="not all">@counter-style c { system: cyclic; symbols: "C" }</style>
		<style media="(max-width: 100px)">@counter-style d { system: cyclic; symbols: "D" }</style>`)
	if err != nil {
		t.Fatalf("html.Parse: %v", err)
	}
	if got := activeCounterStyleNames(doc, 800, 600); got != "a" {
		t.Errorf("counter styles at 800px: %q, want %q", got, "a")
	}
	if got := activeCounterStyleNames(doc, 100, 600); got != "a d" {
		t.Errorf("counter styles at 100px: %q, want %q", got, "a d")
	}
}

// A sheet that is not active registers no @font-face rule: the font faces
// are those of the active sheets' rule sets (StyleEngine::RuleSetForSheet,
// core/css/style_engine.cc:1016-1022 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, returns no rule set for a
// sheet whose media does not match).
func TestDocumentFontFacesReadsActiveSheets(t *testing.T) {
	doc, err := html.Parse(`<style>@font-face { font-family: a; src: url(a.ttf) }</style>
		<style media="print">@font-face { font-family: b; src: url(b.ttf) }</style>
		<style media="not all">@font-face { font-family: c; src: url(c.ttf) }</style>
		<style media="(max-width: 100px)">@font-face { font-family: d; src: url(d.ttf) }</style>`)
	if err != nil {
		t.Fatalf("html.Parse: %v", err)
	}
	if got := activeFontFaceFamilies(doc, 800, 600); got != "a" {
		t.Errorf("faces at 800px: %q, want %q", got, "a")
	}
	if got := activeFontFaceFamilies(doc, 100, 600); got != "a d" {
		t.Errorf("faces at 100px: %q, want %q", got, "a d")
	}
}

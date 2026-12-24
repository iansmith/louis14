package css

import (
	"sync"

	"louis14/pkg/html"
)

// StyleSheetContents mirrors Blink's
// `core/css/style_sheet_contents.h::StyleSheetContents` @
// chromium-main d4ecdfed88f962439247c2ad36b8fe47805b1520. It pairs a piece
// of CSS source text with the ParserContext used to parse it, and caches
// the parsed Stylesheet so that multiple consumers within a single document
// lifetime (cascade, layout tree builder for pseudo-elements, @font-face
// registration, @counter-style collection, …) share one parse.
//
// Blink's version stores the parsed Rule vectors directly and exposes a
// `ParseString()` mutator; louis14 keeps the parse lazy by retaining the
// source text and invoking ParseStylesheet on first access.
//
// Phase 5 of LOU-138 gave each entry its own `Context` whose BaseDir
// matches the sheet's own location: a <style> block's is the document base
// URL when its sheet was made (`StylesheetSource.CreationBaseURL`); an
// external `<link href="sub/main.css">` sheet's is
// `url.ResolveBaseDir(href, base)`, base being the document base URL when
// the sheet was fetched. Href is retained for cache invalidation and to
// mirror Blink's `CSSStyleSheet::ParserOwnerURL`.
//
// Blink's copy-on-write sharing flags (`IsUsedFromTextCache`,
// `referenced_from_resource_`) are intentionally omitted: no test today
// exercises sheet sharing across documents, and the LOU-139 resource-cache
// ticket is the right home for that primitive.
type StyleSheetContents struct {
	// Text is the sheet's source, its owner's text. A rule mutation
	// (insertRule / deleteRule) re-parses the sheet from its edited rules
	// but leaves Text, the cache key, alone.
	Text    string
	Context *ParserContext
	Href    string // empty for <style> blocks; the link's href for external sheets
	// Owner is the <style> or <link> element the sheet belongs to
	// (StyleSheet::ownerNode), or nil.
	Owner *html.Node

	// media is the owner's media attribute and mediaQueries the list it
	// parses to: CSSStyleSheet::media_queries_ (core/css/css_style_sheet.h:311
	// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). In Blink the list lives
	// on the CSSStyleSheet, one per owner, over shared StyleSheetContents;
	// louis14's StyleSheetContents is per owner, so it holds both.
	media        string
	mediaQueries *MediaQuerySet

	mu       sync.Mutex
	parsed   *Stylesheet
	parseErr error
	rules    []*CSSOMRule // the CSSOM rule list, built on first use
}

// NewStyleSheetContents wraps a piece of CSS source text together with the
// ParserContext that should be used to parse it. The actual parse is
// deferred to the first ParsedStylesheet call.
func NewStyleSheetContents(text string, ctx *ParserContext) *StyleSheetContents {
	return &StyleSheetContents{Text: text, Context: ctx}
}

// SetMediaQueries mirrors CSSStyleSheet::SetMediaQueries
// (core/css/css_style_sheet.h:168-170 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) with the list
// MediaQuerySet::Create makes of the owner's media attribute
// (core/css/media_list.cc:67-74): an empty attribute is an empty list,
// which matches. The sheet's rules are not re-parsed: "A media change is
// not a reason to re-process the stylesheet" (LinkStyle::Process,
// core/html/link_style.cc:330-337).
func (s *StyleSheetContents) SetMediaQueries(media string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.mediaQueries != nil && s.media == media {
		return
	}
	s.media, s.mediaQueries = media, ParseMediaQuerySet(media)
}

// hasMedia reports whether media is the media attribute value the sheet's
// queries were set from.
func (s *StyleSheetContents) hasMedia(media string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.media == media
}

// MatchesMediaQueries mirrors CSSStyleSheet::MatchesMediaQueries
// (core/css/css_style_sheet.cc:345-352): whether the sheet's media query
// list matches. A sheet with no list matches.
func (s *StyleSheetContents) MatchesMediaQueries(evaluator *MediaQueryEvaluator) bool {
	s.mu.Lock()
	mediaQueries := s.mediaQueries
	s.mu.Unlock()
	if mediaQueries == nil {
		return true
	}
	return evaluator.Eval(mediaQueries)
}

// ParsedStylesheet returns the parsed Stylesheet, parsing on first call and
// returning the same cached result until a rule mutation re-parses it.
// Safe for concurrent callers.
func (s *StyleSheetContents) ParsedStylesheet() (*Stylesheet, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.parsed == nil && s.parseErr == nil {
		s.parsed, s.parseErr = ParseStylesheet(s.Text, s.Context)
		setImplicitScopeOwners(s.parsed, s.Owner)
	}
	return s.parsed, s.parseErr
}
